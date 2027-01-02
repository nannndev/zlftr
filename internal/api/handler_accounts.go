package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type oauthStateEntry struct {
	platform  string
	expiresAt time.Time
}

type oauthStateStore struct {
	mu      sync.Mutex
	entries map[string]oauthStateEntry
}

func newOAuthStateStore() *oauthStateStore {
	return &oauthStateStore{entries: make(map[string]oauthStateEntry)}
}

func (s *oauthStateStore) create(platform string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	state := hex.EncodeToString(b)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.entries {
		if now.After(v.expiresAt) {
			delete(s.entries, k)
		}
	}
	s.entries[state] = oauthStateEntry{
		platform:  platform,
		expiresAt: now.Add(10 * time.Minute),
	}
	return state
}

func (s *oauthStateStore) consume(state, platform string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[state]
	if !ok {
		return false
	}
	delete(s.entries, state)
	if time.Now().After(entry.expiresAt) {
		return false
	}
	return entry.platform == platform
}

func listAccountsHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := d.DB.QueryContext(r.Context(), `
			SELECT id, platform, external_account_id, display_name, status,
			       COALESCE(token_expires_at, ''), COALESCE(scopes, ''), updated_at
			FROM accounts
			ORDER BY platform ASC, display_name ASC
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		defer rows.Close()

		accounts := make([]map[string]any, 0)
		for rows.Next() {
			var id, plat, extID, name, status, expires, scopes, updated string
			if err := rows.Scan(&id, &plat, &extID, &name, &status, &expires, &scopes, &updated); err == nil {
				accounts = append(accounts, map[string]any{
					"id":                  id,
					"platform":            plat,
					"external_account_id": extID,
					"display_name":        name,
					"status":              status,
					"token_expires_at":    expires,
					"scopes":              scopes,
					"updated_at":          updated,
				})
			}
		}

		configured := map[string]bool{}
		if d.Providers != nil {
			configured = d.Providers.ConfiguredMap()
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"accounts":   accounts,
			"configured": configured,
		})
	}
}

func deleteAccountHandler(db *sql.DB, broker *SSEBroker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		res, err := db.ExecContext(r.Context(), `DELETE FROM accounts WHERE id = ?`, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "akun tidak ditemukan"})
			return
		}
		broker.Publish(Event{Type: "account.deleted", Payload: map[string]string{"id": id}})
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "deleted": "true"})
	}
}

func refreshAccountHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var plat, name string
		var accessEnc, refreshEnc []byte
		err := d.DB.QueryRowContext(r.Context(), `
			SELECT platform, display_name, access_token_enc, refresh_token_enc
			FROM accounts WHERE id = ?
		`, id).Scan(&plat, &name, &accessEnc, &refreshEnc)
		if err == sql.ErrNoRows {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "akun tidak ditemukan"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		provider, ok := d.Providers.Get(plat)
		if !ok || !provider.IsConfigured() {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "kredensial OAuth untuk " + plat + " belum dikonfigurasi"})
			return
		}

		curAccess, err := d.Cipher.Decrypt(accessEnc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal dekripsi token"})
			return
		}
		var curRefresh string
		if len(refreshEnc) > 0 {
			curRefresh, _ = d.Cipher.Decrypt(refreshEnc)
		}

		bundle, err := provider.RefreshToken(r.Context(), curAccess, curRefresh)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}

		newAccessEnc, err := d.Cipher.Encrypt(bundle.AccessToken)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gagal enkripsi token baru"})
			return
		}
		newRefreshEnc := refreshEnc
		if bundle.RefreshToken != "" {
			if enc, err := d.Cipher.Encrypt(bundle.RefreshToken); err == nil {
				newRefreshEnc = enc
			}
		}

		expStr := bundle.ExpiresAt.UTC().Format(sqliteTimeLayout)
		_, err = d.DB.ExecContext(r.Context(), `
			UPDATE accounts
			SET access_token_enc = ?, refresh_token_enc = ?, token_expires_at = ?, status = 'active', updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, newAccessEnc, newRefreshEnc, expStr, id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		d.Broker.Publish(Event{
			Type:    "account.refreshed",
			Payload: map[string]any{"id": id, "platform": plat, "display_name": name, "token_expires_at": expStr},
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"id":               id,
			"status":           "active",
			"token_expires_at": expStr,
		})
	}
}

