package worker

import (
	"context"
	"log"

	"github.com/username/zlftr/internal/api"
)

func (s *Scheduler) tickAnalytics(ctx context.Context) {
	synced, errs := s.SyncAnalytics(ctx)
	if synced > 0 || errs > 0 {
		log.Printf("analytics sync selesai: synced=%d errors=%d", synced, errs)
	}
}

// SyncAnalytics menyinkronkan metrik performa untuk seluruh publish_jobs yang berstatus published.
func (s *Scheduler) SyncAnalytics(ctx context.Context) (int, int) {
	return api.SyncPublishedMetrics(ctx, s.db, s.cipher, s.providers, s.broker)
}
