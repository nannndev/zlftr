package worker

import (
	"context"
	"log"
	"os"

	"github.com/username/zlftr/internal/api"
)

// tickCleanup menghapus file sementara lokal & object Cloudflare R2 untuk media_assets
// yang seluruh publish_jobs-nya sudah tayang, atau gagal lebih dari 7 hari yang lalu.
// Selama 7 hari itu file dipertahankan supaya job yang gagal masih bisa dicoba lagi.
func (s *Scheduler) tickCleanup(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			m.id,
			COALESCE(m.local_raw_path, ''),
			COALESCE(m.local_ready_path, ''),
			COALESCE(m.r2_object_key, ''),
			COALESCE(mc.local_cover_path, '')
		FROM media_assets m
		LEFT JOIN media_covers mc ON mc.media_asset_id = m.id
		WHERE m.status IN ('ready', 'failed')
		  AND EXISTS (
		      SELECT 1 FROM posts p
		      JOIN publish_jobs j ON j.post_id = p.id
		      WHERE p.media_asset_id = m.id
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM posts p
		      JOIN publish_jobs j ON j.post_id = p.id
		      WHERE p.media_asset_id = m.id
		        AND j.status != 'published'
		        AND NOT (j.status = 'failed' AND datetime(j.updated_at) <= datetime('now', '-7 days'))
		  )
		LIMIT 10
	`)
	if err != nil {
		log.Printf("cleaner query error: %v", err)
		return
	}

	type cleanTarget struct {
		id        string
		rawPath   string
		readyPath string
		r2Key     string
		coverPath string
	}
	var targets []cleanTarget
	for rows.Next() {
		var t cleanTarget
		if err := rows.Scan(&t.id, &t.rawPath, &t.readyPath, &t.r2Key, &t.coverPath); err == nil {
			targets = append(targets, t)
		}
	}
	_ = rows.Close()

	for _, t := range targets {
		if t.r2Key != "" && s.r2 != nil && s.r2.IsConfigured() {
			if err := s.r2.DeleteStaging(ctx, t.r2Key); err != nil {
				log.Printf("cleaner gagal hapus R2 key %s: %v", t.r2Key, err)
				continue
			}
		}
		if t.rawPath != "" {
			_ = os.Remove(t.rawPath)
		}
		if t.readyPath != "" && t.readyPath != t.rawPath {
			_ = os.Remove(t.readyPath)
		}
		if t.coverPath != "" {
			_ = os.Remove(t.coverPath)
			_, _ = s.db.ExecContext(ctx, `DELETE FROM media_covers WHERE media_asset_id = ?`, t.id)
		}

		_, err := s.db.ExecContext(ctx, `
			UPDATE media_assets
			SET status = 'cleaned', cleaned_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, t.id)
		if err == nil {
			log.Printf("media %s berhasil dibersihkan dari disk lokal & R2", t.id)
			s.broker.Publish(api.Event{
				Type:    "media.cleaned",
				Payload: map[string]any{"id": t.id, "status": "cleaned"},
			})
		}
	}
}
