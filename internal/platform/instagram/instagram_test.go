package instagram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/username/zlftr/internal/config"
)

func TestExchangeCodeReturnsEveryAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me/accounts" {
			_, _ = w.Write([]byte(`{"data":[
				{"id":"p1","instagram_business_account":{"id":"ig1","username":"satu"}},
				{"id":"p2"},
				{"id":"p3","instagram_business_account":{"id":"ig2","username":"dua"}}
			]}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
	}))
	defer srv.Close()
	prev := graphBaseURL
	graphBaseURL = srv.URL
	t.Cleanup(func() { graphBaseURL = prev })

	got, err := New(config.Config{MetaAppID: "a", MetaAppSecret: "b"}).ExchangeCode(context.Background(), "code", "state")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ExternalAccountID != "ig1" || got[1].DisplayName != "@dua" || got[1].AccessToken != "tok" {
		t.Fatalf("harus dua akun, dapat: %+v", got)
	}
}

func TestExchangeCodeExplainsMissingAccount(t *testing.T) {
	for pages, want := range map[string]string{
		`{"data":[]}`: "tidak memberikan satu pun Halaman",
		`{"data":[{"id":"p1","name":"Toko Kopi"}]}`: "Toko Kopi",
	} {
		useAPI(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/me/accounts" {
				_, _ = w.Write([]byte(pages))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"tok"}`))
		})
		_, err := New(config.Config{MetaAppID: "a", MetaAppSecret: "b"}).ExchangeCode(context.Background(), "c", "s")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("pesan harus memuat %q, dapat: %v", want, err)
		}
	}
}
