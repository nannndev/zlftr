package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/mcpserver"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/notify"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/platform/instagram"
	"github.com/username/zlftr/internal/platform/tiktok"
	"github.com/username/zlftr/internal/platform/youtube"
	"github.com/username/zlftr/internal/storage"
	"github.com/username/zlftr/internal/worker"
	"github.com/username/zlftr/web"
)

func main() {
	cfg := config.Load()

	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		// stdout milik protokol MCP; log bawaan sudah ke stderr.
		if err := mcpserver.New(cfg.BaseURL, cfg.APIToken).Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			log.Fatalf("mcp: %v", err)
		}
		return
	}

	if err := cfg.ValidateAuth(); err != nil {
		log.Fatal(err)
	}
	if !cfg.AuthEnabled() {
		log.Print("ZLFTR_PASSWORD belum diisi: zlftr hanya bisa dibuka dari komputer ini")
	}

	if err := os.MkdirAll(cfg.TmpDir, 0o755); err != nil {
		log.Fatalf("gagal membuat folder tmp: %v", err)
	}

	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal membuka SQLite: %v", err)
	}
	defer store.Close()

	cipher, err := crypto.NewCipher(cfg.MasterKey)
	if err != nil {
		log.Printf("peringatan ZLFTR_MASTER_KEY belum valid (%v) — menggunakan dev cipher sementara", err)
		cipher = crypto.NewDevCipher()
	}

	broker := api.NewSSEBroker()
	ffmpeg := media.NewProcessor()
	r2 := storage.NewR2Client(cfg)
	notifier := notify.NewNotifier(cfg)
	providers := platform.NewRegistry(
		instagram.New(cfg),
		tiktok.New(cfg),
		youtube.New(cfg),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sched := worker.NewScheduler(cfg, store, ffmpeg, r2, cipher, broker, providers, notifier)
	go sched.Start(ctx)

	router := api.NewRouter(api.Deps{
		Config:        cfg,
		DB:            store,
		Broker:        broker,
		Cipher:        cipher,
		Providers:     providers,
		R2:            r2,
		FFmpeg:        ffmpeg,
		OnMediaUpload: sched.TriggerTranscode,
		Static:        web.DistFS(),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("zlftr (Zen Lifter) aktif di http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("menerima sinyal berhenti, menutup zlftr dengan aman...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
