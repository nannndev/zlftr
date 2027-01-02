package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAgentTracker(t *testing.T) {
	now := time.Now()
	tr := newAgentTracker(nil)
	tr.now = func() time.Time { return now }
	use := func(session string, during func()) {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Zlftr-Session", session)
		r.Header.Set("X-Zlftr-Agent", "Claude Code")
		r.Header.Set("X-Zlftr-Tool", "upload_video")
		tr.track(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { during() })).ServeHTTP(httptest.NewRecorder(), r)
	}

	use("a", func() {
		now = now.Add(time.Hour) // unggahan lama tetap dihitung sedang berjalan
		if got := tr.active(""); len(got) != 1 || !got[0].Busy || got[0].Tool != "upload_video" {
			t.Fatalf("agent yang bekerja harus terlihat: %+v", got)
		}
	})
	if got := tr.active(""); len(got) != 1 || got[0].Busy || got[0].Name != "Claude Code" {
		t.Fatalf("agent yang baru selesai harus masih terlihat: %+v", got)
	}
	if got := tr.active("a"); len(got) != 0 {
		t.Fatalf("agent tidak boleh melihat dirinya sendiri: %+v", got)
	}
	now = now.Add(agentActiveFor + time.Second)
	if got := tr.active(""); len(got) != 0 {
		t.Fatalf("agent yang sudah lama diam harus hilang: %+v", got)
	}

	tr.track(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if got := tr.active(""); len(got) != 0 {
		t.Fatalf("browser bukan agent: %+v", got)
	}
}
