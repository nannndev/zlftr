package tiktok

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestFetchChannelFollowsPages(t *testing.T) {
	denied := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if denied {
			http.Error(w, `{"error":{"code":"scope_not_authorized"}}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/user/info/" {
			_, _ = w.Write([]byte(`{"data":{"user":{"follower_count":7,"likes_count":90,"video_count":2}},"error":{"code":"ok"}}`))
			return
		}
		var body struct {
			Cursor int64 `json:"cursor"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Cursor == 0 {
			_, _ = w.Write([]byte(`{"data":{"videos":[{"id":"1","title":"Satu","create_time":1767225600,"view_count":50}],"cursor":99,"has_more":true},"error":{"code":"ok"}}`))
			return
		}
		if body.Cursor != 99 {
			t.Errorf("cursor = %d", body.Cursor)
		}
		_, _ = w.Write([]byte(`{"data":{"videos":[{"id":"2","video_description":"Dua"}],"has_more":false},"error":{"code":"ok"}}`))
	}))
	defer srv.Close()
	useAPI(t, srv.URL)

	ch, err := New(config.Config{}).FetchChannel(context.Background(), "t", "")
	if err != nil {
		t.Fatal(err)
	}
	if *ch.Subscribers != 7 || *ch.Likes != 90 || len(ch.Videos) != 2 || ch.Videos[0].PublishedAt != "2026-01-01T00:00:00Z" || ch.Videos[1].Title != "Dua" {
		t.Fatalf("channel = %+v", ch)
	}

	denied = true
	if _, err = New(config.Config{}).FetchChannel(context.Background(), "t", ""); err == nil || !strings.Contains(err.Error(), "hubungkan lagi") {
		t.Fatalf("tanpa izin harus ada petunjuk, dapat: %v", err)
	}
}
