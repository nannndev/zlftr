package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/platform"
)

type reqOpt func(*http.Request)

func header(k, v string) reqOpt { return func(r *http.Request) { r.Header.Set(k, v) } }
func from(addr, host string) reqOpt {
	return func(r *http.Request) { r.RemoteAddr, r.Host = addr, host }
}

func testRouter(t *testing.T, cfg config.Config) func(method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	t.Helper()
	store, err := db.OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewRouter(Deps{Config: cfg, DB: store, Broker: NewSSEBroker(), Cipher: crypto.NewDevCipher(), Providers: platform.NewRegistry()})
	return func(method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = "127.0.0.1:5000", "localhost:8080"
		for _, o := range opts {
			o(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
}

func want(t *testing.T, name string, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("%s: status = %d, harap %d (%s)", name, w.Code, code, w.Body)
	}
}

func TestWithoutPasswordOnlyThisComputer(t *testing.T) {
	do := testRouter(t, config.Config{BaseURL: "http://localhost:8080"})
	want(t, "lokal", do("GET", "/api/posts", ""), 200)
	want(t, "ipv6", do("GET", "/api/posts", "", from("[::1]:1", "[::1]:8080")), 200)
	want(t, "jaringan", do("GET", "/api/posts", "", from("192.168.1.9:1", "192.168.1.2:8080")), 403)
	want(t, "dns rebinding", do("GET", "/api/posts", "", from("127.0.0.1:1", "jahat.example")), 403)
	want(t, "proxy", do("GET", "/api/posts", "", header("X-Forwarded-For", "1.2.3.4")), 403)
	want(t, "situs lain", do("POST", "/api/analytics/sync", "", header("Sec-Fetch-Site", "cross-site")), 403)

	public := testRouter(t, config.Config{BaseURL: "https://zlftr.example"})
	want(t, "base url publik", public("GET", "/api/posts", ""), 403)
}

func TestPasswordAndToken(t *testing.T) {
	cfg := config.Config{BaseURL: "https://zlftr.example", Password: "rahasia-sekali", APIToken: "token-agent-yang-panjang"}
	do := testRouter(t, cfg)

	for _, p := range []string{"/api/health", "/api/posts", "/api/media", "/api/media/x/stream", "/api/events", "/api/accounts", "/api/analytics/overview", "/api/oauth/youtube/start", "/api/jobs/x/logs"} {
		want(t, p, do("GET", p, ""), 401)
	}
	want(t, "hapus", do("DELETE", "/api/posts/x", ""), 401)
	want(t, "callback memakai state", do("GET", "/api/oauth/youtube/callback?state=x&code=y", ""), 302)

	want(t, "token", do("GET", "/api/posts", "", header("Authorization", "Bearer "+cfg.APIToken)), 200)
	want(t, "token salah", do("GET", "/api/posts", "", header("Authorization", "Bearer salah")), 401)
	want(t, "password bukan token", do("GET", "/api/posts", "", header("Authorization", "Bearer "+cfg.Password)), 401)

	login := do("POST", "/api/login", `{"password":"rahasia-sekali"}`)
	want(t, "login", login, 200)
	c := login.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie tidak aman: %+v", c)
	}
	cookie := header("Cookie", c.Name+"="+c.Value)
	want(t, "sesi", do("GET", "/api/posts", "", cookie), 200)
	want(t, "situs lain", do("DELETE", "/api/posts/x", "", cookie, header("Sec-Fetch-Site", "cross-site")), 403)
	want(t, "sesi diubah", do("GET", "/api/posts", "", header("Cookie", c.Name+"=9"+c.Value)), 401)

	cfg.Password = "password-baru"
	want(t, "ganti password", testRouter(t, cfg)("GET", "/api/posts", "", cookie), 401)
	// Hanya token yang diisi: cookie buatan sendiri dengan password kosong harus ditolak
	cfg.Password = ""
	forged := (&auth{cfg: cfg}).signSession(time.Now().Add(time.Hour))
	want(t, "password kosong", testRouter(t, cfg)("GET", "/api/posts", "", header("Cookie", sessionCookie+"="+forged)), 401)
}

func TestSessionExpiresAndLoginIsLimited(t *testing.T) {
	a := &auth{cfg: config.Config{Password: "rahasia-sekali"}}
	now := time.Now()
	s := a.signSession(now.Add(time.Minute))
	if !a.validSession(s, now) || a.validSession(s, now.Add(2*time.Minute)) {
		t.Fatal("masa berlaku sesi salah")
	}
	for range maxLoginFailures {
		a.checkPassword("salah", now)
	}
	if _, limited := a.checkPassword("rahasia-sekali", now); !limited {
		t.Fatal("percobaan ke-11 harus ditahan")
	}
	if ok, _ := a.checkPassword("rahasia-sekali", now.Add(61*time.Second)); !ok {
		t.Fatal("setelah satu menit login harus bisa lagi")
	}
}