func oauthStartHandler(d Deps, states *oauthStateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plat := chi.URLParam(r, "platform")
		provider, ok := d.Providers.Get(plat)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "platform tidak didukung: " + plat})
			return
		}
		if !provider.IsConfigured() {
			msg := "kredensial OAuth untuk " + plat + " belum diisi di .env"
			if r.URL.Query().Get("format") == "json" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
				return
			}
			http.Redirect(w, r, "/?tab=accounts&oauth_error="+url.QueryEscape(msg), http.StatusFound)
			return
		}

		state := states.create(plat)
		authURL, err := provider.AuthURL(state)
		if err != nil {
			http.Redirect(w, r, "/?tab=accounts&oauth_error="+url.QueryEscape(err.Error()), http.StatusFound)
			return
		}

		if r.URL.Query().Get("format") == "json" {
			writeJSON(w, http.StatusOK, map[string]string{"url": authURL})
			return
		}
		http.Redirect(w, r, authURL, http.StatusFound)
	}
}

func oauthCallbackHandler(d Deps, states *oauthStateStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plat := chi.URLParam(r, "platform")
		failRedirect := func(msg string) {
			http.Redirect(w, r, "/?tab=accounts&oauth_error="+url.QueryEscape(msg), http.StatusFound)
		}

		if oauthErr := r.URL.Query().Get("error"); oauthErr != "" {
			desc := r.URL.Query().Get("error_description")
			if desc != "" {
				oauthErr += ": " + desc
			}
			failRedirect(oauthErr)
			return
		}

		state := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")
		if state == "" || code == "" || !states.consume(state, plat) {
			failRedirect("state OAuth tidak valid atau sudah kadaluwarsa")
			return
		}

		provider, ok := d.Providers.Get(plat)
		if !ok {
			failRedirect("platform tidak dikenal")
			return
		}

		bundles, err := provider.ExchangeCode(r.Context(), code, state)
		if err != nil {
			failRedirect(err.Error())
			return
		}

		tx, err := d.DB.BeginTx(r.Context(), nil)
		if err != nil {
			failRedirect("gagal menyimpan akun ke SQLite: " + err.Error())
			return
		}
		defer func() { _ = tx.Rollback() }()

		names := make([]string, 0, len(bundles))
		for _, bundle := range bundles {
			accessEnc, err := d.Cipher.Encrypt(bundle.AccessToken)
			if err != nil {
				failRedirect("gagal mengenkripsi access token")
				return
			}
			var refreshEnc []byte
			if bundle.RefreshToken != "" {
				refreshEnc, err = d.Cipher.Encrypt(bundle.RefreshToken)
				if err != nil {
					failRedirect("gagal mengenkripsi refresh token")
					return
				}
			}

			accID := uuid.NewString()
			expStr := bundle.ExpiresAt.UTC().Format(sqliteTimeLayout)
			_, err = tx.ExecContext(r.Context(), `
				INSERT INTO accounts (
					id, platform, external_account_id, display_name,
					access_token_enc, refresh_token_enc, token_expires_at, scopes, status
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'active')
				ON CONFLICT(platform, external_account_id) DO UPDATE SET
					display_name      = excluded.display_name,
					access_token_enc  = excluded.access_token_enc,
					refresh_token_enc = COALESCE(excluded.refresh_token_enc, accounts.refresh_token_enc),
					token_expires_at  = excluded.token_expires_at,
					scopes            = excluded.scopes,
					status            = 'active',
					updated_at        = CURRENT_TIMESTAMP
			`, accID, plat, bundle.ExternalAccountID, bundle.DisplayName, accessEnc, refreshEnc, expStr, bundle.Scopes)
			if err != nil {
				failRedirect("gagal menyimpan akun ke SQLite: " + err.Error())
				return
			}
			names = append(names, bundle.DisplayName)
		}
		if err := tx.Commit(); err != nil {
			failRedirect("gagal menyimpan akun ke SQLite: " + err.Error())
			return
		}

		name := strings.Join(names, ", ")
		d.Broker.Publish(Event{
			Type: "account.connected",
			Payload: map[string]any{
				"platform":     plat,
				"display_name": name,
			},
		})
		http.Redirect(w, r, "/?tab=accounts&connected="+url.QueryEscape(plat)+"&name="+url.QueryEscape(name), http.StatusFound)
	}
}
