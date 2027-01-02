package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/platform"
)

type multiAccountProvider struct{ stubMetricsProvider }

func (*multiAccountProvider) AuthURL(state string) (string, error) {
	return "https://example.com/?state=" + state, nil
}
func (*multiAccountProvider) ExchangeCode(context.Context, string, string) ([]platform.TokenBundle, error) {
	return []platform.TokenBundle{
		{ExternalAccountID: "ig1", DisplayName: "@satu", AccessToken: "t"},
		{ExternalAccountID: "ig2", DisplayName: "@dua", AccessToken: "t"},
	}, nil
}

func TestOAuthCallbackStoresEveryAccount(t *testing.T) {
	store, err := db.OpenSQLite(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	srv := httptest.NewServer(api.NewRouter(api.Deps{
		Config: config.Config{BaseURL: "http://localhost:8080"},
		DB:     store, Broker: api.NewSSEBroker(), Cipher: crypto.NewDevCipher(),
		Providers: platform.NewRegistry(&multiAccountProvider{stubMetricsProvider{name: "instagram"}}),
	}))
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Login kedua memperbarui akun yang sama, bukan menggandakannya.
	for range 2 {
		res, err := client.Get(srv.URL + "/api/oauth/instagram/start?format=json")
		if err != nil {
			t.Fatal(err)
		}
		var start struct {
			URL string `json:"url"`
		}
		_ = json.NewDecoder(res.Body).Decode(&start)
		_ = res.Body.Close()
		auth, _ := url.Parse(start.URL)

		res, err = client.Get(srv.URL + "/api/oauth/instagram/callback?code=x&state=" + auth.Query().Get("state"))
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		loc, _ := url.Parse(res.Header.Get("Location"))
		if got := loc.Query().Get("name"); got != "@satu, @dua" {
			t.Fatalf("redirect = %s", loc)
		}
	}
	var n int
	if err := store.QueryRow(`SELECT COUNT(1) FROM accounts WHERE platform = 'instagram'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("akun tersimpan = %d, err = %v", n, err)
	}
}
