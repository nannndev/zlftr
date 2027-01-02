package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/notify"
	"github.com/username/zlftr/internal/platform"
)

type queuedJob struct {
	ID                string
	PostID            string
	AccountID         string
	Platform          string
	OptionsJSON       string
	Status            string
	AttemptCount      int
	MaxAttempts       int
	ContainerID       string
	Title             string
	Caption           string
	Hashtags          string
	VideoURL          string
	LocalReadyPath    string
	ExternalAccountID string
	AccessTokenEnc    []byte
}

func (s *Scheduler) tickJobs(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			j.id, j.post_id, j.account_id, j.platform, j.platform_options_json,
			j.status, j.attempt_count, j.max_attempts, COALESCE(j.platform_container_id, ''),
			p.title, p.caption, p.hashtags,
			COALESCE(m.r2_public_url, ''), COALESCE(m.local_ready_path, ''),
			a.external_account_id, a.access_token_enc
		FROM publish_jobs j
		JOIN posts p ON p.id = j.post_id
		JOIN media_assets m ON m.id = p.media_asset_id
		JOIN accounts a ON a.id = j.account_id
		WHERE j.status IN ('pending', 'polling')
		  AND datetime(j.next_run_at) <= datetime('now')
		  AND p.status != 'draft'
		  AND m.status = 'ready'
		  AND a.status = 'active'
		ORDER BY j.next_run_at ASC
		LIMIT 5
	`)
	if err != nil {
		log.Printf("publisher query error: %v", err)
		return
	}

	var jobs []queuedJob
	for rows.Next() {
		var j queuedJob
		if err := rows.Scan(
			&j.ID, &j.PostID, &j.AccountID, &j.Platform, &j.OptionsJSON,
			&j.Status, &j.AttemptCount, &j.MaxAttempts, &j.ContainerID,
			&j.Title, &j.Caption, &j.Hashtags,
			&j.VideoURL, &j.LocalReadyPath,
			&j.ExternalAccountID, &j.AccessTokenEnc,
		); err == nil {
			jobs = append(jobs, j)
		}
	}
	_ = rows.Close()

	for _, job := range jobs {
		s.executeJob(ctx, job)
	}
}

func (s *Scheduler) executeJob(ctx context.Context, job queuedJob) {
	// Lock job
	res, err := s.db.ExecContext(ctx, `
		UPDATE publish_jobs
		SET status = 'processing', locked_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status IN ('pending', 'polling')
	`, job.ID)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return
	}

	_, _ = s.db.ExecContext(ctx, `UPDATE posts SET status = 'processing', updated_at = CURRENT_TIMESTAMP WHERE id = ? AND status = 'scheduled'`, job.PostID)

	provider, ok := s.providers.Get(job.Platform)
	if !ok {
		s.handleJobError(ctx, job, fmt.Errorf("provider platform %q tidak dikenal", job.Platform))
		return
	}

	accessToken, err := s.cipher.Decrypt(job.AccessTokenEnc)
	if err != nil {
		s.handleJobError(ctx, job, fmt.Errorf("dekripsi access token gagal: %w", err))
		return
	}

	req := platform.PublishRequest{
		JobID:             job.ID,
		ExternalAccountID: job.ExternalAccountID,
		Title:             job.Title,
		Caption:           job.Caption,
		Hashtags:          job.Hashtags,
		VideoURL:          job.VideoURL,
		LocalPath:         job.LocalReadyPath,
		AccessToken:       accessToken,
		OptionsJSON:       job.OptionsJSON,
	}

	var pubRes platform.PublishResult
	if job.ContainerID == "" {
		s.appendJobLog(ctx, job.ID, "info", fmt.Sprintf("Memulai publikasi ke %s", job.Platform))
		pubRes, err = provider.StartPublish(ctx, req)
	} else {
		s.appendJobLog(ctx, job.ID, "info", fmt.Sprintf("Memeriksa status container %s di %s", job.ContainerID, job.Platform))
		pubRes, err = provider.PollStatus(ctx, req, job.ContainerID)
	}

	if err != nil {
		s.handleJobError(ctx, job, err)
		return
	}

	if pubRes.PendingPoll {
		nextRun := time.Now().UTC().Add(10 * time.Second).Format(sqliteTimeLayout)
		_, _ = s.db.ExecContext(ctx, `
			UPDATE publish_jobs
			SET status = 'polling',
			    platform_container_id = ?,
			    next_run_at = ?,
			    locked_at = NULL,
			    last_error = NULL,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, pubRes.ContainerID, nextRun, job.ID)
		if pubRes.StatusMessage != "" {
			s.appendJobLog(ctx, job.ID, "info", pubRes.StatusMessage)
		}
		s.broker.Publish(api.Event{
			Type: "job.polling",
			Payload: map[string]any{
				"id": job.ID, "post_id": job.PostID, "platform": job.Platform, "status": "polling", "message": pubRes.StatusMessage,
			},
		})
		return
	}

	// Sukses tayang!
	_, _ = s.db.ExecContext(ctx, `
		UPDATE publish_jobs
		SET status = 'published',
		    platform_container_id = COALESCE(NULLIF(?, ''), platform_container_id),
		    platform_post_id = ?,
		    platform_permalink = ?,
		    locked_at = NULL,
		    last_error = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, pubRes.ContainerID, pubRes.PostID, pubRes.Permalink, job.ID)

	msg := pubRes.StatusMessage
	if msg == "" {
		msg = "Berhasil dipublikasikan"
	}
	s.appendJobLog(ctx, job.ID, "info", msg)
	s.recomputePostStatus(ctx, job.PostID)

	s.broker.Publish(api.Event{
		Type: "job.published",
		Payload: map[string]any{
			"id":        job.ID,
			"post_id":   job.PostID,
			"platform":  job.Platform,
			"status":    "published",
			"permalink": pubRes.Permalink,
		},
	})
	s.notifier.Send(ctx, notify.Payload{
		Event:     "job.published",
		Platform:  job.Platform,
		PostTitle: job.Title,
		Status:    "published",
		Permalink: pubRes.Permalink,
	})
}

func (s *Scheduler) handleJobError(ctx context.Context, job queuedJob, jobErr error) {
	nextAttempt := job.AttemptCount + 1
	errMsg := jobErr.Error()
	if errors.Is(jobErr, platform.ErrRejected) {
		job.ContainerID = ""
	}
	s.appendJobLog(ctx, job.ID, "error", errMsg)

	if nextAttempt >= job.MaxAttempts {
		_, _ = s.db.ExecContext(ctx, `
			UPDATE publish_jobs
			SET status = 'failed',
			    platform_container_id = ?,
			    attempt_count = ?,
			    last_error = ?,
			    locked_at = NULL,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, job.ContainerID, nextAttempt, errMsg, job.ID)
		s.recomputePostStatus(ctx, job.PostID)
		s.broker.Publish(api.Event{
			Type: "job.failed",
			Payload: map[string]any{
				"id": job.ID, "post_id": job.PostID, "platform": job.Platform, "status": "failed", "error": errMsg,
			},
		})
		s.notifier.Send(ctx, notify.Payload{
			Event:     "job.failed",
			Platform:  job.Platform,
			PostTitle: job.Title,
			Status:    "failed",
			Error:     errMsg,
		})
		return
	}

	// Exponential backoff: 30s, 60s, 120s, 240s...
	backoffSec := 30 * math.Pow(2, float64(nextAttempt-1))
	nextRun := time.Now().UTC().Add(time.Duration(backoffSec) * time.Second).Format(sqliteTimeLayout)
	nextStatus := "pending"
	if job.ContainerID != "" {
		nextStatus = "polling"
	}

	_, _ = s.db.ExecContext(ctx, `
		UPDATE publish_jobs
		SET status = ?,
		    platform_container_id = ?,
		    attempt_count = ?,
		    next_run_at = ?,
		    last_error = ?,
		    locked_at = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, nextStatus, job.ContainerID, nextAttempt, nextRun, errMsg, job.ID)

	s.appendJobLog(ctx, job.ID, "warn", fmt.Sprintf("Retry #%d dijadwalkan dalam %.0f detik", nextAttempt, backoffSec))
	s.broker.Publish(api.Event{
		Type: "job.retrying",
		Payload: map[string]any{
			"id": job.ID, "post_id": job.PostID, "platform": job.Platform, "status": nextStatus, "attempt": nextAttempt, "error": errMsg,
		},
	})
}

func (s *Scheduler) recomputePostStatus(ctx context.Context, postID string) {
	rows, err := s.db.QueryContext(ctx, `SELECT status FROM publish_jobs WHERE post_id = ?`, postID)
	if err != nil {
		return
	}
	defer rows.Close()

	var total, published, failed, active int
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err == nil {
			total++
			switch st {
			case "published":
				published++
			case "failed":
				failed++
			default:
				active++
			}
		}
	}
	if total == 0 {
		return
	}

	newStatus := "processing"
	switch {
	case published == total:
		newStatus = "published"
	case failed == total:
		newStatus = "failed"
	case active == 0 && published > 0 && failed > 0:
		newStatus = "partial"
	}

	_, _ = s.db.ExecContext(ctx, `UPDATE posts SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, newStatus, postID)
	s.broker.Publish(api.Event{
		Type:    "post.updated",
		Payload: map[string]any{"id": postID, "status": newStatus},
	})
}

func (s *Scheduler) appendJobLog(ctx context.Context, jobID, level, message string) {
	_, _ = s.db.ExecContext(ctx, `
		INSERT INTO job_logs (publish_job_id, level, message) VALUES (?, ?, ?)
	`, jobID, level, message)
}
