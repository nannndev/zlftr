package youtube

import (
	"bytes"
	"context"
	"encoding/json"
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

func (p *Provider) Name() string       { return "youtube" }
func (p *Provider) IsConfigured() bool { return p.cfg.IsYouTubeConfigured() }

func (p *Provider) redirectURI() string {
	return p.cfg.BaseURL + "/api/oauth/youtube/callback"
}

func (p *Provider) AuthURL(state string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("YOUTUBE_CLIENT_ID / YOUTUBE_CLIENT_SECRET belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("client_id", p.cfg.YouTubeClientID)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("response_type", "code")
	q.Set("scope", "https://www.googleapis.com/auth/youtube.upload https://www.googleapis.com/auth/youtube.readonly")
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("state", state)
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode(), nil
}

func (p *Provider) ExchangeCode(ctx context.Context, code string) (platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return platform.TokenBundle{}, fmt.Errorf("YOUTUBE_CLIENT_ID / YOUTUBE_CLIENT_SECRET belum dikonfigurasi")
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", p.cfg.YouTubeClientID)
	form.Set("client_secret", p.cfg.YouTubeSecret)
	form.Set("redirect_uri", p.redirectURI())
	form.Set("grant_type", "authorization_code")

	var tokResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return platform.TokenBundle{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := p.doJSON(req, &tokResp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("google exchange code gagal: %w", err)
	}

	// Ambil channel YouTube milik user
	chReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.googleapis.com/youtube/v3/channels?part=snippet&mine=true", nil)
	if err != nil {
		return platform.TokenBundle{}, err
	}
	chReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
	var chResp struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := p.doJSON(chReq, &chResp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("gagal mengambil channel YouTube: %w", err)
	}
	if len(chResp.Items) == 0 {
		return platform.TokenBundle{}, fmt.Errorf("akun Google ini belum memiliki channel YouTube")
	}

	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}

	return platform.TokenBundle{
		AccessToken:       tokResp.AccessToken,
		RefreshToken:      tokResp.RefreshToken,
		ExpiresAt:         time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
		ExternalAccountID: chResp.Items[0].ID,
		DisplayName:       chResp.Items[0].Snippet.Title,
		Scopes:            tokResp.Scope,
	}, nil
}

func (p *Provider) RefreshToken(ctx context.Context, _, currentRefreshToken string) (platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return platform.TokenBundle{}, fmt.Errorf("YOUTUBE_CLIENT_ID / YOUTUBE_CLIENT_SECRET belum dikonfigurasi")
	}
	if currentRefreshToken == "" {
		return platform.TokenBundle{}, fmt.Errorf("refresh_token YouTube kosong — hubungkan ulang akun")
	}

	form := url.Values{}
	form.Set("client_id", p.cfg.YouTubeClientID)
	form.Set("client_secret", p.cfg.YouTubeSecret)
	form.Set("refresh_token", currentRefreshToken)
	form.Set("grant_type", "refresh_token")

	var tokResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/token", strings.NewReader(form.Encode()))
	if err != nil {
		return platform.TokenBundle{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := p.doJSON(req, &tokResp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("refresh token YouTube gagal: %w", err)
	}
	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	return platform.TokenBundle{
		AccessToken:  tokResp.AccessToken,
		RefreshToken: currentRefreshToken,
		ExpiresAt:    time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// StartPublish mengunggah video langsung dari local file menggunakan YouTube Resumable Upload API.
func (p *Provider) StartPublish(ctx context.Context, req platform.PublishRequest) (platform.PublishResult, error) {
	if req.LocalPath == "" {
		return platform.PublishResult{}, fmt.Errorf("file video lokal tidak tersedia untuk upload YouTube Shorts")
	}

	f, err := os.Open(req.LocalPath)
	if err != nil {
		return platform.PublishResult{}, fmt.Errorf("buka file lokal YouTube: %w", err)
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		return platform.PublishResult{}, err
	}

	var opts struct {
		PrivacyStatus string `json:"privacy_status"`
		CategoryID    string `json:"category_id"`
	}
	_ = json.Unmarshal([]byte(req.OptionsJSON), &opts)
	if opts.PrivacyStatus == "" {
		opts.PrivacyStatus = "public"
	}
	if opts.CategoryID == "" {
		opts.CategoryID = "22" // People & Blogs
	}

	desc := platform.ComposeCaption(req.Caption, req.Hashtags)
	if !strings.Contains(strings.ToLower(desc), "#shorts") {
		if desc == "" {
			desc = "#Shorts"
		} else {
			desc += "\n#Shorts"
		}
	}

	metaBody, _ := json.Marshal(map[string]any{
		"snippet": map[string]any{
			"title":       req.Title,
			"description": desc,
			"categoryId":  opts.CategoryID,
		},
		"status": map[string]any{
			"privacyStatus":           opts.PrivacyStatus,
			"selfDeclaredMadeForKids": false,
		},
	})

	// Step 1: Inisiasi Resumable Upload Session
	initURL := "https://www.googleapis.com/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status"
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initURL, bytes.NewReader(metaBody))
	if err != nil {
		return platform.PublishResult{}, err
	}
	initReq.Header.Set("Authorization", "Bearer "+req.AccessToken)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	initReq.Header.Set("X-Upload-Content-Length", strconv.FormatInt(stat.Size(), 10))
	initReq.Header.Set("X-Upload-Content-Type", "video/mp4")

	initResp, err := p.httpClient.Do(initReq)
	if err != nil {
		return platform.PublishResult{}, fmt.Errorf("inisiasi upload YouTube gagal: %w", err)
	}
	defer initResp.Body.Close()
	if initResp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(initResp.Body, 1<<20))
		return platform.PublishResult{}, fmt.Errorf("inisiasi upload YouTube HTTP %d: %s", initResp.StatusCode, strings.TrimSpace(string(b)))
	}

	uploadURL := initResp.Header.Get("Location")
	if uploadURL == "" {
		return platform.PublishResult{}, fmt.Errorf("YouTube tidak mengembalikan header Location untuk resumable upload")
	}

	// Step 2: Stream file video ke uploadURL
	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, f)
	if err != nil {
		return platform.PublishResult{}, err
	}
	putReq.ContentLength = stat.Size()
	putReq.Header.Set("Content-Type", "video/mp4")

	var uploadResp struct {
		ID string `json:"id"`
	}
	if err := p.doJSON(putReq, &uploadResp); err != nil {
		return platform.PublishResult{}, fmt.Errorf("upload binary ke YouTube gagal: %w", err)
	}

	permalink := ""
	if uploadResp.ID != "" {
		permalink = "https://youtube.com/shorts/" + uploadResp.ID
	}

	return platform.PublishResult{
		PostID:        uploadResp.ID,
		Permalink:     permalink,
		PendingPoll:   false,
		StatusMessage: "YouTube Shorts berhasil diunggah",
	}, nil
}

func (p *Provider) PollStatus(_ context.Context, _ platform.PublishRequest, containerID string) (platform.PublishResult, error) {
	return platform.PublishResult{
		PostID:      containerID,
		PendingPoll: false,
	}, nil
}

func (p *Provider) doJSON(req *http.Request, out any) error {
	resp, err := p.httpClient.Do(req)
	if err != nil {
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
