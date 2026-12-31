package api

import (
	"database/sql"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/username/zlftr/internal/config"
)

type Deps struct {
	Config config.Config
	DB     *sql.DB
	Broker *SSEBroker
	Static fs.FS
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{
				"service": "zlftr",
				"status":  "ok",
				"time":    time.Now().UTC().Format(time.RFC3339),
			})
		})
		r.Handle("/events", d.Broker)
		r.Get("/posts", listPostsHandler(d.DB))
		r.Post("/posts", createPostHandler(d.DB, d.Broker))
		r.Get("/accounts", listAccountsHandler(d.DB))
		r.Post("/jobs/{id}/retry", retryJobHandler(d.DB, d.Broker))
	})

	if d.Static != nil {
		fileServer := http.FileServer(http.FS(d.Static))
		r.Get("/*", func(w http.ResponseWriter, req *http.Request) {
			path := strings.TrimPrefix(req.URL.Path, "/")
			if path == "" {
				path = "index.html"
			}
			if _, err := fs.Stat(d.Static, path); err != nil {
				req.URL.Path = "/"
			}
			fileServer.ServeHTTP(w, req)
		})
	}

	return r
}

func listPostsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT id, title, caption, scheduled_at, status, created_at
			FROM posts ORDER BY scheduled_at DESC LIMIT 50
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, caption, scheduledAt, status, createdAt string
			if err := rows.Scan(&id, &title, &caption, &scheduledAt, &status, &createdAt); err == nil {
				items = append(items, map[string]any{
					"id":           id,
					"title":        title,
					"caption":      caption,
					"scheduled_at": scheduledAt,
					"status":       status,
					"created_at":   createdAt,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"posts": items})
	}
}

func createPostHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Title       string `json:"title"`
			Caption     string `json:"caption"`
			Hashtags    string `json:"hashtags"`
			ScheduledAt string `json:"scheduled_at"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
			return
		}
		if body.Title == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title wajib diisi"})
			return
		}

		assetID := uuid.NewString()
		postID := uuid.NewString()
		sched := body.ScheduledAt
		if sched == "" {
			sched = time.Now().UTC().Format(time.RFC3339)
		}

		_, _ = db.ExecContext(r.Context(),
			`INSERT INTO media_assets (id, original_filename, status) VALUES (?, ?, 'uploaded')`,
			assetID, "pending-upload.mp4",
		)
		_, err := db.ExecContext(r.Context(),
			`INSERT INTO posts (id, media_asset_id, title, caption, hashtags, scheduled_at, status) VALUES (?, ?, ?, ?, ?, ?, 'scheduled')`,
			postID, assetID, body.Title, body.Caption, body.Hashtags, sched,
		)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		broker.Publish(Event{Type: "post.created", Payload: map[string]string{"id": postID, "title": body.Title}})
		writeJSON(w, http.StatusCreated, map[string]string{"id": postID, "status": "scheduled"})
	}
}

func listAccountsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(), `
			SELECT id, platform, display_name, status, COALESCE(token_expires_at, '')
			FROM accounts ORDER BY platform ASC
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		accounts := make([]map[string]any, 0)
		for rows.Next() {
			var id, platform, name, status, expires string
			if err := rows.Scan(&id, &platform, &name, &status, &expires); err == nil {
				accounts = append(accounts, map[string]any{
					"id":               id,
					"platform":         platform,
					"display_name":     name,
					"status":           status,
					"token_expires_at": expires,
				})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts})
	}
}

func retryJobHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		_, err := db.ExecContext(r.Context(), `
			UPDATE publish_jobs
			SET status = 'pending', next_run_at = CURRENT_TIMESTAMP, last_error = NULL, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		broker.Publish(Event{Type: "job.retried", Payload: map[string]string{"id": id}})
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "pending"})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
