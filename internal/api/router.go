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
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/storage"
)

type Deps struct {
	Config        config.Config
	DB            *sql.DB
	Broker        *SSEBroker
	Cipher        *crypto.Cipher
	Providers     *platform.Registry
	R2            *storage.R2Client
	FFmpeg        *media.Processor
	OnMediaUpload func()
	Static        fs.FS
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	oauthStates := newOAuthStateStore()
	a := &auth{cfg: d.Config}
	agents := newAgentTracker(d.Broker)

	r.Route("/api", func(r chi.Router) {
		r.Use(http.NewCrossOriginProtection().Handler)

		r.Get("/session", a.session)
		r.Post("/login", a.login)
		r.Post("/logout", a.logout)
		// Tanpa login: tautan dari connect_account bisa dibuka di browser mana pun, state sekali pakai yang menjaganya
		r.Get("/oauth/{platform}/callback", oauthCallbackHandler(d, oauthStates))

		r = r.With(a.require, agents.track)
		r.Get("/agents", agents.list)
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			ffmpegOK := d.FFmpeg != nil && d.FFmpeg.IsAvailable()
			r2OK := d.R2 != nil && d.R2.IsConfigured()
			providers := map[string]bool{}
			if d.Providers != nil {
				providers = d.Providers.ConfiguredMap()
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"service":          "zlftr",
				"status":           "ok",
				"time":             time.Now().UTC().Format(time.RFC3339),
				"ffmpeg_available": ffmpegOK,
				"r2_configured":    r2OK,
				"master_key_set":   d.Config.MasterKey != "",
				"providers":        providers,
			})
		})

		r.Handle("/events", d.Broker)

		// Media pipeline
		r.Get("/media", listMediaHandler(d.DB))
		r.Post("/media/upload", uploadMediaHandler(d))
		r.Get("/media/{id}", getMediaHandler(d.DB))
		r.Delete("/media/{id}", deleteMediaHandler(d))
		r.Post("/media/{id}/retranscode", retranscodeMediaHandler(d))
		r.Get("/media/{id}/stream", streamMediaHandler(d.DB))
		r.Post("/media/{id}/cover", setMediaCoverHandler(d))
		r.Get("/media/{id}/cover", getMediaCoverHandler(d.DB))
		r.Delete("/media/{id}/cover", deleteMediaCoverHandler(d))

		// Posts & Publish Jobs
		r.Get("/posts", listPostsHandler(d.DB))
		r.Post("/posts", createPostHandler(d.DB, d.Broker))
		r.Patch("/posts/{id}", updatePostHandler(d.DB, d.Broker))
		r.Post("/posts/{id}/deploy", deployPostHandler(d.DB, d.Broker))
		r.Post("/posts/{id}/duplicate", duplicatePostHandler(d.DB, d.Broker))
		r.Delete("/posts/{id}", deletePostHandler(d.DB, d.Broker))
		r.Post("/jobs/retry-failed", retryAllFailedJobsHandler(d.DB, d.Broker))
		r.Post("/jobs/{id}/retry", retryJobHandler(d.DB, d.Broker))
		r.Get("/jobs/{id}/logs", listJobLogsHandler(d.DB))

		// Caption & Hashtag Presets
		r.Get("/presets", listPresetsHandler(d.DB))
		r.Post("/presets", createPresetHandler(d.DB))
		r.Delete("/presets/{id}", deletePresetHandler(d.DB))

		// Analytics
		r.Get("/analytics/overview", analyticsOverviewHandler(d.DB))
		r.Get("/analytics/export.csv", analyticsExportCSVHandler(d.DB))
		r.Post("/analytics/sync", syncAnalyticsHandler(d))

		// Accounts & OAuth 2.0
		r.Get("/accounts", listAccountsHandler(d))
		r.Delete("/accounts/{id}", deleteAccountHandler(d.DB, d.Broker))
		r.Get("/accounts/{id}/channel", accountChannelHandler(d))
		r.Post("/accounts/{id}/refresh", refreshAccountHandler(d))
		r.Get("/oauth/{platform}/start", oauthStartHandler(d, oauthStates))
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
