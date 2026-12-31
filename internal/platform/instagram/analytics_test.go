package instagram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestFetchVideoMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/17890001/insights" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("metric") != "plays,likes,comments,shares,saved" {
			t.Errorf("unexpected metric query: %s", r.URL.Query().Get("metric"))
		}
		if r.URL.Query().Get("access_token") != "ig-tok" {
			t.Errorf("unexpected access_token: %s", r.URL.Query().Get("access_token"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{"name": "plays", "values": [{"value": 2500}]},
				{"name": "likes", "values": [{"value": 120}]},
				{"name": "comments", "values": [{"value": 15}]},
				{"name": "shares", "values": [{"value": 30}]},
				{"name": "saved", "total_value": {"value": 45}}
			]
		}`))
	}))
	defer srv.Close()

	prev := graphAnalyticsBaseURL
	graphAnalyticsBaseURL = srv.URL
	t.Cleanup(func() { graphAnalyticsBaseURL = prev })

	p := New(config.Config{})
	m, err := p.FetchVideoMetrics(context.Background(), "ig-tok", "17890001")
	if err != nil {
		t.Fatalf("FetchVideoMetrics error: %v", err)
	}
	if m.Views != 2500 || m.Likes != 120 || m.Comments != 15 || m.Shares != 30 || m.Saves != 45 {
		t.Fatalf("unexpected metrics: %+v", m)
	}
}
