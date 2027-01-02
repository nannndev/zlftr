package instagram

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/platform"
)

func useAPI(t *testing.T, h http.HandlerFunc) *httptest.Server {
	srv := httptest.NewServer(h)
	prev := graphBaseURL
	graphBaseURL = srv.URL
	t.Cleanup(func() { graphBaseURL = prev; srv.Close() })
	return srv
}

func TestFetchChannel(t *testing.T) {
	insights := true
	useAPI(t, func(w http.ResponseWriter, r *http.Request) {
		fields := r.URL.Query().Get("fields")
		switch {
		case r.URL.Path == "/ig1":
			_, _ = w.Write([]byte(`{"followers_count":88,"media_count":3}`))
		case strings.Contains(fields, "insights") && !insights:
			w.WriteHeader(http.StatusBadRequest)
		case strings.Contains(fields, "insights"):
			_, _ = w.Write([]byte(`{"data":[{"id":"m1","media_type":"VIDEO","timestamp":"2026-12-01T10:00:00+0000","like_count":5,"insights":{"data":[{"values":[{"value":700}]}]}},{"id":"m2","media_type":"IMAGE"}]}`))
		default:
			_, _ = w.Write([]byte(`{"data":[{"id":"m1","media_type":"VIDEO","caption":"Halo"}]}`))
		}
	})
	p := New(config.Config{})
	ch, err := p.FetchChannel(context.Background(), "t", "ig1")
	if err != nil {
		t.Fatal(err)
	}
	if *ch.Subscribers != 88 || len(ch.Videos) != 1 || *ch.Videos[0].Views != 700 || ch.Videos[0].PublishedAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("isi akun salah: %+v", ch)
	}
	insights = false
	if ch, err = p.FetchChannel(context.Background(), "t", "ig1"); err != nil || len(ch.Videos) != 1 || ch.Videos[0].Views != nil {
		t.Fatalf("tanpa insight daftar harus tetap tampil: %+v %v", ch, err)
	}
}

func TestStartPublishSendsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.mp4")
	if err := os.WriteFile(path, []byte("isi video"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply, sent := `{"success":true}`, ""
	var srv *httptest.Server
	srv = useAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ig1/media" {
			if r.FormValue("upload_type") != "resumable" || r.FormValue("media_type") != "REELS" {
				t.Errorf("container salah: %v", r.Form)
			}
			_, _ = w.Write([]byte(`{"id":"c1","uri":"` + srv.URL + `/up/c1"}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		if r.URL.Path != "/up/c1" || r.Header.Get("Authorization") != "OAuth t" || r.Header.Get("offset") != "0" || r.Header.Get("file_size") != "9" {
			t.Errorf("upload salah: %s %v", r.URL.Path, r.Header)
		}
		_, _ = w.Write([]byte(reply))
	})
	p := New(config.Config{})
	req := platform.PublishRequest{LocalPath: path, AccessToken: "t", ExternalAccountID: "ig1"}
	if res, err := p.StartPublish(context.Background(), req); err != nil || res.ContainerID != "c1" || !res.PendingPoll || sent != "isi video" {
		t.Fatalf("%+v %v %q", res, err, sent)
	}
	reply = `{"success":false,"message":"rusak"}`
	if _, err := p.StartPublish(context.Background(), req); err == nil {
		t.Fatal("upload yang ditolak harus gagal")
	}
}

func TestNetworkErrorHidesToken(t *testing.T) {
	useAPI(t, nil).Close()
	_, err := New(config.Config{}).FetchVideoMetrics(context.Background(), "rahasia", "1")
	if err == nil || strings.Contains(err.Error(), "rahasia") {
		t.Fatalf("token bocor atau tidak ada error: %v", err)
	}
}
