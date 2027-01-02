package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

	// 5. Job yang masih terjadwal tidak boleh tayang lewat retry
	retryResp, err := http.Post(srv.URL+"/api/jobs/"+postOut.JobIDs[0]+"/retry", "application/json", nil)
	if err != nil || retryResp.StatusCode != http.StatusConflict {
		t.Fatalf("retry job terjadwal harus ditolak: %v %v", retryResp, err)
	}
	_ = retryResp.Body.Close()

	logsResp, err := http.Get(srv.URL + "/api/jobs/" + postOut.JobIDs[0] + "/logs")
	if err != nil || logsResp.StatusCode != http.StatusOK {
		t.Fatalf("fetch job logs gagal: %v", err)
	}
	defer logsResp.Body.Close()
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
func (s *stubMetricsProvider) ExchangeCode(context.Context, string, string) ([]platform.TokenBundle, error) {
	return nil, nil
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

	// Verify GET /api/analytics/export.csv?platform=all&days=7
	csvResp, err := http.Get(srv.URL + "/api/analytics/export.csv?platform=all&days=7")
	if err != nil || csvResp.StatusCode != http.StatusOK {
		t.Fatalf("analytics export csv gagal: %v", err)
	}
	ct := csvResp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Fatalf("expected text/csv content-type, got %q", ct)
	}
	csvBytes, _ := io.ReadAll(csvResp.Body)
	_ = csvResp.Body.Close()
	csvText := string(csvBytes)
	if !strings.Contains(csvText, "date,platform,views,likes,comments,shares,published") ||
		!strings.Contains(csvText, "Viral Short") {
		t.Fatalf("isi CSV tidak lengkap:\n%s", csvText)
	}
}

