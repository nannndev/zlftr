package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/media"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/platform/instagram"
	"github.com/username/zlftr/internal/platform/tiktok"
	"github.com/username/zlftr/internal/platform/youtube"
	"github.com/username/zlftr/internal/storage"
)

func setupTestServer(t *testing.T) (*httptest.Server, *crypto.Cipher, string) {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		Port:        "8080",
		BaseURL:     "http://localhost:8080",
		DBPath:      filepath.Join(tmp, "test.db"),
		TmpDir:      filepath.Join(tmp, "tmp"),
		MaxUploadMB: 50,
	}
	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		t.Fatalf("buka sqlite test: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cipher := crypto.NewDevCipher()
	encToken, _ := cipher.Encrypt("dummy-token")
	_, err = store.Exec(`
		INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status)
		VALUES ('acc-yt-1', 'youtube', 'UC123', 'My Channel', ?, 'active')
	`, encToken)
	if err != nil {
		t.Fatalf("seed account: %v", err)
	}

	router := api.NewRouter(api.Deps{
		Config:    cfg,
		DB:        store,
		Broker:    api.NewSSEBroker(),
		Cipher:    cipher,
		Providers: platform.NewRegistry(instagram.New(cfg), tiktok.New(cfg), youtube.New(cfg)),
		R2:        storage.NewR2Client(cfg),
		FFmpeg:    media.NewProcessor(),
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, cipher, "acc-yt-1"
}

func TestMediaUploadAndPostLifecycle(t *testing.T) {
	srv, _, accID := setupTestServer(t)

	// 1. Health check
	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health check gagal: %v", err)
	}
	_ = resp.Body.Close()

	// 2. Upload media
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("video", "demo.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("fake-mp4-bytes"))
	_ = mw.Close()

	upResp, err := http.Post(srv.URL+"/api/media/upload", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatalf("upload gagal: %v", err)
	}
	defer upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("status upload = %d, harap 201", upResp.StatusCode)
	}
	var mediaOut struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&mediaOut)
	if mediaOut.ID == "" || mediaOut.Status != "uploaded" {
		t.Fatalf("response upload tidak sesuai: %+v", mediaOut)
	}

	// 3. Create post with fan-out target
	postPayload, _ := json.Marshal(map[string]any{
		"media_asset_id": mediaOut.ID,
		"title":          "Test Short",
		"caption":        "Halo dunia",
		"hashtags":       "#shorts",
		"targets": []map[string]any{
			{"account_id": accID, "options": map[string]any{"privacy_status": "private"}},
		},
	})
	postResp, err := http.Post(srv.URL+"/api/posts", "application/json", bytes.NewReader(postPayload))
	if err != nil {
		t.Fatalf("create post gagal: %v", err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusCreated {
		t.Fatalf("status create post = %d, harap 201", postResp.StatusCode)
	}
	var postOut struct {
		ID     string   `json:"id"`
		JobIDs []string `json:"job_ids"`
	}
	_ = json.NewDecoder(postResp.Body).Decode(&postOut)
	if postOut.ID == "" || len(postOut.JobIDs) != 1 {
		t.Fatalf("response create post tidak sesuai: %+v", postOut)
	}

	// 4. List posts & verify nested job
	listResp, err := http.Get(srv.URL + "/api/posts")
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var listOut struct {
		Posts []struct {
			ID   string `json:"id"`
			Jobs []struct {
				ID       string `json:"id"`
				Platform string `json:"platform"`
			} `json:"jobs"`
		} `json:"posts"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listOut)
	if len(listOut.Posts) != 1 || len(listOut.Posts[0].Jobs) != 1 {
		t.Fatalf("list posts tidak sesuai: %+v", listOut)
	}

	// 5. Retry job & read logs
	retryResp, err := http.Post(srv.URL+"/api/jobs/"+postOut.JobIDs[0]+"/retry", "application/json", nil)
	if err != nil || retryResp.StatusCode != http.StatusOK {
		t.Fatalf("retry job gagal: %v", err)
	}
	_ = retryResp.Body.Close()

	logsResp, err := http.Get(srv.URL + "/api/jobs/" + postOut.JobIDs[0] + "/logs")
	if err != nil || logsResp.StatusCode != http.StatusOK {
		t.Fatalf("fetch job logs gagal: %v", err)
	}
	defer logsResp.Body.Close()
	var logsOut struct {
		Logs []map[string]any `json:"logs"`
	}
	_ = json.NewDecoder(logsResp.Body).Decode(&logsOut)
	if len(logsOut.Logs) == 0 {
		t.Fatalf("seharusnya ada minimal 1 log retry")
	}
}

type stubMetricsProvider struct {
	name    string
	metrics platform.VideoMetrics
}

func (s *stubMetricsProvider) Name() string       { return s.name }
func (s *stubMetricsProvider) IsConfigured() bool { return true }
func (s *stubMetricsProvider) AuthURL(string) (string, error) {
	return "https://example.com", nil
}
func (s *stubMetricsProvider) ExchangeCode(context.Context, string) (platform.TokenBundle, error) {
	return platform.TokenBundle{}, nil
}
func (s *stubMetricsProvider) RefreshToken(context.Context, string, string) (platform.TokenBundle, error) {
	return platform.TokenBundle{}, nil
}
func (s *stubMetricsProvider) StartPublish(context.Context, platform.PublishRequest) (platform.PublishResult, error) {
	return platform.PublishResult{}, nil
}
func (s *stubMetricsProvider) PollStatus(context.Context, platform.PublishRequest, string) (platform.PublishResult, error) {
	return platform.PublishResult{}, nil
}
func (s *stubMetricsProvider) FetchVideoMetrics(context.Context, string, string) (platform.VideoMetrics, error) {
	return s.metrics, nil
}

func setupFullTestEnv(t *testing.T) (*httptest.Server, *sql.DB, *int) {
	t.Helper()
	tmp := t.TempDir()
	cfg := config.Config{
		Port:        "8080",
		BaseURL:     "http://localhost:8080",
		DBPath:      filepath.Join(tmp, "full.db"),
		TmpDir:      filepath.Join(tmp, "tmp"),
		MaxUploadMB: 50,
	}
	store, err := db.OpenSQLite(cfg.DBPath)
	if err != nil {
		t.Fatalf("buka sqlite test: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	cipher := crypto.NewDevCipher()
	encTok, _ := cipher.Encrypt("tok-test")
	_, _ = store.Exec(`
		INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc, status)
		VALUES
			('acc-yt', 'youtube', 'UC1', 'YT Channel', ?, 'active'),
			('acc-ig', 'instagram', 'IG1', '@iguser', ?, 'active')
	`, encTok, encTok)

	uploadTriggerCount := 0
	providers := platform.NewRegistry(
		&stubMetricsProvider{name: "youtube", metrics: platform.VideoMetrics{Views: 2000, Likes: 150, Comments: 20, Shares: 10, Saves: 20}},
		&stubMetricsProvider{name: "instagram", metrics: platform.VideoMetrics{Views: 500, Likes: 40, Comments: 5, Shares: 5, Saves: 0}},
		tiktok.New(cfg),
	)

	router := api.NewRouter(api.Deps{
		Config:    cfg,
		DB:        store,
		Broker:    api.NewSSEBroker(),
		Cipher:    cipher,
		Providers: providers,
		R2:        storage.NewR2Client(cfg),
		FFmpeg:    media.NewProcessor(),
		OnMediaUpload: func() {
			uploadTriggerCount++
		},
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv, store, &uploadTriggerCount
}

func TestMediaManagementAndPostEditDeploy(t *testing.T) {
	srv, store, triggerCount := setupFullTestEnv(t)

	// Upload a media asset
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("video", "launch_clip.mp4")
	_, _ = fw.Write([]byte("video-bytes"))
	_ = mw.Close()

	upResp, err := http.Post(srv.URL+"/api/media/upload", mw.FormDataContentType(), &body)
	if err != nil || upResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload gagal: %v", err)
	}
	var upOut struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&upOut)
	_ = upResp.Body.Close()

	// Mark media as failed and test retranscode
	_, _ = store.Exec(`UPDATE media_assets SET status = 'failed', error_message = 'ffmpeg crash' WHERE id = ?`, upOut.ID)
	reResp, err := http.Post(srv.URL+"/api/media/"+upOut.ID+"/retranscode", "application/json", nil)
	if err != nil || reResp.StatusCode != http.StatusOK {
		t.Fatalf("retranscode gagal: err=%v status=%d", err, reResp.StatusCode)
	}
	_ = reResp.Body.Close()
	if *triggerCount < 2 {
		t.Fatalf("expected OnMediaUpload called at least twice, got %d", *triggerCount)
	}

	// Mark ready and list with filter
	_, _ = store.Exec(`UPDATE media_assets SET status = 'ready' WHERE id = ?`, upOut.ID)
	listResp, err := http.Get(srv.URL + "/api/media?status=ready&q=launch")
	if err != nil || listResp.StatusCode != http.StatusOK {
		t.Fatalf("list media gagal: %v", err)
	}
	var listOut struct {
		Media []struct {
			ID               string `json:"id"`
			OriginalFilename string `json:"original_filename"`
			Status           string `json:"status"`
			PostCount        int64  `json:"post_count"`
		} `json:"media"`
	}
	_ = json.NewDecoder(listResp.Body).Decode(&listOut)
	_ = listResp.Body.Close()
	if len(listOut.Media) != 1 || listOut.Media[0].ID != upOut.ID {
		t.Fatalf("list media tidak sesuai: %+v", listOut)
	}

	// Create a post referencing this media
	postPayload, _ := json.Marshal(map[string]any{
		"media_asset_id": upOut.ID,
		"title":          "Old Title",
		"caption":        "Old Caption",
		"hashtags":       "#old",
		"scheduled_at":   "2027-01-10T10:00:00Z",
		"targets":        []map[string]any{{"account_id": "acc-yt"}},
	})
	pResp, err := http.Post(srv.URL+"/api/posts", "application/json", bytes.NewReader(postPayload))
	if err != nil || pResp.StatusCode != http.StatusCreated {
		t.Fatalf("create post gagal: %v", err)
	}
	var pOut struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(pResp.Body).Decode(&pOut)
	_ = pResp.Body.Close()

	// PATCH /api/posts/{id}
	patchBody, _ := json.Marshal(map[string]any{
		"title":        "New Title",
		"caption":      "Updated Caption",
		"hashtags":     "#new #viral",
		"scheduled_at": "2027-02-01T12:00:00Z",
	})
	patchReq, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/posts/"+pOut.ID, bytes.NewReader(patchBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil || patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch post gagal: %v", err)
	}
	_ = patchResp.Body.Close()

	var updatedTitle, updatedNextRun string
	_ = store.QueryRow(`SELECT title FROM posts WHERE id = ?`, pOut.ID).Scan(&updatedTitle)
	_ = store.QueryRow(`SELECT next_run_at FROM publish_jobs WHERE post_id = ?`, pOut.ID).Scan(&updatedNextRun)
	if updatedTitle != "New Title" || (updatedNextRun != "2027-02-01 12:00:00" && updatedNextRun != "2027-02-01T12:00:00Z") {
		t.Fatalf("patch post tidak memperbarui DB: title=%q next_run=%q", updatedTitle, updatedNextRun)
	}

	// POST /api/posts/{id}/deploy with an additional target account
	deployBody, _ := json.Marshal(map[string]any{
		"targets": []map[string]any{{"account_id": "acc-ig", "options": map[string]any{"share_to_feed": true}}},
	})
	deployResp, err := http.Post(srv.URL+"/api/posts/"+pOut.ID+"/deploy", "application/json", bytes.NewReader(deployBody))
	if err != nil || deployResp.StatusCode != http.StatusOK {
		t.Fatalf("deploy post gagal: %v", err)
	}
	var deployOut struct {
		Deployed    bool     `json:"deployed"`
		AddedJobIDs []string `json:"added_job_ids"`
	}
	_ = json.NewDecoder(deployResp.Body).Decode(&deployOut)
	_ = deployResp.Body.Close()
	if !deployOut.Deployed || len(deployOut.AddedJobIDs) != 1 {
		t.Fatalf("deploy response tidak sesuai: %+v", deployOut)
	}

	// DELETE /api/media/{id} without force -> 409 Conflict
	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/media/"+upOut.ID, nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil || delResp.StatusCode != http.StatusConflict {
		t.Fatalf("delete media tanpa force seharusnya 409, dapat %d", delResp.StatusCode)
	}
	_ = delResp.Body.Close()

	// Get raw path before force delete
	var rawPath string
	_ = store.QueryRow(`SELECT COALESCE(local_raw_path, '') FROM media_assets WHERE id = ?`, upOut.ID).Scan(&rawPath)

	// DELETE /api/media/{id}?force=true -> 200 OK & file removed
	forceDelReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/media/"+upOut.ID+"?force=true", nil)
	forceDelResp, err := http.DefaultClient.Do(forceDelReq)
	if err != nil || forceDelResp.StatusCode != http.StatusOK {
		t.Fatalf("delete media force gagal: %v status=%d", err, forceDelResp.StatusCode)
	}
	_ = forceDelResp.Body.Close()
	if rawPath != "" {
		if _, err := os.Stat(rawPath); !os.IsNotExist(err) {
			t.Fatalf("file lokal %s seharusnya sudah terhapus", rawPath)
		}
	}
}

func TestAnalyticsSyncAndOverview(t *testing.T) {
	srv, store, _ := setupFullTestEnv(t)

	// Seed media, post, and 2 published jobs + 1 failed job
	_, _ = store.Exec(`
		INSERT INTO media_assets (id, original_filename, status) VALUES ('m-an', 'clip.mp4', 'ready')
	`)
	_, _ = store.Exec(`
		INSERT INTO posts (id, media_asset_id, title, scheduled_at, status)
		VALUES ('p-an', 'm-an', 'Viral Short', CURRENT_TIMESTAMP, 'published')
	`)
	_, _ = store.Exec(`
		INSERT INTO publish_jobs (id, post_id, account_id, platform, status, next_run_at, platform_post_id, platform_permalink)
		VALUES
			('j-yt', 'p-an', 'acc-yt', 'youtube', 'published', CURRENT_TIMESTAMP, 'yt_vid_1', 'https://youtube.com/shorts/yt_vid_1'),
			('j-ig', 'p-an', 'acc-ig', 'instagram', 'published', CURRENT_TIMESTAMP, 'ig_vid_1', 'https://instagram.com/reel/ig_vid_1')
	`)

	// Trigger POST /api/analytics/sync
	syncResp, err := http.Post(srv.URL+"/api/analytics/sync", "application/json", nil)
	if err != nil || syncResp.StatusCode != http.StatusOK {
		t.Fatalf("analytics sync gagal: %v", err)
	}
	var syncOut struct {
		Synced int `json:"synced"`
		Errors int `json:"errors"`
	}
	_ = json.NewDecoder(syncResp.Body).Decode(&syncOut)
	_ = syncResp.Body.Close()
	if syncOut.Synced != 2 || syncOut.Errors != 0 {
		t.Fatalf("sync output tidak sesuai: %+v", syncOut)
	}

	// Query GET /api/analytics/overview?platform=all&days=7
	ovResp, err := http.Get(srv.URL + "/api/analytics/overview?platform=all&days=7")
	if err != nil || ovResp.StatusCode != http.StatusOK {
		t.Fatalf("analytics overview gagal: %v", err)
	}
	var ovOut struct {
		Platform string `json:"platform"`
		Days     int    `json:"days"`
		Summary  struct {
			TotalViews    int64   `json:"total_views"`
			TotalLikes    int64   `json:"total_likes"`
			PublishedJobs int64   `json:"published_jobs"`
			SuccessRate   float64 `json:"success_rate"`
		} `json:"summary"`
		ByPlatform []struct {
			Platform string `json:"platform"`
			Views    int64  `json:"views"`
		} `json:"by_platform"`
		Daily []struct {
			Date  string `json:"date"`
			Views int64  `json:"views"`
		} `json:"daily"`
		TopVideos []struct {
			JobID    string `json:"job_id"`
			Platform string `json:"platform"`
			Views    int64  `json:"views"`
		} `json:"top_videos"`
	}
	_ = json.NewDecoder(ovResp.Body).Decode(&ovOut)
	_ = ovResp.Body.Close()

	if ovOut.Platform != "all" || ovOut.Days != 7 {
		t.Fatalf("overview meta tidak sesuai: platform=%q days=%d", ovOut.Platform, ovOut.Days)
	}
	if ovOut.Summary.TotalViews != 2500 || ovOut.Summary.TotalLikes != 190 || ovOut.Summary.PublishedJobs != 2 || ovOut.Summary.SuccessRate != 100 {
		t.Fatalf("summary tidak sesuai: %+v", ovOut.Summary)
	}
	if len(ovOut.ByPlatform) != 3 {
		t.Fatalf("by_platform seharusnya 3 platform, dapat %d", len(ovOut.ByPlatform))
	}
	if len(ovOut.Daily) != 7 {
		t.Fatalf("daily seharusnya 7 hari, dapat %d", len(ovOut.Daily))
	}
	if len(ovOut.TopVideos) != 2 || ovOut.TopVideos[0].JobID != "j-yt" || ovOut.TopVideos[0].Views != 2000 {
		t.Fatalf("top_videos tidak sesuai: %+v", ovOut.TopVideos)
	}
}
