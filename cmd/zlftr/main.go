package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/storage"
	"github.com/username/zlftr/internal/worker"
	"github.com/username/zlftr/web"
)

func main() {
	cfg := config.Load()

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
		log.Printf("peringatan ZLFTR_MASTER_KEY belum valid (%v) — mode dev sementara aktif", err)
	}

	broker := api.NewSSEBroker()
	ffmpeg := media.NewProcessor()
	r2 := storage.NewR2Client(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sched := worker.NewScheduler(store, ffmpeg, r2, cipher, broker)
	go sched.Start(ctx)

	router := api.NewRouter(api.Deps{
		Config:  cfg,
		DB:      store,
		Broker:  broker,
		Static:  web.DistFS(),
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
