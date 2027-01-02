package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/platform"
)

const (
	graphVersion = "v27.0"
	scopes       = "instagram_basic,instagram_content_publish,instagram_manage_insights,pages_show_list,pages_read_engagement,business_management"
)

var graphBaseURL = "https://graph.facebook.com/" + graphVersion

type Provider struct {
	cfg        config.Config
	httpClient *http.Client
}

func New(cfg config.Config) *Provider {
	return &Provider{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 10 * time.Minute},
	}
}

func (p *Provider) Name() string       { return "instagram" }
func (p *Provider) IsConfigured() bool { return p.cfg.IsInstagramConfigured() }

func (p *Provider) redirectURI() string {
	return p.cfg.BaseURL + "/api/oauth/instagram/callback"
}

func (p *Provider) AuthURL(state string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("META_APP_ID / META_APP_SECRET belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("client_id", p.cfg.MetaAppID)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("state", state)
	q.Set("response_type", "code")
	q.Set("scope", scopes)
	return "https://www.facebook.com/" + graphVersion + "/dialog/oauth?" + q.Encode(), nil
}

func (p *Provider) ExchangeCode(ctx context.Context, code, _ string) ([]platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return nil, fmt.Errorf("META_APP_ID / META_APP_SECRET belum dikonfigurasi")
	}

	// 1. Tukar authorization code dengan short-lived user token
	q := url.Values{}
	q.Set("client_id", p.cfg.MetaAppID)
	q.Set("client_secret", p.cfg.MetaAppSecret)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("code", code)

	var shortResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := p.getJSON(ctx, graphBaseURL+"/oauth/access_token?"+q.Encode(), &shortResp); err != nil {
		return nil, fmt.Errorf("meta exchange code gagal: %w", err)
	}

	// 2. Tukar ke long-lived token (~60 hari)
	lq := url.Values{}
	lq.Set("grant_type", "fb_exchange_token")
	lq.Set("client_id", p.cfg.MetaAppID)
	lq.Set("client_secret", p.cfg.MetaAppSecret)
	lq.Set("fb_exchange_token", shortResp.AccessToken)

	var longResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	accessToken := shortResp.AccessToken
	expiresIn := shortResp.ExpiresIn
	if err := p.getJSON(ctx, graphBaseURL+"/oauth/access_token?"+lq.Encode(), &longResp); err == nil && longResp.AccessToken != "" {
		accessToken = longResp.AccessToken
		if longResp.ExpiresIn > 0 {
			expiresIn = longResp.ExpiresIn
		}
	}
	if expiresIn <= 0 {
		expiresIn = 60 * 24 * 3600
	}

	// 3. Ambil Instagram Business / Creator Account yang terhubung dengan Facebook Page
	pq := url.Values{}
	pq.Set("fields", "id,name,instagram_business_account{id,username,name}")
	pq.Set("limit", "100")
	pq.Set("access_token", accessToken)

	var pagesResp struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			IG   *struct {
				ID       string `json:"id"`
				Username string `json:"username"`
				Name     string `json:"name"`
			} `json:"instagram_business_account"`
		} `json:"data"`
	}
	if err := p.getJSON(ctx, graphBaseURL+"/me/accounts?"+pq.Encode(), &pagesResp); err != nil {
		return nil, fmt.Errorf("gagal mengambil akun Instagram Business: %w", err)
	}

	var bundles []platform.TokenBundle
	for _, page := range pagesResp.Data {
		if page.IG != nil && page.IG.ID != "" {
			display := page.IG.Username
			if display == "" {
				display = page.IG.Name
			}
			if display != "" && !strings.HasPrefix(display, "@") {
				display = "@" + display
			}
			bundles = append(bundles, platform.TokenBundle{
				AccessToken:       accessToken,
				RefreshToken:      accessToken,
				ExpiresAt:         time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
				ExternalAccountID: page.IG.ID,
				DisplayName:       display,
				Scopes:            scopes,
			})
		}
	}

	if len(pagesResp.Data) == 0 {
		return nil, fmt.Errorf("Facebook tidak memberikan satu pun Halaman. Pastikan akun Facebook ini mengelola sebuah Halaman, lalu centang Halaman itu saat login")
	}
	if len(bundles) == 0 {
		names := make([]string, len(pagesResp.Data))
		for i, page := range pagesResp.Data {
			names[i] = page.Name
		}
		return nil, fmt.Errorf("Halaman %s terbaca, tetapi belum ada akun Instagram Business/Creator yang terhubung. Hubungkan Instagram ke Halaman itu, lalu centang keduanya saat login", strings.Join(names, ", "))
	}
	return bundles, nil
}

