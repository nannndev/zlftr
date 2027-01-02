package tiktok

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/platform"
)

var apiBaseURL = "https://open.tiktokapis.com/v2"

// TikTok menerima potongan 5-64 MB, dan potongan terakhir sampai 128 MB.
const maxChunk = 64_000_000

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

func (p *Provider) Name() string       { return "tiktok" }
func (p *Provider) IsConfigured() bool { return p.cfg.IsTikTokConfigured() }

func (p *Provider) redirectURI() string {
	return p.cfg.BaseURL + "/api/oauth/tiktok/callback"
}

// codeVerifier mengembalikan rahasia PKCE untuk satu login. Hanya aplikasi Desktop TikTok yang boleh
// memakai localhost, dan hanya jenis itu yang memakai PKCE. state acak dan sekali pakai, jadi hasilnya juga.
func (p *Provider) codeVerifier(state string) string {
	if strings.HasPrefix(p.cfg.BaseURL, "https://") {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(p.cfg.TikTokSecret))
	mac.Write([]byte(state))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *Provider) AuthURL(state string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("TIKTOK_CLIENT_KEY / TIKTOK_CLIENT_SECRET belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("client_key", p.cfg.TikTokClientKey)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("response_type", "code")
	q.Set("scope", "user.info.basic,user.info.stats,video.list,video.publish")
	q.Set("disable_auto_auth", "1") // selalu tampilkan halaman izin supaya akunnya terlihat
	q.Set("state", state)
	if v := p.codeVerifier(state); v != "" {
		sum := sha256.Sum256([]byte(v))
		q.Set("code_challenge", hex.EncodeToString(sum[:])) // TikTok memakai hex, bukan base64url
		q.Set("code_challenge_method", "S256")
	}
	return "https://www.tiktok.com/v2/auth/authorize/?" + q.Encode(), nil
}

func (p *Provider) ExchangeCode(ctx context.Context, code, state string) ([]platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return nil, fmt.Errorf("TIKTOK_CLIENT_KEY / TIKTOK_CLIENT_SECRET belum dikonfigurasi")
	}

	form := url.Values{}
	form.Set("client_key", p.cfg.TikTokClientKey)
	form.Set("client_secret", p.cfg.TikTokSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", p.redirectURI())
	if v := p.codeVerifier(state); v != "" {
		form.Set("code_verifier", v)
	}

	var tokResp struct {
		OpenID       string `json:"open_id"`
		Scope        string `json:"scope"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL+"/oauth/token/", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := p.doJSON(req, &tokResp); err != nil {
		return nil, fmt.Errorf("tiktok exchange code gagal: %w", err)
	}
	if tokResp.Error != "" {
		return nil, fmt.Errorf("tiktok oauth error: %s (%s)", tokResp.Error, tokResp.ErrorDesc)
	}

	displayName := tokResp.OpenID
	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBaseURL+"/user/info/?fields=open_id,display_name", nil)
	if err == nil {
		userReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
		var userResp struct {
			Data struct {
				User struct {
					DisplayName string `json:"display_name"`
				} `json:"user"`
			} `json:"data"`
		}
		if err := p.doJSON(userReq, &userResp); err == nil {
			if userResp.Data.User.DisplayName != "" {
				displayName = userResp.Data.User.DisplayName
			}
		}
	}

	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 86400
	}

	return []platform.TokenBundle{{
		AccessToken:       tokResp.AccessToken,
		RefreshToken:      tokResp.RefreshToken,
		ExpiresAt:         time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
		ExternalAccountID: tokResp.OpenID,
		DisplayName:       displayName,
		Scopes:            tokResp.Scope,
	}}, nil
}

func (p *Provider) RefreshToken(ctx context.Context, _, currentRefreshToken string) (platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return platform.TokenBundle{}, fmt.Errorf("TIKTOK_CLIENT_KEY / TIKTOK_CLIENT_SECRET belum dikonfigurasi")
	}
	form := url.Values{}
	form.Set("client_key", p.cfg.TikTokClientKey)
	form.Set("client_secret", p.cfg.TikTokSecret)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", currentRefreshToken)

	var tokResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL+"/oauth/token/", strings.NewReader(form.Encode()))
	if err != nil {
		return platform.TokenBundle{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := p.doJSON(req, &tokResp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("refresh token TikTok gagal: %w", err)
	}
	if tokResp.Error != "" {
		return platform.TokenBundle{}, fmt.Errorf("tiktok refresh error: %s (%s)", tokResp.Error, tokResp.ErrorDesc)
	}
	refresh := tokResp.RefreshToken
	if refresh == "" {
		refresh = currentRefreshToken
	}
	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 86400
	}
	return platform.TokenBundle{
		AccessToken:  tokResp.AccessToken,
		RefreshToken: refresh,
		ExpiresAt:    time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// StartPublish mengunggah file lokal ke TikTok (FILE_UPLOAD) dengan default privacy SELF_ONLY sesuai guardrail audit.
func (p *Provider) StartPublish(ctx context.Context, req platform.PublishRequest) (platform.PublishResult, error) {
	f, err := os.Open(req.LocalPath)
	if err != nil {
		return platform.PublishResult{}, fmt.Errorf("buka file lokal TikTok: %w", err)
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return platform.PublishResult{}, err
	}
	size := stat.Size()
	chunkSize := min(size, maxChunk)
	if chunkSize == 0 {
		return platform.PublishResult{}, fmt.Errorf("file video kosong")
	}
	chunks := size / chunkSize // sisa pembagian ikut potongan terakhir

	var opts struct {
		PrivacyLevel   string `json:"privacy_level"`
		DisableDuet    bool   `json:"disable_duet"`
		DisableComment bool   `json:"disable_comment"`
		DisableStitch  bool   `json:"disable_stitch"`
	}
	_ = json.Unmarshal([]byte(req.OptionsJSON), &opts)
	if opts.PrivacyLevel == "" {
		opts.PrivacyLevel = "SELF_ONLY"
	}

	title := platform.ComposeCaption(req.Caption, req.Hashtags)
	if title == "" {
		title = req.Title
	}

	payload := map[string]any{
		"post_info": map[string]any{
			"title":           title,
			"privacy_level":   opts.PrivacyLevel,
			"disable_duet":    opts.DisableDuet,
			"disable_comment": opts.DisableComment,
			"disable_stitch":  opts.DisableStitch,
			// Wajib dikirim; zlftr belum punya pilihan untuk konten berbayar
			"brand_content_toggle": false,
			"brand_organic_toggle": false,
		},
		"source_info": map[string]any{
			"source":            "FILE_UPLOAD",
			"video_size":        size,
			"chunk_size":        chunkSize,
			"total_chunk_count": chunks,
		},
	}

	raw, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL+"/post/publish/video/init/", bytes.NewReader(raw))
	if err != nil {
		return platform.PublishResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+req.AccessToken)
	httpReq.Header.Set("Content-Type", "application/json; charset=UTF-8")

	var resp struct {
		Data struct {
			PublishID string `json:"publish_id"`
			UploadURL string `json:"upload_url"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := p.doJSON(httpReq, &resp); err != nil {
		return platform.PublishResult{}, fmt.Errorf("tiktok video init gagal: %w", err)
	}
	if resp.Error.Code != "" && resp.Error.Code != "ok" {
		return platform.PublishResult{}, fmt.Errorf("tiktok init error %s: %s", resp.Error.Code, resp.Error.Message)
	}
	if resp.Data.PublishID == "" || resp.Data.UploadURL == "" {
		return platform.PublishResult{}, fmt.Errorf("response TikTok tidak berisi publish_id dan upload_url")
	}
	for i := range chunks {
		first, last := i*chunkSize, (i+1)*chunkSize-1
		if i == chunks-1 {
			last = size - 1
		}
		if err := p.putChunk(ctx, resp.Data.UploadURL, io.NewSectionReader(f, first, last-first+1), first, last, size); err != nil {
			return platform.PublishResult{}, fmt.Errorf("upload ke TikTok gagal di potongan %d dari %d: %w", i+1, chunks, err)
		}
	}

	return platform.PublishResult{
		ContainerID:   resp.Data.PublishID,
		PendingPoll:   true,
		StatusMessage: fmt.Sprintf("Video terkirim ke TikTok, menunggu diproses (privacy: %s)", opts.PrivacyLevel),
	}, nil
}

func (p *Provider) PollStatus(ctx context.Context, req platform.PublishRequest, containerID string) (platform.PublishResult, error) {
	raw, _ := json.Marshal(map[string]string{"publish_id": containerID})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL+"/post/publish/status/fetch/", bytes.NewReader(raw))
	if err != nil {
		return platform.PublishResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+req.AccessToken)
	httpReq.Header.Set("Content-Type", "application/json; charset=UTF-8")

	var resp struct {
		Data struct {
			Status         string  `json:"status"`
			FailReason     string  `json:"fail_reason"`
			PubliclyPostID []int64 `json:"publicaly_available_post_id"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := p.doJSON(httpReq, &resp); err != nil {
		return platform.PublishResult{}, fmt.Errorf("cek status TikTok gagal: %w", err)
	}
	if resp.Error.Code != "" && resp.Error.Code != "ok" {
		return platform.PublishResult{}, fmt.Errorf("tiktok status error %s: %s", resp.Error.Code, resp.Error.Message)
	}

	switch strings.ToUpper(resp.Data.Status) {
	case "PUBLISH_COMPLETE", "SEND_TO_USER_INBOX":
		postID := containerID
		if len(resp.Data.PubliclyPostID) > 0 {
			postID = fmt.Sprintf("%d", resp.Data.PubliclyPostID[0])
		}
		return platform.PublishResult{
			ContainerID:   containerID,
			PostID:        postID,
			PendingPoll:   false,
			StatusMessage: fmt.Sprintf("TikTok selesai (%s)", resp.Data.Status),
		}, nil
	case "FAILED":
		return platform.PublishResult{}, fmt.Errorf("%w: TikTok: %s", platform.ErrRejected, resp.Data.FailReason)
	default:
		return platform.PublishResult{
			ContainerID:   containerID,
			PendingPoll:   true,
			StatusMessage: fmt.Sprintf("TikTok status: %s", resp.Data.Status),
		}, nil
	}
}

func (p *Provider) putChunk(ctx context.Context, uploadURL string, body io.Reader, first, last, size int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, body)
	if err != nil {
		return err
	}
	req.ContentLength = last - first + 1
	req.Header.Set("Content-Type", "video/mp4")
	req.Header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, size))
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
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
