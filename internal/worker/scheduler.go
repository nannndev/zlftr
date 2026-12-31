package worker

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/storage"
)

type Scheduler struct {
	db          *sql.DB
	ffmpeg      *media.Processor
	r2          *storage.R2Client
	cipher      *crypto.Cipher
	broker      *api.SSEBroker
	ffmpegSlots chan struct{}
}

func NewScheduler(
	db *sql.DB,
	ffmpeg *media.Processor,
	r2 *storage.R2Client,
	cipher *crypto.Cipher,
	broker *api.SSEBroker,
) *Scheduler {
	return &Scheduler{
		db:          db,
		ffmpeg:      ffmpeg,
		r2:          r2,
		cipher:      cipher,
		broker:      broker,
		ffmpegSlots: make(chan struct{}, 1), // Batasi 1 proses FFmpeg bersamaan
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	s.recoverStaleJobs(ctx)

	jobTicker := time.NewTicker(5 * time.Second)
	refreshTicker := time.NewTicker(1 * time.Hour)
	defer jobTicker.Stop()
	defer refreshTicker.Stop()

	log.Println("worker scheduler berjalan (poll 5 detik, token refresher 1 jam)")
	for {
		select {
		case <-ctx.Done():
			return
		case <-jobTicker.C:
			s.tickJobs(ctx)
		case <-refreshTicker.C:
			s.refreshExpiringTokens(ctx)
		}
	}
}

func (s *Scheduler) recoverStaleJobs(ctx context.Context) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE publish_jobs
		SET status = CASE WHEN platform_container_id IS NOT NULL THEN 'polling' ELSE 'pending' END,
		    locked_at = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE status = 'processing'
		  AND locked_at < datetime('now', '-15 minutes')
	`)
	if err != nil {
		log.Printf("gagal recover stale jobs: %v", err)
	}
}

func (s *Scheduler) tickJobs(_ context.Context) {
	// TODO Phase 2: ambil publish_jobs WHERE status IN ('pending','polling') AND next_run_at <= CURRENT_TIMESTAMP
}

func (s *Scheduler) refreshExpiringTokens(_ context.Context) {
	// TODO Phase 2: refresh akun dengan token_expires_at < datetime('now', '+24 hours')
}
