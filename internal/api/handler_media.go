package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type mediaItemDTO struct {
	ID               string  `json:"id"`
	OriginalFilename string  `json:"original_filename"`
	Status           string  `json:"status"`
	Width            int64   `json:"width"`
	Height           int64   `json:"height"`
	DurationSec      float64 `json:"duration_sec"`
	FileSizeBytes    int64   `json:"file_size_bytes"`
	R2PublicURL      string  `json:"r2_public_url"`
	ErrorMessage     string  `json:"error_message"`
	CreatedAt        string  `json:"created_at"`
	CleanedAt        string  `json:"cleaned_at"`
	PostCount        int64   `json:"post_count"`
	PublishedCount   int64   `json:"published_count"`
	HasCover         bool    `json:"has_cover"`
}

func listMediaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
		searchQ := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

		var where []string
		var args []any
		if statusFilter != "" && statusFilter != "all" {
			where = append(where, "m.status = ?")
			args = append(args, statusFilter)
		}
		if searchQ != "" {
			where = append(where, "LOWER(m.original_filename) LIKE ?")
			args = append(args, "%"+searchQ+"%")
		}

		query := `
			SELECT
				m.id, m.original_filename, m.status,
				COALESCE(m.width, 0), COALESCE(m.height, 0), COALESCE(m.duration_sec, 0),
				COALESCE(m.file_size_bytes, 0), COALESCE(m.r2_public_url, ''),
				COALESCE(m.error_message, ''), m.created_at, COALESCE(m.cleaned_at, ''),
				(SELECT COUNT(1) FROM posts p WHERE p.media_asset_id = m.id) AS post_count,
				(SELECT COUNT(1) FROM publish_jobs j JOIN posts p ON p.id = j.post_id WHERE p.media_asset_id = m.id AND j.status = 'published') AS published_count,
				EXISTS(SELECT 1 FROM media_covers mc WHERE mc.media_asset_id = m.id) AS has_cover
			FROM media_assets m`
		if len(where) > 0 {
			query += " WHERE " + strings.Join(where, " AND ")
		}
		query += " ORDER BY m.created_at DESC LIMIT 200"

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		items := make([]mediaItemDTO, 0)
		for rows.Next() {
			var item mediaItemDTO
			if err := rows.Scan(
				&item.ID, &item.OriginalFilename, &item.Status,
				&item.Width, &item.Height, &item.DurationSec,
				&item.FileSizeBytes, &item.R2PublicURL,
				&item.ErrorMessage, &item.CreatedAt, &item.CleanedAt,
				&item.PostCount, &item.PublishedCount, &item.HasCover,
			); err == nil {
				items = append(items, item)
			}
		}

		writeJSON(w, http.StatusOK, map[string]any{"media": items})
	}
}

func deleteMediaHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")
		force := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true")

		var rawPath, readyPath, r2Key, coverPath string
		err := d.DB.QueryRowContext(ctx, `
			SELECT
				COALESCE(m.local_raw_path, ''),
				COALESCE(m.local_ready_path, ''),
				COALESCE(m.r2_object_key, ''),
				COALESCE(mc.local_cover_path, '')
			FROM media_assets m
			LEFT JOIN media_covers mc ON mc.media_asset_id = m.id
			WHERE m.id = ?
		`, id).Scan(&rawPath, &readyPath, &r2Key, &coverPath)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "media tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var postCount int64
		if err := d.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM posts WHERE media_asset_id = ?`, id).Scan(&postCount); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if postCount > 0 && !force {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":      "media masih digunakan oleh post; gunakan ?force=true untuk menghapus beserta post terkait",
				"post_count": postCount,
			})
			return
		}

		tx, err := d.DB.BeginTx(ctx, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer func() { _ = tx.Rollback() }()

		if postCount > 0 && force {
			if _, err := tx.ExecContext(ctx, `DELETE FROM posts WHERE media_asset_id = ?`, id); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_assets WHERE id = ?`, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		// Hapus object R2 jika terkonfigurasi
		if r2Key != "" && d.R2 != nil && d.R2.IsConfigured() {
			_ = d.R2.DeleteStaging(ctx, r2Key)
		}
		// Hapus file lokal
		if rawPath != "" {
			_ = os.Remove(rawPath)
		}
		if readyPath != "" && readyPath != rawPath {
			_ = os.Remove(readyPath)
		}
		if coverPath != "" {
			_ = os.Remove(coverPath)
		}

		if d.Broker != nil {
			d.Broker.Publish(Event{
				Type:    "media.deleted",
				Payload: map[string]any{"id": id, "forced": force},
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "deleted": true})
	}
}

func retranscodeMediaHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var status string
		err := d.DB.QueryRowContext(ctx, `SELECT status FROM media_assets WHERE id = ?`, id).Scan(&status)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "media tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if status != "failed" && status != "uploaded" {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": fmt.Sprintf("retranscode hanya diizinkan untuk media berstatus 'failed' atau 'uploaded' (status saat ini: %s)", status),
			})
			return
		}

		_, err = d.DB.ExecContext(ctx, `
			UPDATE media_assets
			SET status = 'uploaded', error_message = NULL
			WHERE id = ?
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if d.Broker != nil {
			d.Broker.Publish(Event{
				Type:    "media.uploaded",
				Payload: map[string]any{"id": id, "status": "uploaded"},
			})
		}
		if d.OnMediaUpload != nil {
			d.OnMediaUpload()
		}

		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "uploaded"})
	}
}

var allowedVideoExts = map[string]bool{
	".mp4":  true,
	".mov":  true,
	".m4v":  true,
	".webm": true,
	".mkv":  true,
}

func uploadMediaHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		maxBytes := d.Config.MaxUploadMB << 20
		if maxBytes <= 0 {
			maxBytes = 512 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gagal membaca file upload (maks " + fmt.Sprintf("%d MB", d.Config.MaxUploadMB) + ")"})
			return
		}

		file, header, err := r.FormFile("video")
		if err != nil {
			file, header, err = r.FormFile("file")
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "field file 'video' wajib disertakan"})
			return
		}
		defer file.Close()

		ext := strings.ToLower(filepath.Ext(header.Filename))
		if ext == "" {
			ext = ".mp4"
		}
		if !allowedVideoExts[ext] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format video tidak didukung (gunakan .mp4, .mov, .m4v, .webm, atau .mkv)"})
			return
		}

		if err := os.MkdirAll(d.Config.TmpDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menyiapkan folder tmp"})
			return
		}

		assetID := uuid.NewString()
		rawPath := filepath.Join(d.Config.TmpDir, assetID+"_raw"+ext)

		dst, err := os.Create(rawPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menyimpan file sementara"})
			return
		}
		written, copyErr := io.Copy(dst, file)
		closeErr := dst.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(rawPath)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menulis file video"})
			return
		}

		_, err = d.DB.ExecContext(r.Context(), `
			INSERT INTO media_assets (id, original_filename, local_raw_path, file_size_bytes, status)
			VALUES (?, ?, ?, ?, 'uploaded')
		`, assetID, header.Filename, rawPath, written)
		if err != nil {
			_ = os.Remove(rawPath)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		d.Broker.Publish(Event{
			Type: "media.uploaded",
			Payload: map[string]any{
				"id":                assetID,
				"original_filename": header.Filename,
				"file_size_bytes":   written,
				"status":            "uploaded",
			},
		})
		if d.OnMediaUpload != nil {
			d.OnMediaUpload()
		}

		writeJSON(w, http.StatusCreated, map[string]any{
			"id":                assetID,
			"original_filename": header.Filename,
			"file_size_bytes":   written,
			"status":            "uploaded",
		})
	}
}

func getMediaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var (
			origName, status, r2URL, errMsg, createdAt, cleanedAt string
			sizeBytes                                             sql.NullInt64
			duration                                              sql.NullFloat64
			width, height                                         sql.NullInt64
			hasCover                                              bool
		)
		err := db.QueryRowContext(r.Context(), `
			SELECT m.original_filename, m.status,
			       COALESCE(m.r2_public_url, ''), COALESCE(m.error_message, ''),
			       m.file_size_bytes, m.duration_sec, m.width, m.height,
			       m.created_at, COALESCE(m.cleaned_at, ''),
			       EXISTS(SELECT 1 FROM media_covers mc WHERE mc.media_asset_id = m.id)
			FROM media_assets m
			WHERE m.id = ?
		`, id).Scan(&origName, &status, &r2URL, &errMsg, &sizeBytes, &duration, &width, &height, &createdAt, &cleanedAt, &hasCover)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "media tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"id":                id,
			"original_filename": origName,
			"status":            status,
			"r2_public_url":     r2URL,
			"error_message":     errMsg,
			"file_size_bytes":   sizeBytes.Int64,
			"duration_sec":      duration.Float64,
			"width":             width.Int64,
			"height":            height.Int64,
			"created_at":        createdAt,
			"cleaned_at":        cleanedAt,
			"has_cover":         hasCover,
		})
	}
}

var allowedCoverExts = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

func setMediaCoverHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var readyPath, rawPath, oldCoverPath string
		err := d.DB.QueryRowContext(ctx, `
			SELECT
				COALESCE(m.local_ready_path, ''),
				COALESCE(m.local_raw_path, ''),
				COALESCE(mc.local_cover_path, '')
			FROM media_assets m
			LEFT JOIN media_covers mc ON mc.media_asset_id = m.id
			WHERE m.id = ?
		`, id).Scan(&readyPath, &rawPath, &oldCoverPath)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "media tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if err := os.MkdirAll(d.Config.TmpDir, 0o755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menyiapkan folder tmp"})
			return
		}

		var coverPath, mimeType string
		var offsetSec float64

		ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
		if strings.HasPrefix(ct, "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
			if err := r.ParseMultipartForm(10 << 20); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gagal membaca file sampul (maks 10 MB)"})
				return
			}
			file, header, err := r.FormFile("cover")
			if err != nil {
				file, header, err = r.FormFile("file")
			}
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "field file 'cover' wajib disertakan"})
				return
			}
			defer file.Close()

			ext := strings.ToLower(filepath.Ext(header.Filename))
			if ext == "" {
				switch strings.ToLower(header.Header.Get("Content-Type")) {
				case "image/png":
					ext = ".png"
				case "image/webp":
					ext = ".webp"
				case "image/jpeg", "image/jpg":
					ext = ".jpg"
				}
			}
			var ok bool
			mimeType, ok = allowedCoverExts[ext]
			if !ok {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format sampul tidak didukung (gunakan .jpg, .png, atau .webp)"})
				return
			}

			coverPath = filepath.Join(d.Config.TmpDir, id+"_cover"+ext)
			dst, err := os.Create(coverPath)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menyimpan file sampul"})
				return
			}
			_, copyErr := io.Copy(dst, file)
			closeErr := dst.Close()
			if copyErr != nil || closeErr != nil {
				_ = os.Remove(coverPath)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal menulis file sampul"})
				return
			}
		} else {
			var body struct {
				OffsetSec float64 `json:"offset_sec"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
				return
			}
			if body.OffsetSec < 0 {
				body.OffsetSec = 0
			}
			offsetSec = body.OffsetSec

			if d.FFmpeg == nil || !d.FFmpeg.IsAvailable() {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "FFmpeg belum tersedia di server untuk mengekstrak frame sampul"})
				return
			}

			videoSource := readyPath
			if videoSource == "" {
				videoSource = rawPath
			}
			if videoSource != "" {
				if _, stErr := os.Stat(videoSource); stErr != nil && rawPath != "" && rawPath != videoSource {
					videoSource = rawPath
				}
			}
			if videoSource == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file video lokal sudah tidak tersedia untuk ekstraksi frame"})
				return
			}
			if _, stErr := os.Stat(videoSource); stErr != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file video lokal tidak ditemukan"})
				return
			}

			coverPath = filepath.Join(d.Config.TmpDir, id+"_cover.jpg")
			mimeType = "image/jpeg"
			if err := d.FFmpeg.ExtractFrameJPEG(ctx, videoSource, coverPath, offsetSec); err != nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
				return
			}
		}

		_, err = d.DB.ExecContext(ctx, `
			INSERT INTO media_covers (media_asset_id, local_cover_path, offset_sec, mime_type, updated_at)
			VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(media_asset_id) DO UPDATE SET
				local_cover_path = excluded.local_cover_path,
				offset_sec = excluded.offset_sec,
				mime_type = excluded.mime_type,
				updated_at = CURRENT_TIMESTAMP
		`, id, coverPath, offsetSec, mimeType)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if oldCoverPath != "" && oldCoverPath != coverPath {
			_ = os.Remove(oldCoverPath)
		}

		if d.Broker != nil {
			d.Broker.Publish(Event{
				Type:    "media.cover_updated",
				Payload: map[string]any{"id": id, "has_cover": true},
			})
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"id":        id,
			"has_cover": true,
			"cover_url": "/api/media/" + id + "/cover",
		})
	}
}

func getMediaCoverHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var coverPath, mimeType string
		err := db.QueryRowContext(r.Context(), `
			SELECT local_cover_path, COALESCE(mime_type, 'image/jpeg')
			FROM media_covers WHERE media_asset_id = ?
		`, id).Scan(&coverPath, &mimeType)
		if err == sql.ErrNoRows || coverPath == "" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "sampul belum tersedia"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if _, err := os.Stat(coverPath); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "file sampul tidak ditemukan"})
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if mimeType != "" {
			w.Header().Set("Content-Type", mimeType)
		}
		http.ServeFile(w, r, coverPath)
	}
}

func deleteMediaCoverHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id := chi.URLParam(r, "id")

		var exists int
		if err := d.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM media_assets WHERE id = ?`, id).Scan(&exists); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if exists == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "media tidak ditemukan"})
			return
		}

		var coverPath string
		_ = d.DB.QueryRowContext(ctx, `SELECT COALESCE(local_cover_path, '') FROM media_covers WHERE media_asset_id = ?`, id).Scan(&coverPath)
		_, err := d.DB.ExecContext(ctx, `DELETE FROM media_covers WHERE media_asset_id = ?`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if coverPath != "" {
			_ = os.Remove(coverPath)
		}

		if d.Broker != nil {
			d.Broker.Publish(Event{
				Type:    "media.cover_updated",
				Payload: map[string]any{"id": id, "has_cover": false},
			})
		}

		writeJSON(w, http.StatusOK, map[string]any{"id": id, "deleted": true})
	}
}

func streamMediaHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var readyPath, rawPath string
		err := db.QueryRowContext(r.Context(), `
			SELECT COALESCE(local_ready_path, ''), COALESCE(local_raw_path, '')
			FROM media_assets WHERE id = ?
		`, id).Scan(&readyPath, &rawPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		target := readyPath
		if target == "" {
			target = rawPath
		}
		if target == "" {
			http.NotFound(w, r)
			return
		}
		if _, err := os.Stat(target); err != nil {
			if rawPath != "" && rawPath != target {
				if _, err2 := os.Stat(rawPath); err2 == nil {
					http.ServeFile(w, r, rawPath)
					return
				}
			}
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, target)
	}
}
