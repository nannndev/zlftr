package api

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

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
		)
		err := db.QueryRowContext(r.Context(), `
			SELECT original_filename, status,
			       COALESCE(r2_public_url, ''), COALESCE(error_message, ''),
			       file_size_bytes, duration_sec, width, height,
			       created_at, COALESCE(cleaned_at, '')
			FROM media_assets
			WHERE id = ?
		`, id).Scan(&origName, &status, &r2URL, &errMsg, &sizeBytes, &duration, &width, &height, &createdAt, &cleanedAt)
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
		})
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
