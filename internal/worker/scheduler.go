package worker

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/notify"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/storage"
)

const sqliteTimeLayout = "2006-01-02 15:04:05"

type Scheduler struct {
	cfg           config.Config
	db            *sql.DB
	ffmpeg        *media.Processor
	r2            *storage.R2Client
	cipher        *crypto.Cipher
	broker        *api.SSEBroker
	providers     *platform.Registry
	notifier      *notify.Notifier
	ffmpegSlots   chan struct{}
	transcodeKick chan struct{}
}

func NewScheduler(
	cfg config.Config,
	db *sql.DB,
	ffmpeg *media.Processor,
	r2 *storage.R2Client,
	cipher *crypto.Cipher,
	broker *api.SSEBroker,
	providers *platform.Registry,
	notifier *notify.Notifier,
) *Scheduler {
	return &Scheduler{
		cfg:           cfg,
		db:            db,
		ffmpeg:        ffmpeg,
		r2:            r2,
		cipher:        cipher,
		broker:        broker,
		providers:     providers,
		notifier:      notifier,
		ffmpegSlots:   make(chan struct{}, 1), // Batasi 1 proses FFmpeg bersamaan
		transcodeKick: make(chan struct{}, 4),
	}
}

// TriggerTranscode membangunkan worker transcoding segera setelah video diunggah.
func (s *Scheduler) TriggerTranscode() {
	select {
	case s.transcodeKick <- struct{}{}:
	default:
	}
}

func (s *Scheduler) Start(ctx context.Context) {
	s.recoverStaleWork(ctx)

	jobTicker := time.NewTicker(5 * time.Second)
	cleanTicker := time.NewTicker(30 * time.Second)
	refreshTicker := time.NewTicker(1 * time.Hour)
	analyticsTicker := time.NewTicker(30 * time.Minute)
	defer jobTicker.Stop()
	defer cleanTicker.Stop()
	defer refreshTicker.Stop()
	defer analyticsTicker.Stop()

	log.Println("worker scheduler berjalan (poll 5d, cleaner 30d, analytics 30m, token refresher 1j)")

	// Jalankan satu kali saat startup
	s.tickTranscode(ctx)
	s.refreshExpiringTokens(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.transcodeKick:
			s.tickTranscode(ctx)
		case <-jobTicker.C:
			s.tickTranscode(ctx)
			s.tickJobs(ctx)
		case <-cleanTicker.C:
			s.tickCleanup(ctx)
		case <-refreshTicker.C:
			s.refreshExpiringTokens(ctx)
		case <-analyticsTicker.C:
			s.tickAnalytics(ctx)
		}
	}
}

func (s *Scheduler) recoverStaleWork(ctx context.Context) {
	// Reset publish_jobs yang terkunci >15 menit (idempotency & crash recovery)
	_, err := s.db.ExecContext(ctx, `
		UPDATE publish_jobs
		SET status = CASE WHEN platform_container_id IS NOT NULL AND platform_container_id != '' THEN 'polling' ELSE 'pending' END,
		    locked_at = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE status = 'processing'
		  AND datetime(locked_at) < datetime('now', '-15 minutes')
	`)
	if err != nil {
		log.Printf("gagal recover stale publish_jobs: %v", err)
	}

	// Reset media_assets yang sempat terputus saat transcoding/staging
	_, err = s.db.ExecContext(ctx, `
		UPDATE media_assets
		SET status = 'uploaded'
		WHERE status IN ('transcoding', 'staging')
		  AND local_raw_path IS NOT NULL AND local_raw_path != ''
	`)
	if err != nil {
		log.Printf("gagal recover stale media_assets: %v", err)
	}
}
