package tiktok

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestFetchVideoMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/video/query/" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tt-tok" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}
		var reqBody struct {
			Filters struct {
				VideoIDs []string `json:"video_ids"`
			} `json:"filters"`
		}
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		if len(reqBody.Filters.VideoIDs) != 1 || reqBody.Filters.VideoIDs[0] != "7123456" {
			t.Errorf("unexpected request body: %+v", reqBody)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"videos": [
					{
						"id": "7123456",
						"view_count": 10000,
						"like_count": 850,
						"comment_count": 42,
						"share_count": 99
					}
				]
			},
			"error": {"code": "ok", "message": ""}
		}`))
	}))
	defer srv.Close()

	prev := tiktokAnalyticsBaseURL
	tiktokAnalyticsBaseURL = srv.URL
	t.Cleanup(func() { tiktokAnalyticsBaseURL = prev })

	p := New(config.Config{})
	m, err := p.FetchVideoMetrics(context.Background(), "tt-tok", "7123456")
	if err != nil {
		t.Fatalf("FetchVideoMetrics error: %v", err)
	}
	if m.Views != 10000 || m.Likes != 850 || m.Comments != 42 || m.Shares != 99 {
		t.Fatalf("unexpected metrics: %+v", m)
	}
}
