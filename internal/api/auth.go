package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/username/zlftr/internal/config"
)

const (
	sessionCookie    = "zlftr_session"
	sessionTTL       = 30 * 24 * time.Hour
	maxLoginFailures = 10
)

type auth struct {
	cfg config.Config

	mu          sync.Mutex
	failures    int
	windowStart time.Time
}

// state: "ok" boleh masuk, "login" perlu password, "setup" ditolak karena password belum dipasang.
func (a *auth) state(r *http.Request) string {
	if !a.cfg.AuthEnabled() {
		if a.isLocal(r) {
			return "ok"
		}
		return "setup"
	}
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		if a.cfg.APIToken != "" && equal(token, a.cfg.APIToken) {
			return "ok"
		}
		return "login"
	}
	if c, err := r.Cookie(sessionCookie); err == nil && a.validSession(c.Value, time.Now()) {
		return "ok"
	}
	return "login"
}

// Tanpa password hanya komputer ini yang dilayani. Host ikut diperiksa supaya situs lain
// tidak bisa masuk lewat DNS rebinding, dan BaseURL supaya reverse proxy di mesin yang sama tetap ditolak.
func (a *auth) isLocal(r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(ip).IsLoopback() &&
		isLocalHost("//"+r.Host) && isLocalHost(a.cfg.BaseURL) &&
		r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("Forwarded") == ""
}

func isLocalHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

func (a *auth) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch a.state(r) {
		case "ok":
			next.ServeHTTP(w, r)
		case "setup":
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "akses dari luar komputer server butuh ZLFTR_PASSWORD di .env"})
		default:
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "perlu login atau token API yang benar"})
		}
	})
}

func (a *auth) session(w http.ResponseWriter, r *http.Request) {
	state := a.state(r)
	// Tiap kunjungan memperpanjang sesi yang masih berlaku
	if _, err := r.Cookie(sessionCookie); err == nil && state == "ok" && a.cfg.AuthEnabled() {
		a.setCookie(w)
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": state, "can_logout": state == "ok" && a.cfg.AuthEnabled()})
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "payload JSON tidak valid"})
		return
	}
	if a.cfg.Password == "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "ZLFTR_PASSWORD belum diisi di .env server"})
		return
	}

	ok, limited := a.checkPassword(body.Password, time.Now())
	if limited {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Terlalu banyak percobaan. Tunggu satu menit, lalu coba lagi."})
		return
	}
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Password salah."})
		return
	}
	a.setCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"state": "ok"})
}

// shortcut: batas ini berlaku untuk semua pengunjung, jadi penebak bisa menahan login orang lain; pisahkan per IP kalau itu terjadi.
func (a *auth) checkPassword(password string, now time.Time) (ok, limited bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if now.Sub(a.windowStart) > time.Minute {
		a.windowStart, a.failures = now, 0
	}
	if a.failures >= maxLoginFailures {
		return false, true
	}
	if !equal(password, a.cfg.Password) {
		a.failures++
		return false, false
	}
	return true, false
}

// shortcut: logout hanya menghapus cookie di browser ini; ganti ZLFTR_PASSWORD untuk mengeluarkan semua perangkat.
func (a *auth) logout(w http.ResponseWriter, _ *http.Request) {
	a.writeCookie(w, "", -1)
	writeJSON(w, http.StatusOK, map[string]string{"state": "login"})
}

func (a *auth) setCookie(w http.ResponseWriter) {
	a.writeCookie(w, a.signSession(time.Now().Add(sessionTTL)), int(sessionTTL.Seconds()))
}

func (a *auth) writeCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: strings.HasPrefix(a.cfg.BaseURL, "https://"),
	})
}

// Sesi adalah "<unix kadaluwarsa>.<hmac>". Kuncinya memuat password, jadi mengganti password membatalkan semua sesi.
func (a *auth) signSession(expires time.Time) string {
	exp := strconv.FormatInt(expires.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(a.cfg.MasterKey+"\x00"+a.cfg.Password))
	mac.Write([]byte("session:" + exp))
	return exp + "." + hex.EncodeToString(mac.Sum(nil))
}

func (a *auth) validSession(value string, now time.Time) bool {
	exp, _, _ := strings.Cut(value, ".")
	unix, err := strconv.ParseInt(exp, 10, 64)
	// Tanpa password tidak ada sesi yang sah
	return err == nil && a.cfg.Password != "" && now.Unix() < unix && equal(value, a.signSession(time.Unix(unix, 0)))
}

func equal(got, want string) bool {
	g, w := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:]) == 1
}
