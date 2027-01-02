package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestFetchChannel(t *testing.T) {
	empty := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/channels":
			_, _ = w.Write([]byte(`{"items":[{"statistics":{"viewCount":"900","subscriberCount":"12","videoCount":"2","hiddenSubscriberCount":false},
				"contentDetails":{"relatedPlaylists":{"uploads":"UU1"}}}]}`))
		case "/playlistItems":
			if empty {
				http.Error(w, `{"error":"playlistNotFound"}`, http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"contentDetails":{"videoId":"a"}},{"contentDetails":{"videoId":"b"}}]}`))
		case "/videos":
			if got := r.URL.Query().Get("id"); got != "a,b" {
				t.Errorf("id = %q", got)
			}
			_, _ = w.Write([]byte(`{"items":[
				{"id":"a","snippet":{"title":"Satu"},"status":{"privacyStatus":"public"},"statistics":{"viewCount":"700","likeCount":"5"}},
				{"id":"b","snippet":{"title":"Dua"},"status":{"privacyStatus":"private"},"statistics":{}}]}`))
		}
	}))
	defer srv.Close()
	prev := youtubeAnalyticsBaseURL
	youtubeAnalyticsBaseURL = srv.URL
	t.Cleanup(func() { youtubeAnalyticsBaseURL = prev })

	p := New(config.Config{})
	ch, err := p.FetchChannel(context.Background(), "tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if *ch.Views != 900 || *ch.Subscribers != 12 || len(ch.Videos) != 2 || *ch.Videos[0].Views != 700 || ch.Videos[1].Privacy != "private" {
		t.Fatalf("channel = %+v", ch)
	}

	empty = true
	if ch, err = p.FetchChannel(context.Background(), "tok", ""); err != nil || len(ch.Videos) != 0 {
		t.Fatalf("channel kosong: %+v, %v", ch, err)
	}
}
