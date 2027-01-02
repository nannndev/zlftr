package worker

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/notify"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/storage"
)

type mockProvider struct {
	name       string
	pollCalls  int
	startCalls int
	pollErr    error
	refreshErr error
	refreshes  int
}

func (m *mockProvider) Name() string       { return m.name }
func (m *mockProvider) IsConfigured() bool { return true }
func (m *mockProvider) AuthURL(string) (string, error) {
	return "https://example.com/auth", nil
}
func (m *mockProvider) ExchangeCode(context.Context, string, string) ([]platform.TokenBundle, error) {
	return nil, nil
}
func (m *mockProvider) RefreshToken(context.Context, string, string) (platform.TokenBundle, error) {
	m.refreshes++
	return platform.TokenBundle{AccessToken: "baru", ExpiresAt: time.Now().Add(time.Hour)}, m.refreshErr
}
func (m *mockProvider) StartPublish(context.Context, platform.PublishRequest) (platform.PublishResult, error) {
	m.startCalls++
	return platform.PublishResult{
		ContainerID:   "cont_123",
		PendingPoll:   true,
		StatusMessage: "processing container",
	}, nil
}
func (m *mockProvider) PollStatus(context.Context, platform.PublishRequest, string) (platform.PublishResult, error) {
	m.pollCalls++
	if m.pollErr != nil {
		return platform.PublishResult{}, m.pollErr
	}
	return platform.PublishResult{
		ContainerID:   "cont_123",
		PostID:        "post_999",
		Permalink:     "https://instagram.com/reel/abc",
		PendingPoll:   false,
		StatusMessage: "published",
	}, nil
}

func (m *mockProvider) FetchVideoMetrics(context.Context, string, string) (platform.VideoMetrics, error) {
	return platform.VideoMetrics{
		Views:    1000,
		Likes:    80,
		Comments: 10,
		Shares:   5,
		Saves:    5,
	}, nil
}

