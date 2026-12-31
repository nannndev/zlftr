package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestFetchVideoMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/videos" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("part") != "statistics" || r.URL.Query().Get("id") != "dQw4w9WgXcQ" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer yt-tok" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items": [
				{
					"id": "dQw4w9WgXcQ",
					"statistics": {
						"viewCount": "54321",
						"likeCount": "3210",
						"commentCount": "123",
						"favoriteCount": "50"
					}
				}
			]
		}`))
	}))
	defer srv.Close()

	prev := youtubeAnalyticsBaseURL
	youtubeAnalyticsBaseURL = srv.URL
	t.Cleanup(func() { youtubeAnalyticsBaseURL = prev })

	p := New(config.Config{})
	m, err := p.FetchVideoMetrics(context.Background(), "yt-tok", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("FetchVideoMetrics error: %v", err)
	}
	if m.Views != 54321 || m.Likes != 3210 || m.Comments != 123 || m.Saves != 50 {
		t.Fatalf("unexpected metrics: %+v", m)
	}
}
