package tiktok

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/platform"
)

func TestLoginUsesPKCEOnLocalhost(t *testing.T) {
	var verifier string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/token/" {
			verifier = r.FormValue("code_verifier")
			_, _ = w.Write([]byte(`{"open_id":"o","access_token":"t","refresh_token":"r","expires_in":7200}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"user":{"display_name":"Beni"}}}`))
	}))
	defer srv.Close()
	useAPI(t, srv.URL)

	cfg := config.Config{BaseURL: "http://localhost:8080", TikTokClientKey: "k", TikTokSecret: "s"}
	raw, err := New(cfg).AuthURL("acak")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	got, err := New(cfg).ExchangeCode(context.Background(), "code", "acak")
	if err != nil || got[0].DisplayName != "Beni" {
		t.Fatalf("akun = %+v, err = %v", got, err)
	}
	sum := sha256.Sum256([]byte(verifier))
	if len(verifier) < 43 || u.Query().Get("code_challenge") != hex.EncodeToString(sum[:]) {
		t.Fatalf("verifier %q tidak cocok dengan challenge %q", verifier, u.Query().Get("code_challenge"))
	}

	cfg.BaseURL = "https://zlftr.example"
	raw, _ = New(cfg).AuthURL("acak")
	if u, _ = url.Parse(raw); u.Query().Has("code_challenge") {
		t.Fatal("aplikasi web tidak memakai PKCE")
	}
}

func TestStartPublishUploadsWholeFile(t *testing.T) {
	// File jarang (sparse): ukurannya besar tanpa memakai disk
	for _, tc := range []struct {
		size   int64
		ranges []string
	}{
		{1000, []string{"bytes 0-999/1000"}},
		{150_000_000, []string{"bytes 0-63999999/150000000", "bytes 64000000-149999999/150000000"}},
	} {
		var ranges []string
		var received int64
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				n, _ := io.Copy(io.Discard, r.Body)
				received += n
				ranges = append(ranges, r.Header.Get("Content-Range"))
				w.WriteHeader(http.StatusCreated)
				return
			}
			var body struct {
				Source struct {
					Source string `json:"source"`
					Size   int64  `json:"video_size"`
					Count  int    `json:"total_chunk_count"`
				} `json:"source_info"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Source.Source != "FILE_UPLOAD" || body.Source.Size != tc.size || body.Source.Count != len(tc.ranges) {
				t.Errorf("source_info = %+v", body.Source)
			}
			_, _ = fmt.Fprintf(w, `{"data":{"publish_id":"p1","upload_url":"%s/up"},"error":{"code":"ok"}}`, srv.URL)
		}))
		useAPI(t, srv.URL)

		path := filepath.Join(t.TempDir(), "v.mp4")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(tc.size); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()

		res, err := New(config.Config{}).StartPublish(context.Background(), platform.PublishRequest{LocalPath: path, AccessToken: "t"})
		srv.Close()
		if err != nil || res.ContainerID != "p1" || !res.PendingPoll {
			t.Fatalf("hasil = %+v, err = %v", res, err)
		}
		if received != tc.size || fmt.Sprint(ranges) != fmt.Sprint(tc.ranges) {
			t.Fatalf("diterima %d byte, potongan %v", received, ranges)
		}
	}
}

func useAPI(t *testing.T, base string) {
	prev := apiBaseURL
	apiBaseURL = base
	t.Cleanup(func() { apiBaseURL = prev })
}
