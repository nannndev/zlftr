package worker

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/username/zlftr/internal/api"
)

// tickTranscode mengambil maksimal 1 media_asset berstatus 'uploaded' dan memprosesnya
// secara berurutan lewat semaphore kapasitas 1 agar RAM/CPU VPS tetap aman.
func (s *Scheduler) tickTranscode(ctx context.Context) {
	select {
	case s.ffmpegSlots <- struct{}{}:
	default:
		// 1 slot FFmpeg sedang dipakai
		return
	}

	var id, rawPath, origName string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, COALESCE(local_raw_path, ''), original_filename
		FROM media_assets
		WHERE status = 'uploaded' AND local_raw_path IS NOT NULL AND local_raw_path != ''
		ORDER BY created_at ASC
		LIMIT 1
	`).Scan(&id, &rawPath, &origName)
	if err != nil {
		<-s.ffmpegSlots
		if err != sql.ErrNoRows {
			log.Printf("transcoder query error: %v", err)
		}
		return
	}

	go func() {
		defer func() { <-s.ffmpegSlots }()
		s.processMediaAsset(ctx, id, rawPath, origName)
	}()
}

func (s *Scheduler) processMediaAsset(ctx context.Context, assetID, rawPath, origName string) {
	failAsset := func(msg string) {
		log.Printf("media %s gagal: %s", assetID, msg)
		_, _ = s.db.ExecContext(ctx, `
			UPDATE media_assets SET status = 'failed', error_message = ? WHERE id = ?
		`, msg, assetID)
		s.broker.Publish(api.Event{
			Type:    "media.failed",
			Payload: map[string]any{"id": assetID, "status": "failed", "error": msg},
		})
	}

	_, _ = s.db.ExecContext(ctx, `UPDATE media_assets SET status = 'transcoding', error_message = NULL WHERE id = ?`, assetID)
	s.broker.Publish(api.Event{
		Type:    "media.transcoding",
		Payload: map[string]any{"id": assetID, "status": "transcoding", "filename": origName},
	})

	readyPath := rawPath
	var width, height int
	var durationSec float64

	if s.ffmpeg.IsAvailable() {
		meta, err := s.ffmpeg.Probe(ctx, rawPath)
		if err != nil {
			failAsset(fmt.Sprintf("ffprobe gagal membaca video: %v", err))
			return
		}
		width, height, durationSec = meta.Width, meta.Height, meta.DurationSec

		if s.ffmpeg.NeedsNormalization(meta) {
			outPath := filepath.Join(s.cfg.TmpDir, assetID+"_ready.mp4")
			if err := s.ffmpeg.Normalize9x16(ctx, rawPath, outPath); err != nil {
				failAsset(err.Error())
				return
			}
			readyPath = outPath
			if normMeta, err := s.ffmpeg.Probe(ctx, readyPath); err == nil {
				width, height, durationSec = normMeta.Width, normMeta.Height, normMeta.DurationSec
			}
		}
	} else {
		log.Printf("peringatan: ffmpeg/ffprobe tidak ditemukan di PATH, melewati normalisasi untuk media %s", assetID)
	}

	var fileSize int64
	if st, err := os.Stat(readyPath); err == nil {
		fileSize = st.Size()
	}

	// Tahap staging ke Cloudflare R2 jika dikonfigurasi
	var r2Key, r2URL string
	if s.r2 != nil && s.r2.IsConfigured() {
		_, _ = s.db.ExecContext(ctx, `
			UPDATE media_assets
			SET status = 'staging', local_ready_path = ?, width = ?, height = ?, duration_sec = ?, file_size_bytes = ?
			WHERE id = ?
		`, readyPath, width, height, durationSec, fileSize, assetID)
		s.broker.Publish(api.Event{
			Type: "media.staging",
			Payload: map[string]any{
				"id": assetID, "status": "staging", "width": width, "height": height, "duration_sec": durationSec,
			},
		})

		r2Key = fmt.Sprintf("staging/%s.mp4", assetID)
		uploadedURL, err := s.r2.UploadStaging(ctx, r2Key, readyPath)
		if err != nil {
			failAsset(fmt.Sprintf("staging R2 gagal: %v", err))
			return
		}
		r2URL = uploadedURL
	}

	_, err := s.db.ExecContext(ctx, `
		UPDATE media_assets
		SET status = 'ready',
		    local_ready_path = ?,
		    r2_object_key = ?,
		    r2_public_url = ?,
		    width = ?,
		    height = ?,
		    duration_sec = ?,
		    file_size_bytes = ?,
		    error_message = NULL
		WHERE id = ?
	`, readyPath, r2Key, r2URL, width, height, durationSec, fileSize, assetID)
	if err != nil {
		log.Printf("gagal update status ready untuk media %s: %v", assetID, err)
		return
	}

	hasCover := false
	var existingCovers int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM media_covers WHERE media_asset_id = ?`, assetID).Scan(&existingCovers)
	if existingCovers > 0 {
		hasCover = true
	} else if s.ffmpeg != nil && s.ffmpeg.IsAvailable() {
		coverPath := filepath.Join(s.cfg.TmpDir, assetID+"_cover.jpg")
		offset := 0.2
		if durationSec > 0 && durationSec < 0.2 {
			offset = 0
		}
		extractErr := s.ffmpeg.ExtractFrameJPEG(ctx, readyPath, coverPath, offset)
		if extractErr != nil && offset > 0 {
			offset = 0
			extractErr = s.ffmpeg.ExtractFrameJPEG(ctx, readyPath, coverPath, 0)
		}
		if extractErr == nil {
			if _, dbErr := s.db.ExecContext(ctx, `
				INSERT INTO media_covers (media_asset_id, local_cover_path, offset_sec, mime_type, updated_at)
				VALUES (?, ?, ?, 'image/jpeg', CURRENT_TIMESTAMP)
				ON CONFLICT(media_asset_id) DO NOTHING
			`, assetID, coverPath, offset); dbErr == nil {
				hasCover = true
				s.broker.Publish(api.Event{
					Type:    "media.cover_updated",
					Payload: map[string]any{"id": assetID, "has_cover": true},
				})
			}
		}
	}

	s.broker.Publish(api.Event{
		Type: "media.ready",
		Payload: map[string]any{
			"id":            assetID,
			"status":        "ready",
			"width":         width,
			"height":        height,
			"duration_sec":  durationSec,
			"r2_public_url": r2URL,
			"has_cover":     hasCover,
		},
	})
}
