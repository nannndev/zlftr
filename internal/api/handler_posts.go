package api

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const sqliteTimeLayout = "2006-01-02 15:04:05"

type postJobDTO struct {
	ID          string `json:"id"`
	PostID      string `json:"post_id"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Platform    string `json:"platform"`
	Status      string `json:"status"`
	Attempt     int    `json:"attempt_count"`
	MaxAttempts int    `json:"max_attempts"`
	NextRunAt   string `json:"next_run_at"`
	PostIDExt   string `json:"platform_post_id,omitempty"`
	Permalink   string `json:"platform_permalink,omitempty"`
	LastError   string `json:"last_error,omitempty"`
	OptionsJSON string `json:"platform_options_json"`
	UpdatedAt   string `json:"updated_at"`
}

type postMediaDTO struct {
	ID               string  `json:"id"`
	OriginalFilename string  `json:"original_filename"`
	Status           string  `json:"status"`
	Width            int64   `json:"width"`
	Height           int64   `json:"height"`
	DurationSec      float64 `json:"duration_sec"`
	FileSizeBytes    int64   `json:"file_size_bytes"`
	R2PublicURL      string  `json:"r2_public_url,omitempty"`
	ErrorMessage     string  `json:"error_message,omitempty"`
}

type postDTO struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Caption     string       `json:"caption"`
	Hashtags    string       `json:"hashtags"`
	ScheduledAt string       `json:"scheduled_at"`
	Status      string       `json:"status"`
	CreatedAt   string       `json:"created_at"`
	Media       postMediaDTO `json:"media"`
	Jobs        []postJobDTO `json:"jobs"`
}

func listPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT
				p.id, p.title, p.caption, p.hashtags, p.scheduled_at, p.status, p.created_at,
				m.id, m.original_filename, m.status,
				COALESCE(m.width, 0), COALESCE(m.height, 0), COALESCE(m.duration_sec, 0),
				COALESCE(m.file_size_bytes, 0), COALESCE(m.r2_public_url, ''), COALESCE(m.error_message, '')
			FROM posts p
			JOIN media_assets m ON m.id = p.media_asset_id
			ORDER BY p.scheduled_at DESC
			LIMIT 100
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		posts := make([]postDTO, 0)
		byID := make(map[string]int)
		for rows.Next() {
			var p postDTO
			if err := rows.Scan(
				&p.ID, &p.Title, &p.Caption, &p.Hashtags, &p.ScheduledAt, &p.Status, &p.CreatedAt,
				&p.Media.ID, &p.Media.OriginalFilename, &p.Media.Status,
				&p.Media.Width, &p.Media.Height, &p.Media.DurationSec,
				&p.Media.FileSizeBytes, &p.Media.R2PublicURL, &p.Media.ErrorMessage,
			); err == nil {
				p.Jobs = make([]postJobDTO, 0)
				byID[p.ID] = len(posts)
				posts = append(posts, p)
			}
		}

		if len(posts) > 0 {
			jobRows, err := db.QueryContext(r.Context(), `
				SELECT
					j.id, j.post_id, j.account_id, COALESCE(a.display_name, j.platform),
					j.platform, j.status, j.attempt_count, j.max_attempts,
					j.next_run_at, COALESCE(j.platform_post_id, ''), COALESCE(j.platform_permalink, ''),
					COALESCE(j.last_error, ''), j.platform_options_json, j.updated_at
				FROM publish_jobs j
				LEFT JOIN accounts a ON a.id = j.account_id
				ORDER BY j.platform ASC
			`)
			if err == nil {
				defer jobRows.Close()
				for jobRows.Next() {
					var j postJobDTO
					if err := jobRows.Scan(
						&j.ID, &j.PostID, &j.AccountID, &j.AccountName,
						&j.Platform, &j.Status, &j.Attempt, &j.MaxAttempts,
						&j.NextRunAt, &j.PostIDExt, &j.Permalink,
						&j.LastError, &j.OptionsJSON, &j.UpdatedAt,
					); err == nil {
						if idx, ok := byID[j.PostID]; ok {
							posts[idx].Jobs = append(posts[idx].Jobs, j)
						}
					}
				}
			}
		}

		writeJSON(w, http.StatusOK, map[string]any{"posts": posts})
	}
}

func createPostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MediaAssetID string `json:"media_asset_id"`
			Title        string `json:"title"`
			Caption      string `json:"caption"`
			Hashtags     string `json:"hashtags"`
			ScheduledAt  string `json:"scheduled_at"`
			IsDraft      bool   `json:"is_draft"`
			Targets      []struct {
				AccountID string         `json:"account_id"`
				Options   map[string]any `json:"options"`
			} `json:"targets"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
			return
		}
		if strings.TrimSpace(body.Title) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title wajib diisi"})
			return
		}
		if strings.TrimSpace(body.MediaAssetID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "upload video terlebih dahulu sebelum menjadwalkan post"})
			return
		}
		if !body.IsDraft && len(body.Targets) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pilih minimal 1 akun platform tujuan (hubungkan akun di tab Accounts)"})
			return
		}

		var mediaExists int
		if err := db.QueryRowContext(r.Context(), `SELECT COUNT(1) FROM media_assets WHERE id = ?`, body.MediaAssetID).Scan(&mediaExists); err != nil || mediaExists == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "media_asset_id tidak ditemukan"})
			return
		}

		schedTime := parseScheduleTime(body.ScheduledAt)
		schedStr := schedTime.UTC().Format(sqliteTimeLayout)
		postID := uuid.NewString()
		postStatus := "scheduled"
		if body.IsDraft {
			postStatus = "draft"
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		_, err = tx.ExecContext(r.Context(), `
			INSERT INTO posts (id, media_asset_id, title, caption, hashtags, scheduled_at, status)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, postID, body.MediaAssetID, strings.TrimSpace(body.Title), body.Caption, body.Hashtags, schedStr, postStatus)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		jobIDs := make([]string, 0, len(body.Targets))
		for _, t := range body.Targets {
			var plat string
			err := tx.QueryRowContext(r.Context(), `SELECT platform FROM accounts WHERE id = ?`, t.AccountID).Scan(&plat)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "akun tujuan tidak ditemukan: " + t.AccountID})
				return
			}
			optsBytes := []byte("{}")
			if len(t.Options) > 0 {
				if raw, err := json.Marshal(t.Options); err == nil {
					optsBytes = raw
				}
			}
			jobID := uuid.NewString()
			_, err = tx.ExecContext(r.Context(), `
				INSERT INTO publish_jobs (id, post_id, account_id, platform, platform_options_json, status, next_run_at)
				VALUES (?, ?, ?, ?, ?, 'pending', ?)
			`, jobID, postID, t.AccountID, plat, string(optsBytes), schedStr)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gagal membuat job untuk akun " + t.AccountID + ": " + err.Error()})
				return
			}
			jobIDs = append(jobIDs, jobID)
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		broker.Publish(Event{
			Type:    "post.created",
			Payload: map[string]any{"id": postID, "title": body.Title, "status": postStatus, "jobs": jobIDs},
		})
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":           postID,
			"status":       postStatus,
			"scheduled_at": schedStr,
			"job_ids":      jobIDs,
		})
	}
}

func updatePostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var (
			title, caption, hashtags, scheduledAt, status string
		)
		err := db.QueryRowContext(ctx, `
			SELECT title, caption, hashtags, scheduled_at, status
			FROM posts WHERE id = ?
		`, id).Scan(&title, &caption, &hashtags, &scheduledAt, &status)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "post tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var body struct {
			Title       *string `json:"title"`
			Caption     *string `json:"caption"`
			Hashtags    *string `json:"hashtags"`
			ScheduledAt *string `json:"scheduled_at"`
			Status      *string `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
			return
		}

		if body.Title != nil {
			trimmed := strings.TrimSpace(*body.Title)
			if trimmed == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title tidak boleh kosong"})
				return
			}
			title = trimmed
		}
		if body.Caption != nil {
			caption = *body.Caption
		}
		if body.Hashtags != nil {
			hashtags = *body.Hashtags
		}
		scheduleChanged := false
		if body.ScheduledAt != nil && strings.TrimSpace(*body.ScheduledAt) != "" {
			scheduledAt = parseScheduleTime(*body.ScheduledAt).UTC().Format(sqliteTimeLayout)
			scheduleChanged = true
		}
		if body.Status != nil {
			reqStatus := strings.ToLower(strings.TrimSpace(*body.Status))
			if reqStatus != "draft" && reqStatus != "scheduled" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "status hanya boleh diubah ke 'draft' atau 'scheduled'"})
				return
			}
			if reqStatus == "scheduled" {
				var jobCount int
				if err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM publish_jobs WHERE post_id = ?`, id).Scan(&jobCount); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
					return
				}
				if jobCount == 0 {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pilih minimal 1 akun tujuan sebelum menjadwalkan draf"})
					return
				}
			}
			status = reqStatus
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		_, err = tx.ExecContext(ctx, `
			UPDATE posts
			SET title = ?, caption = ?, hashtags = ?, scheduled_at = ?, status = ?, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, title, caption, hashtags, scheduledAt, status, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if scheduleChanged {
			_, err = tx.ExecContext(ctx, `
				UPDATE publish_jobs
				SET next_run_at = ?, updated_at = CURRENT_TIMESTAMP
				WHERE post_id = ? AND status = 'pending'
			`, scheduledAt, id)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		payload := map[string]any{
			"id":           id,
			"title":        title,
			"caption":      caption,
			"hashtags":     hashtags,
			"scheduled_at": scheduledAt,
			"status":       status,
		}
		if broker != nil {
			broker.Publish(Event{Type: "post.updated", Payload: payload})
		}
		writeJSON(w, http.StatusOK, payload)
	}
}

func deployPostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var exists int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(1) FROM posts WHERE id = ?`, id).Scan(&exists); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if exists == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "post tidak ditemukan"})
			return
		}

		var body struct {
			Targets []struct {
				AccountID string         `json:"account_id"`
				Options   map[string]any `json:"options"`
			} `json:"targets"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err != io.EOF {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
				return
			}
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		// Reset job pending/failed agar langsung dieksekusi scheduler
		_, err = tx.ExecContext(ctx, `
			UPDATE publish_jobs
			SET status = CASE WHEN platform_container_id IS NOT NULL AND platform_container_id != '' THEN 'polling' ELSE 'pending' END,
			    attempt_count = 0,
			    next_run_at = CURRENT_TIMESTAMP,
			    locked_at = NULL,
			    last_error = NULL,
			    updated_at = CURRENT_TIMESTAMP
			WHERE post_id = ? AND status IN ('pending', 'failed')
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		addedJobIDs := make([]string, 0, len(body.Targets))
		for _, t := range body.Targets {
			if strings.TrimSpace(t.AccountID) == "" {
				continue
			}
			var plat string
			if err := tx.QueryRowContext(ctx, `SELECT platform FROM accounts WHERE id = ?`, t.AccountID).Scan(&plat); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "akun tujuan tidak ditemukan: " + t.AccountID})
				return
			}
			optsBytes := []byte("{}")
			if len(t.Options) > 0 {
				if raw, err := json.Marshal(t.Options); err == nil {
					optsBytes = raw
				}
			}

			var existingID, existingStatus string
			err := tx.QueryRowContext(ctx, `
				SELECT id, status FROM publish_jobs WHERE post_id = ? AND account_id = ?
			`, id, t.AccountID).Scan(&existingID, &existingStatus)
			if err == nil {
				if existingStatus == "pending" || existingStatus == "failed" {
					_, _ = tx.ExecContext(ctx, `
						UPDATE publish_jobs
						SET platform_options_json = ?,
						    status = 'pending',
						    attempt_count = 0,
						    next_run_at = CURRENT_TIMESTAMP,
						    locked_at = NULL,
						    last_error = NULL,
						    updated_at = CURRENT_TIMESTAMP
						WHERE id = ?
					`, string(optsBytes), existingID)
				}
				continue
			}

			jobID := uuid.NewString()
			_, err = tx.ExecContext(ctx, `
				INSERT INTO publish_jobs (id, post_id, account_id, platform, platform_options_json, status, next_run_at)
				VALUES (?, ?, ?, ?, ?, 'pending', CURRENT_TIMESTAMP)
			`, jobID, id, t.AccountID, plat, string(optsBytes))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gagal menambah target deploy: " + err.Error()})
				return
			}
			addedJobIDs = append(addedJobIDs, jobID)
		}

		var totalJobs int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM publish_jobs WHERE post_id = ?`, id).Scan(&totalJobs); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if totalJobs == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pilih minimal 1 akun tujuan sebelum menayangkan draf"})
			return
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE posts
			SET scheduled_at = CURRENT_TIMESTAMP,
			    status = 'scheduled',
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		payload := map[string]any{
			"id":            id,
			"status":        "scheduled",
			"deployed":      true,
			"added_job_ids": addedJobIDs,
		}
		if broker != nil {
			broker.Publish(Event{Type: "post.deployed", Payload: payload})
		}
		writeJSON(w, http.StatusOK, payload)
	}
}

func duplicatePostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var mediaAssetID, title, caption, hashtags, scheduledAt string
		err := db.QueryRowContext(ctx, `
			SELECT media_asset_id, title, caption, hashtags, scheduled_at
			FROM posts WHERE id = ?
		`, id).Scan(&mediaAssetID, &title, &caption, &hashtags, &scheduledAt)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "post tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		type jobSeed struct {
			accountID   string
			platform    string
			optionsJSON string
		}
		var seeds []jobSeed
		rows, err := db.QueryContext(ctx, `
			SELECT account_id, platform, platform_options_json
			FROM publish_jobs WHERE post_id = ?
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		for rows.Next() {
			var js jobSeed
			if err := rows.Scan(&js.accountID, &js.platform, &js.optionsJSON); err == nil {
				seeds = append(seeds, js)
			}
		}
		_ = rows.Close()

		newID := uuid.NewString()
		newTitle := title + " (Salinan)"

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		_, err = tx.ExecContext(ctx, `
			INSERT INTO posts (id, media_asset_id, title, caption, hashtags, scheduled_at, status)
			VALUES (?, ?, ?, ?, ?, ?, 'draft')
		`, newID, mediaAssetID, newTitle, caption, hashtags, scheduledAt)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		clonedJobIDs := make([]string, 0, len(seeds))
		for _, js := range seeds {
			jobID := uuid.NewString()
			_, err = tx.ExecContext(ctx, `
				INSERT INTO publish_jobs (id, post_id, account_id, platform, platform_options_json, status, next_run_at)
				VALUES (?, ?, ?, ?, ?, 'pending', ?)
			`, jobID, newID, js.accountID, js.platform, js.optionsJSON, scheduledAt)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			clonedJobIDs = append(clonedJobIDs, jobID)
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if broker != nil {
			broker.Publish(Event{
				Type:    "post.created",
				Payload: map[string]any{"id": newID, "title": newTitle, "status": "draft", "jobs": clonedJobIDs},
			})
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":     newID,
			"status": "draft",
		})
	}
}

func retryAllFailedJobsHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		rows, err := db.QueryContext(ctx, `
			SELECT j.id, j.post_id, COALESCE(j.platform_container_id, '')
			FROM publish_jobs j
			JOIN posts p ON p.id = j.post_id
			JOIN media_assets m ON m.id = p.media_asset_id
			WHERE j.status = 'failed'
			  AND m.status != 'cleaned'
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		type failedTarget struct {
			id          string
			postID      string
			containerID string
		}
		var targets []failedTarget
		for rows.Next() {
			var ft failedTarget
			if err := rows.Scan(&ft.id, &ft.postID, &ft.containerID); err == nil {
				targets = append(targets, ft)
			}
		}
		_ = rows.Close()

		if len(targets) == 0 {
			writeJSON(w, http.StatusOK, map[string]int{"retried": 0})
			return
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		affectedPosts := make(map[string]struct{})
		for _, ft := range targets {
			nextStatus := "pending"
			if ft.containerID != "" {
				nextStatus = "polling"
			}
			_, err := tx.ExecContext(ctx, `
				UPDATE publish_jobs
				SET status = ?,
				    attempt_count = 0,
				    next_run_at = CURRENT_TIMESTAMP,
				    locked_at = NULL,
				    last_error = NULL,
				    updated_at = CURRENT_TIMESTAMP
				WHERE id = ?
			`, nextStatus, ft.id)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			_, _ = tx.ExecContext(ctx, `
				INSERT INTO job_logs (publish_job_id, level, message)
				VALUES (?, 'info', 'Bulk retry gagal dipicu dari dashboard')
			`, ft.id)
			affectedPosts[ft.postID] = struct{}{}
		}

		for postID := range affectedPosts {
			_, _ = tx.ExecContext(ctx, `
				UPDATE posts SET status = 'scheduled', updated_at = CURRENT_TIMESTAMP WHERE id = ?
			`, postID)
		}

		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if broker != nil {
			broker.Publish(Event{
				Type:    "job.retried",
				Payload: map[string]any{"retried": len(targets)},
			})
		}
		writeJSON(w, http.StatusOK, map[string]int{"retried": len(targets)})
	}
}

func deletePostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		res, err := db.ExecContext(r.Context(), `DELETE FROM posts WHERE id = ?`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "post tidak ditemukan"})
			return
		}
		broker.Publish(Event{Type: "post.deleted", Payload: map[string]string{"id": id}})
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "deleted": "true"})
	}
}

func retryJobHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var postID, containerID string
		err := db.QueryRowContext(r.Context(), `
			SELECT post_id, COALESCE(platform_container_id, '')
			FROM publish_jobs WHERE id = ?
		`, id).Scan(&postID, &containerID)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "job tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		nextStatus := "pending"
		if containerID != "" {
			nextStatus = "polling"
		}
		// Job yang sudah tayang akan terkirim dua kali, dan yang masih terjadwal akan tayang terlalu awal
		res, err := db.ExecContext(r.Context(), `
			UPDATE publish_jobs
			SET status = ?,
			    attempt_count = 0,
			    next_run_at = CURRENT_TIMESTAMP,
			    locked_at = NULL,
			    last_error = NULL,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = ? AND (status = 'failed' OR (status = 'pending' AND COALESCE(last_error, '') != ''))
		`, nextStatus, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "hanya job yang gagal yang bisa dicoba lagi"})
			return
		}
		_, _ = db.ExecContext(r.Context(), `UPDATE posts SET status = 'scheduled', updated_at = CURRENT_TIMESTAMP WHERE id = ?`, postID)
		_, _ = db.ExecContext(r.Context(), `INSERT INTO job_logs (publish_job_id, level, message) VALUES (?, 'info', 'Manual retry dipicu dari dashboard')`, id)

		broker.Publish(Event{Type: "job.retried", Payload: map[string]string{"id": id, "post_id": postID, "status": nextStatus}})
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": nextStatus})
	}
}

func listJobLogsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		rows, err := db.QueryContext(r.Context(), `
			SELECT id, level, message, created_at
			FROM job_logs
			WHERE publish_job_id = ?
			ORDER BY id DESC
			LIMIT 100
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		logs := make([]map[string]any, 0)
		for rows.Next() {
			var lid int64
			var level, msg, created string
			if err := rows.Scan(&lid, &level, &msg, &created); err == nil {
				logs = append(logs, map[string]any{
					"id":         lid,
					"level":      level,
					"message":    msg,
					"created_at": created,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
	}
}

func parseScheduleTime(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Now().UTC()
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		sqliteTimeLayout,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Now().UTC()
}