func TestPublisherTwoStepAndAutoCleanup(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Config{
		DBPath: filepath.Join(tmp, "worker.db"),
		TmpDir: tmp,
	}
	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cipher := crypto.NewDevCipher()
	encTok, _ := cipher.Encrypt("tok-secret")

	localFile := filepath.Join(tmp, "video_ready.mp4")
	if err := os.WriteFile(localFile, []byte("video-data"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _ = store.Exec(`
		INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status)
		VALUES ('acc1', 'instagram', 'ig_1', '@demo', ?, 'active')
	`, encTok)
	_, _ = store.Exec(`
		INSERT INTO media_assets (id, original_filename, local_raw_path, local_ready_path, r2_public_url, status)
		VALUES ('m1', 'demo.mp4', ?, ?, 'https://pub.r2.dev/staging/m1.mp4', 'ready')
	`, localFile, localFile)
	_, _ = store.Exec(`
		INSERT INTO posts (id, media_asset_id, title, caption, hashtags, scheduled_at, status)
		VALUES ('p1', 'm1', 'Demo Reel', 'Caption', '#reels', datetime('now', '-1 minute'), 'scheduled')
	`)
	_, _ = store.Exec(`
		INSERT INTO publish_jobs (id, post_id, account_id, platform, status, next_run_at)
		VALUES ('j1', 'p1', 'acc1', 'instagram', 'pending', datetime('now', '-1 minute'))
	`)

	mockIG := &mockProvider{name: "instagram"}
	sched := NewScheduler(
		cfg,
		store,
		media.NewProcessor(),
		storage.NewR2Client(cfg),
		cipher,
		api.NewSSEBroker(),
		platform.NewRegistry(mockIG),
		notify.NewNotifier(cfg),
	)

	ctx := context.Background()

	// Step 1: StartPublish -> polling
	sched.tickJobs(ctx)
	var status, containerID string
	_ = store.QueryRow(`SELECT status, COALESCE(platform_container_id, '') FROM publish_jobs WHERE id = 'j1'`).Scan(&status, &containerID)
	if status != "polling" || containerID != "cont_123" {
		t.Fatalf("step 1 gagal: status=%q container=%q", status, containerID)
	}

	// Paksa next_run_at agar siap di-poll segera
	_, _ = store.Exec(`UPDATE publish_jobs SET next_run_at = datetime('now', '-1 second') WHERE id = 'j1'`)

	// Step 2: PollStatus -> published
	sched.tickJobs(ctx)
	var permalink, postStatus string
	_ = store.QueryRow(`SELECT status, COALESCE(platform_permalink, '') FROM publish_jobs WHERE id = 'j1'`).Scan(&status, &permalink)
	_ = store.QueryRow(`SELECT status FROM posts WHERE id = 'p1'`).Scan(&postStatus)
	if status != "published" || permalink == "" || postStatus != "published" {
		t.Fatalf("step 2 gagal: job=%q post=%q permalink=%q", status, postStatus, permalink)
	}

	// Step 3: Auto-cleanup menghapus file lokal & menandai media cleaned
	sched.tickCleanup(ctx)
	var mediaStatus string
	_ = store.QueryRow(`SELECT status FROM media_assets WHERE id = 'm1'`).Scan(&mediaStatus)
	if mediaStatus != "cleaned" {
		t.Fatalf("cleaner gagal: media status=%q, harap cleaned", mediaStatus)
	}
	if _, err := os.Stat(localFile); !os.IsNotExist(err) {
		t.Fatalf("file lokal seharusnya sudah terhapus oleh cleaner")
	}

	// Step 4: Analytics sync mengambil metrik dari mockProvider & mengisi post_metrics + analytics_snapshots
	synced, errs := sched.SyncAnalytics(ctx)
	if synced != 1 || errs != 0 {
		t.Fatalf("SyncAnalytics gagal: synced=%d errs=%d", synced, errs)
	}
	var views int64
	var engRate float64
	if err := store.QueryRow(`SELECT views, engagement_rate FROM post_metrics WHERE publish_job_id = 'j1'`).Scan(&views, &engRate); err != nil {
		t.Fatalf("post_metrics tidak ditemukan: %v", err)
	}
	if views != 1000 || engRate != 10.0 {
		t.Fatalf("post_metrics tidak sesuai: views=%d engRate=%v", views, engRate)
	}
	var snapViews int64
	if err := store.QueryRow(`SELECT views FROM analytics_snapshots WHERE platform = 'instagram'`).Scan(&snapViews); err != nil {
		t.Fatalf("analytics_snapshots tidak ditemukan: %v", err)
	}
	if snapViews != 1000 {
		t.Fatalf("analytics_snapshots views=%d, harap 1000", snapViews)
	}
}

func TestRejectedJobRestartsAndKeepsFileSevenDays(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Config{DBPath: filepath.Join(tmp, "worker.db"), TmpDir: tmp}
	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cipher := crypto.NewDevCipher()
	encTok, _ := cipher.Encrypt("tok")
	file := filepath.Join(tmp, "v.mp4")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := store.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status)
		VALUES ('a1', 'instagram', 'ig', '@demo', ?, 'active')`, encTok)
	exec(`INSERT INTO media_assets (id, original_filename, local_raw_path, local_ready_path, r2_public_url, status)
		VALUES ('m1', 'v.mp4', ?, ?, 'https://r2.example/v.mp4', 'ready')`, file, file)
	exec(`INSERT INTO posts (id, media_asset_id, title, caption, hashtags, scheduled_at, status)
		VALUES ('p1', 'm1', 'T', '', '', datetime('now', '-1 minute'), 'scheduled')`)
	exec(`INSERT INTO publish_jobs (id, post_id, account_id, platform, status, attempt_count, platform_container_id, next_run_at)
		VALUES ('j1', 'p1', 'a1', 'instagram', 'polling', 3, 'cont_lama', datetime('now', '-1 minute'))`)

	mock := &mockProvider{name: "instagram", pollErr: fmt.Errorf("%w: rasio salah", platform.ErrRejected)}
	sched := NewScheduler(cfg, store, media.NewProcessor(), storage.NewR2Client(cfg), cipher,
		api.NewSSEBroker(), platform.NewRegistry(mock), notify.NewNotifier(cfg))
	ctx := context.Background()

	sched.tickJobs(ctx)
	var status, container, mediaStatus string
	if err := store.QueryRow(`SELECT status, COALESCE(platform_container_id, '') FROM publish_jobs WHERE id = 'j1'`).Scan(&status, &container); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || container != "" {
		t.Fatalf("status=%q container=%q, harap failed tanpa container", status, container)
	}

	for _, tc := range []struct{ age, want string }{{"-6 days", "ready"}, {"-8 days", "cleaned"}} {
		exec(`UPDATE publish_jobs SET updated_at = datetime('now', ?) WHERE id = 'j1'`, tc.age)
		sched.tickCleanup(ctx)
		if err := store.QueryRow(`SELECT status FROM media_assets WHERE id = 'm1'`).Scan(&mediaStatus); err != nil {
			t.Fatal(err)
		}
		_, statErr := os.Stat(file)
		if mediaStatus != tc.want || os.IsNotExist(statErr) != (tc.want == "cleaned") {
			t.Fatalf("gagal %s: media=%q stat=%v, harap %s", tc.age, mediaStatus, statErr, tc.want)
		}
	}
}

func TestRefreshKeepsAccountWhenNetworkIsDown(t *testing.T) {
	store, err := db.OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cipher := crypto.NewDevCipher()
	tok, _ := cipher.Encrypt("lama")
	if _, err := store.Exec(`INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status, token_expires_at)
		VALUES ('a', 'youtube', 'UC', 'Kanal', ?, 'active', datetime('now', '+50 minutes'))`, tok); err != nil {
		t.Fatal(err)
	}
	mock := &mockProvider{name: "youtube"}
	sched := NewScheduler(config.Config{}, store, media.NewProcessor(), storage.NewR2Client(config.Config{}), cipher,
		api.NewSSEBroker(), platform.NewRegistry(mock), notify.NewNotifier(config.Config{}))

	for _, tc := range []struct {
		name, expires string
		err           error
		refreshes     int
		status        string
	}{
		{"masih lama", "+50 minutes", nil, 0, "active"},
		{"internet putus", "-1 hour", fmt.Errorf("refresh: %w", &url.Error{Op: "Post", URL: "x", Err: errors.New("no route")}), 1, "active"},
		{"server platform rusak", "-1 hour", errors.New("refresh: HTTP 503: x"), 2, "active"},
		{"hampir habis", "+10 minutes", nil, 3, "active"},
		{"izin dicabut", "+10 minutes", errors.New("HTTP 400: invalid_grant"), 4, "expired"},
	} {
		mock.refreshErr = tc.err
		if _, err := store.Exec(`UPDATE accounts SET token_expires_at = datetime('now', ?)`, tc.expires); err != nil {
			t.Fatal(err)
		}
		sched.refreshExpiringTokens(context.Background())
		var status string
		if err := store.QueryRow(`SELECT status FROM accounts`).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if mock.refreshes != tc.refreshes || status != tc.status {
			t.Fatalf("%s: refresh = %d, status = %s", tc.name, mock.refreshes, status)
		}
	}
}

func TestDraftPostsAreNotPublishedUntilScheduledAndCoverCleaned(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Config{DBPath: filepath.Join(tmp, "draft.db"), TmpDir: tmp}
	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cipher := crypto.NewDevCipher()
	encTok, _ := cipher.Encrypt("tok")
	videoFile := filepath.Join(tmp, "v_draft.mp4")
	coverFile := filepath.Join(tmp, "v_draft_cover.jpg")
	_ = os.WriteFile(videoFile, []byte("vid"), 0o644)
	_ = os.WriteFile(coverFile, []byte("jpg"), 0o644)

	_, _ = store.Exec(`INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status) VALUES ('a1', 'instagram', 'ig1', '@demo', ?, 'active')`, encTok)
	_, _ = store.Exec(`INSERT INTO media_assets (id, original_filename, local_raw_path, local_ready_path, r2_public_url, status) VALUES ('m1', 'v.mp4', ?, ?, 'https://r2.example/v.mp4', 'ready')`, videoFile, videoFile)
	_, _ = store.Exec(`INSERT INTO media_covers (media_asset_id, local_cover_path) VALUES ('m1', ?)`, coverFile)
	_, _ = store.Exec(`INSERT INTO posts (id, media_asset_id, title, scheduled_at, status) VALUES ('p-draft', 'm1', 'Draft', datetime('now', '-5 minutes'), 'draft')`)
	_, _ = store.Exec(`INSERT INTO publish_jobs (id, post_id, account_id, platform, status, next_run_at) VALUES ('j-draft', 'p-draft', 'a1', 'instagram', 'pending', datetime('now', '-5 minutes'))`)

	mock := &mockProvider{name: "instagram"}
	sched := NewScheduler(cfg, store, media.NewProcessor(), storage.NewR2Client(cfg), cipher,
		api.NewSSEBroker(), platform.NewRegistry(mock), notify.NewNotifier(cfg))
	ctx := context.Background()

	// While post is draft, tickJobs must NOT publish it
	sched.tickJobs(ctx)
	if mock.startCalls != 0 {
		t.Fatalf("draft post seharusnya tidak dipublikasikan, startCalls=%d", mock.startCalls)
	}

	// Flip to scheduled -> tickJobs picks it up and publishes
	_, _ = store.Exec(`UPDATE posts SET status = 'scheduled' WHERE id = 'p-draft'`)
	sched.tickJobs(ctx)
	_, _ = store.Exec(`UPDATE publish_jobs SET next_run_at = datetime('now', '-1 second') WHERE id = 'j-draft'`)
	sched.tickJobs(ctx)

	var jobStatus string
	_ = store.QueryRow(`SELECT status FROM publish_jobs WHERE id = 'j-draft'`).Scan(&jobStatus)
	if jobStatus != "published" {
		t.Fatalf("expected published after deploy, got %q", jobStatus)
	}

	// tickCleanup removes both video file and cover file
	sched.tickCleanup(ctx)
	if _, err := os.Stat(coverFile); !os.IsNotExist(err) {
		t.Fatalf("file cover seharusnya ikut dibersihkan oleh cleaner")
	}
}