func (p *Provider) RefreshToken(ctx context.Context, currentAccessToken, _ string) (platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return platform.TokenBundle{}, fmt.Errorf("META_APP_ID / META_APP_SECRET belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("grant_type", "fb_exchange_token")
	q.Set("client_id", p.cfg.MetaAppID)
	q.Set("client_secret", p.cfg.MetaAppSecret)
	q.Set("fb_exchange_token", currentAccessToken)

	var resp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := p.getJSON(ctx, graphBaseURL+"/oauth/access_token?"+q.Encode(), &resp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("refresh token Instagram gagal: %w", err)
	}
	expiresIn := resp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 60 * 24 * 3600
	}
	return platform.TokenBundle{
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.AccessToken,
		ExpiresAt:    time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// StartPublish membuat container Reels, mengirim filenya langsung ke Meta, lalu mengembalikan creation_id untuk di-poll.
func (p *Provider) StartPublish(ctx context.Context, req platform.PublishRequest) (platform.PublishResult, error) {
	if req.ExternalAccountID == "" {
		return platform.PublishResult{}, fmt.Errorf("external_account_id Instagram kosong")
	}

	f, err := os.Open(req.LocalPath)
	if err != nil {
		return platform.PublishResult{}, fmt.Errorf("buka file video gagal: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return platform.PublishResult{}, fmt.Errorf("baca ukuran file video gagal: %w", err)
	}

	var opts struct {
		ShareToFeed *bool `json:"share_to_feed"`
	}
	_ = json.Unmarshal([]byte(req.OptionsJSON), &opts)
	shareToFeed := true
	if opts.ShareToFeed != nil {
		shareToFeed = *opts.ShareToFeed
	}

	form := url.Values{}
	form.Set("media_type", "REELS")
	form.Set("upload_type", "resumable")
	form.Set("caption", platform.ComposeCaption(req.Caption, req.Hashtags))
	form.Set("share_to_feed", fmt.Sprintf("%t", shareToFeed))
	form.Set("access_token", req.AccessToken)

	var createResp struct {
		ID  string `json:"id"`
		URI string `json:"uri"`
	}
	endpoint := fmt.Sprintf("%s/%s/media", graphBaseURL, url.PathEscape(req.ExternalAccountID))
	if err := p.postFormJSON(ctx, endpoint, form, &createResp); err != nil {
		return platform.PublishResult{}, fmt.Errorf("buat container IG Reels gagal: %w", err)
	}
	if createResp.ID == "" || createResp.URI == "" {
		return platform.PublishResult{}, fmt.Errorf("response container IG tidak berisi id atau alamat upload")
	}
	if err := p.upload(ctx, createResp.URI, req.AccessToken, f, info.Size()); err != nil {
		return platform.PublishResult{}, fmt.Errorf("kirim video ke Instagram gagal: %w", err)
	}

	return platform.PublishResult{
		ContainerID:   createResp.ID,
		PendingPoll:   true,
		StatusMessage: "Video terkirim, menunggu pemrosesan Meta",
	}, nil
}

// PollStatus memeriksa status container dan menerbitkan Reels saat status FINISHED.
func (p *Provider) PollStatus(ctx context.Context, req platform.PublishRequest, containerID string) (platform.PublishResult, error) {
	q := url.Values{}
	q.Set("fields", "status_code,status")
	q.Set("access_token", req.AccessToken)

	var statusResp struct {
		StatusCode string `json:"status_code"`
		Status     string `json:"status"`
	}
	endpoint := fmt.Sprintf("%s/%s?%s", graphBaseURL, url.PathEscape(containerID), q.Encode())
	if err := p.getJSON(ctx, endpoint, &statusResp); err != nil {
		return platform.PublishResult{}, fmt.Errorf("cek status container IG gagal: %w", err)
	}

	switch strings.ToUpper(statusResp.StatusCode) {
	case "IN_PROGRESS", "":
		return platform.PublishResult{
			ContainerID:   containerID,
			PendingPoll:   true,
			StatusMessage: "Meta masih memproses video Reels",
		}, nil
	case "ERROR", "EXPIRED":
		return platform.PublishResult{}, fmt.Errorf("%w: container IG %s: %s", platform.ErrRejected, statusResp.StatusCode, statusResp.Status)
	case "FINISHED", "PUBLISHED":
		// Publish container
		pubForm := url.Values{}
		pubForm.Set("creation_id", containerID)
		pubForm.Set("access_token", req.AccessToken)

		var pubResp struct {
			ID string `json:"id"`
		}
		pubEndpoint := fmt.Sprintf("%s/%s/media_publish", graphBaseURL, url.PathEscape(req.ExternalAccountID))
		if err := p.postFormJSON(ctx, pubEndpoint, pubForm, &pubResp); err != nil {
			return platform.PublishResult{}, fmt.Errorf("media_publish IG gagal: %w", err)
		}

		permalink := ""
		if pubResp.ID != "" {
			pq := url.Values{}
			pq.Set("fields", "permalink")
			pq.Set("access_token", req.AccessToken)
			var linkResp struct {
				Permalink string `json:"permalink"`
			}
			_ = p.getJSON(ctx, fmt.Sprintf("%s/%s?%s", graphBaseURL, url.PathEscape(pubResp.ID), pq.Encode()), &linkResp)
			permalink = linkResp.Permalink
		}

		return platform.PublishResult{
			ContainerID:   containerID,
			PostID:        pubResp.ID,
			Permalink:     permalink,
			PendingPoll:   false,
			StatusMessage: "Instagram Reels berhasil tayang",
		}, nil
	default:
		return platform.PublishResult{
			ContainerID:   containerID,
			PendingPoll:   true,
			StatusMessage: fmt.Sprintf("Status container IG: %s", statusResp.StatusCode),
		}, nil
	}
}

// shortcut: satu kiriman dari awal tanpa melanjutkan yang putus, pakai header offset kalau file besar sering gagal.
func (p *Provider) upload(ctx context.Context, uri, accessToken string, body io.Reader, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Authorization", "OAuth "+accessToken)
	req.Header.Set("offset", "0")
	req.Header.Set("file_size", strconv.FormatInt(size, 10))
	var resp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	if err := p.doJSON(req, &resp); err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("ditolak Meta: %s", resp.Message)
	}
	return nil
}

func (p *Provider) getJSON(ctx context.Context, rawURL string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	return p.doJSON(req, out)
}

func (p *Provider) postFormJSON(ctx context.Context, rawURL string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return p.doJSON(req, out)
}

func (p *Provider) doJSON(req *http.Request, out any) error {
	resp, err := p.httpClient.Do(req)
	if err != nil {
		// Token dan app secret ada di query, jangan sampai ikut ke pesan error
		var ue *url.Error
		if errors.As(err, &ue) {
			ue.URL, _, _ = strings.Cut(ue.URL, "?")
		}
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode JSON gagal: %w", err)
	}
	return nil
}
