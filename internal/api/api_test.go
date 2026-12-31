package api_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