func TestPresetsCoversDraftsDuplicateAndBulkRetry(t *testing.T) {
	srv, store, _ := setupFullTestEnv(t)

	// 1. Presets CRUD
	presetPayload, _ := json.Marshal(map[string]string{
		"name":     "Gym Hook",
		"caption":  "Angkat berat hari ini",
		"hashtags": "#gym #powerlifting",
	})
	prResp, err := http.Post(srv.URL+"/api/presets", "application/json", bytes.NewReader(presetPayload))
	if err != nil || prResp.StatusCode != http.StatusCreated {
		t.Fatalf("create preset gagal: err=%v status=%d", err, prResp.StatusCode)
	}
	var createdPreset struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	_ = json.NewDecoder(prResp.Body).Decode(&createdPreset)
	_ = prResp.Body.Close()
	if createdPreset.ID == "" || createdPreset.Name != "Gym Hook" {
		t.Fatalf("preset response tidak sesuai: %+v", createdPreset)
	}

	listPrResp, err := http.Get(srv.URL + "/api/presets")
	if err != nil || listPrResp.StatusCode != http.StatusOK {
		t.Fatalf("list presets gagal: %v", err)
	}
	var listPrOut struct {
		Presets []struct {
			ID string `json:"id"`
		} `json:"presets"`
	}
	_ = json.NewDecoder(listPrResp.Body).Decode(&listPrOut)
	_ = listPrResp.Body.Close()
	if len(listPrOut.Presets) != 1 || listPrOut.Presets[0].ID != createdPreset.ID {
		t.Fatalf("list presets tidak sesuai: %+v", listPrOut)
	}

	delPrReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/presets/"+createdPreset.ID, nil)
	delPrResp, err := http.DefaultClient.Do(delPrReq)
	if err != nil || delPrResp.StatusCode != http.StatusOK {
		t.Fatalf("delete preset gagal: %v", err)
	}
	_ = delPrResp.Body.Close()

	// 2. Upload media & attach custom cover (multipart), get cover, check has_cover, delete cover
	var vBody bytes.Buffer
	vmw := multipart.NewWriter(&vBody)
	vfw, _ := vmw.CreateFormFile("video", "deadlift.mp4")
	_, _ = vfw.Write([]byte("fake-mp4-content"))
	_ = vmw.Close()
	vResp, err := http.Post(srv.URL+"/api/media/upload", vmw.FormDataContentType(), &vBody)
	if err != nil || vResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload media gagal: %v", err)
	}
	var vOut struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(vResp.Body).Decode(&vOut)
	_ = vResp.Body.Close()

	var cBody bytes.Buffer
	cmw := multipart.NewWriter(&cBody)
	cfw, _ := cmw.CreateFormFile("cover", "thumb.jpg")
	fakeJPEG := []byte{0xFF, 0xD8, 0xFF, 0xE0, 'J', 'F', 'I', 'F'}
	_, _ = cfw.Write(fakeJPEG)
	_ = cmw.Close()

	cResp, err := http.Post(srv.URL+"/api/media/"+vOut.ID+"/cover", cmw.FormDataContentType(), &cBody)
	if err != nil || cResp.StatusCode != http.StatusOK {
		t.Fatalf("upload cover gagal: err=%v status=%d", err, cResp.StatusCode)
	}
	var cOut struct {
		HasCover bool   `json:"has_cover"`
		CoverURL string `json:"cover_url"`
	}
	_ = json.NewDecoder(cResp.Body).Decode(&cOut)
	_ = cResp.Body.Close()
	if !cOut.HasCover || cOut.CoverURL != "/api/media/"+vOut.ID+"/cover" {
		t.Fatalf("upload cover out tidak sesuai: %+v", cOut)
	}

	// GET /api/media/{id} & GET /api/media/{id}/cover
	mGetResp, err := http.Get(srv.URL + "/api/media/" + vOut.ID)
	if err != nil || mGetResp.StatusCode != http.StatusOK {
		t.Fatalf("get media gagal: %v", err)
	}
	var mGetOut struct {
		HasCover bool `json:"has_cover"`
	}
	_ = json.NewDecoder(mGetResp.Body).Decode(&mGetOut)
	_ = mGetResp.Body.Close()
	if !mGetOut.HasCover {
		t.Fatalf("expected has_cover=true pada GET /api/media/{id}")
	}

	covGetResp, err := http.Get(srv.URL + "/api/media/" + vOut.ID + "/cover")
	if err != nil || covGetResp.StatusCode != http.StatusOK {
		t.Fatalf("get cover gagal: %v status=%d", err, covGetResp.StatusCode)
	}
	covBytes, _ := io.ReadAll(covGetResp.Body)
	_ = covGetResp.Body.Close()
	if !bytes.Equal(covBytes, fakeJPEG) {
		t.Fatalf("bytes cover tidak cocok")
	}

	covDelReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/media/"+vOut.ID+"/cover", nil)
	covDelResp, err := http.DefaultClient.Do(covDelReq)
	if err != nil || covDelResp.StatusCode != http.StatusOK {
		t.Fatalf("delete cover gagal: %v", err)
	}
	_ = covDelResp.Body.Close()

	cov404Resp, _ := http.Get(srv.URL + "/api/media/" + vOut.ID + "/cover")
	if cov404Resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cover setelah dihapus seharusnya 404, dapat %d", cov404Resp.StatusCode)
	}
	_ = cov404Resp.Body.Close()

	// 3. Draft post creation (0 targets allowed), deploy validation, deploy with targets, duplicate
	draftPayload, _ := json.Marshal(map[string]any{
		"media_asset_id": vOut.ID,
		"title":          "PR Squat 200kg",
		"caption":        "Fokus form",
		"hashtags":       "#squat",
		"is_draft":       true,
		"targets":        []any{},
	})
	dResp, err := http.Post(srv.URL+"/api/posts", "application/json", bytes.NewReader(draftPayload))
	if err != nil || dResp.StatusCode != http.StatusCreated {
		t.Fatalf("create draft gagal: err=%v status=%d", err, dResp.StatusCode)
	}
	var draftOut struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(dResp.Body).Decode(&draftOut)
	_ = dResp.Body.Close()
	if draftOut.Status != "draft" {
		t.Fatalf("expected status=draft, got %q", draftOut.Status)
	}

	// Deploying draft with 0 targets -> 400
	badDepResp, err := http.Post(srv.URL+"/api/posts/"+draftOut.ID+"/deploy", "application/json", nil)
	if err != nil || badDepResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("deploy draft tanpa target seharusnya 400, dapat %d", badDepResp.StatusCode)
	}
	_ = badDepResp.Body.Close()

	// Deploy draft with 1 target -> 200 & status flips to scheduled
	goodDepBody, _ := json.Marshal(map[string]any{
		"targets": []map[string]any{{"account_id": "acc-yt"}},
	})
	goodDepResp, err := http.Post(srv.URL+"/api/posts/"+draftOut.ID+"/deploy", "application/json", bytes.NewReader(goodDepBody))
	if err != nil || goodDepResp.StatusCode != http.StatusOK {
		t.Fatalf("deploy draft dengan target gagal: err=%v status=%d", err, goodDepResp.StatusCode)
	}
	_ = goodDepResp.Body.Close()

	var postStatusAfterDeploy string
	_ = store.QueryRow(`SELECT status FROM posts WHERE id = ?`, draftOut.ID).Scan(&postStatusAfterDeploy)
	if postStatusAfterDeploy != "scheduled" {
		t.Fatalf("status post setelah deploy draf = %q, harap scheduled", postStatusAfterDeploy)
	}

	// Duplicate post -> 201 draft with cloned jobs
	dupResp, err := http.Post(srv.URL+"/api/posts/"+draftOut.ID+"/duplicate", "application/json", nil)
	if err != nil || dupResp.StatusCode != http.StatusCreated {
		t.Fatalf("duplicate post gagal: err=%v status=%d", err, dupResp.StatusCode)
	}
	var dupOut struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(dupResp.Body).Decode(&dupOut)
	_ = dupResp.Body.Close()
	if dupOut.ID == "" || dupOut.Status != "draft" {
		t.Fatalf("duplicate response tidak sesuai: %+v", dupOut)
	}
	var dupTitle string
	var dupJobs int
	_ = store.QueryRow(`SELECT title FROM posts WHERE id = ?`, dupOut.ID).Scan(&dupTitle)
	_ = store.QueryRow(`SELECT COUNT(1) FROM publish_jobs WHERE post_id = ? AND status = 'pending'`, dupOut.ID).Scan(&dupJobs)
	if dupTitle != "PR Squat 200kg (Salinan)" || dupJobs != 1 {
		t.Fatalf("duplikat DB tidak sesuai: title=%q jobs=%d", dupTitle, dupJobs)
	}

	// 4. Bulk retry failed jobs (skips cleaned media, retries non-cleaned failed jobs)
	_, _ = store.Exec(`UPDATE media_assets SET status = 'ready' WHERE id = ?`, vOut.ID)
	_, _ = store.Exec(`UPDATE publish_jobs SET status = 'failed', attempt_count = 4, last_error = 'timeout' WHERE post_id = ?`, draftOut.ID)
	_, _ = store.Exec(`UPDATE posts SET status = 'failed' WHERE id = ?`, draftOut.ID)

	// Also seed a cleaned media with a failed job that must NOT be retried
	_, _ = store.Exec(`INSERT INTO media_assets (id, original_filename, status) VALUES ('m-clean', 'old.mp4', 'cleaned')`)
	_, _ = store.Exec(`INSERT INTO posts (id, media_asset_id, title, scheduled_at, status) VALUES ('p-clean', 'm-clean', 'Old', CURRENT_TIMESTAMP, 'failed')`)
	_, _ = store.Exec(`INSERT INTO publish_jobs (id, post_id, account_id, platform, status, next_run_at) VALUES ('j-clean', 'p-clean', 'acc-ig', 'instagram', 'failed', CURRENT_TIMESTAMP)`)

	bulkResp, err := http.Post(srv.URL+"/api/jobs/retry-failed", "application/json", nil)
	if err != nil || bulkResp.StatusCode != http.StatusOK {
		t.Fatalf("bulk retry gagal: err=%v status=%d", err, bulkResp.StatusCode)
	}
	var bulkOut struct {
		Retried int `json:"retried"`
	}
	_ = json.NewDecoder(bulkResp.Body).Decode(&bulkOut)
	_ = bulkResp.Body.Close()
	if bulkOut.Retried != 1 {
		t.Fatalf("expected retried=1, got %d", bulkOut.Retried)
	}
	var retriedJobStatus, cleanedJobStatus string
	_ = store.QueryRow(`SELECT status FROM publish_jobs WHERE post_id = ?`, draftOut.ID).Scan(&retriedJobStatus)
	_ = store.QueryRow(`SELECT status FROM publish_jobs WHERE id = 'j-clean'`).Scan(&cleanedJobStatus)
	if retriedJobStatus != "pending" || cleanedJobStatus != "failed" {
		t.Fatalf("status setelah bulk retry tidak sesuai: retried=%q cleaned=%q", retriedJobStatus, cleanedJobStatus)
	}
}
