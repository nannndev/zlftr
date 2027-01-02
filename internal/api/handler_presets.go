package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type captionPresetDTO struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Caption   string `json:"caption"`
	Hashtags  string `json:"hashtags"`
	CreatedAt string `json:"created_at"`
}

func listPresetsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT id, name, caption, hashtags, created_at
			FROM caption_presets
			ORDER BY created_at DESC
			LIMIT 200
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		presets := make([]captionPresetDTO, 0)
		for rows.Next() {
			var p captionPresetDTO
			if err := rows.Scan(&p.ID, &p.Name, &p.Caption, &p.Hashtags, &p.CreatedAt); err == nil {
				presets = append(presets, p)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"presets": presets})
	}
}

func createPresetHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     string `json:"name"`
			Caption  string `json:"caption"`
			Hashtags string `json:"hashtags"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nama preset wajib diisi"})
			return
		}

		id := uuid.NewString()
		_, err := db.ExecContext(r.Context(), `
			INSERT INTO caption_presets (id, name, caption, hashtags)
			VALUES (?, ?, ?, ?)
		`, id, name, body.Caption, body.Hashtags)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var createdAt string
		_ = db.QueryRowContext(r.Context(), `SELECT created_at FROM caption_presets WHERE id = ?`, id).Scan(&createdAt)

		writeJSON(w, http.StatusCreated, captionPresetDTO{
			ID:        id,
			Name:      name,
			Caption:   body.Caption,
			Hashtags:  body.Hashtags,
			CreatedAt: createdAt,
		})
	}
}

func deletePresetHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		res, err := db.ExecContext(r.Context(), `DELETE FROM caption_presets WHERE id = ?`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "preset tidak ditemukan"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "deleted": true})
	}
}
