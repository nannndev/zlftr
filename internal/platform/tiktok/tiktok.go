package tiktok

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/platform"
)

const apiBaseURL = "https://open.tiktokapis.com/v2"

type Provider struct {
	cfg        config.Config
	httpClient *http.Client
}

func New(cfg config.Config) *Provider {
	return &Provider{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *Provider) Name() string       { return "tiktok" }
func (p *Provider) IsConfigured() bool { return p.cfg.IsTikTokConfigured() }

func (p *Provider) redirectURI() string {
	return p.cfg.BaseURL + "/api/oauth/tiktok/callback"
}

func (p *Provider) AuthURL(state string) (string, error) {
	if !p.IsConfigured() {
		return "", fmt.Errorf("TIKTOK_CLIENT_KEY / TIKTOK_CLIENT_SECRET belum dikonfigurasi")
	}
	q := url.Values{}
	q.Set("client_key", p.cfg.TikTokClientKey)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("response_type", "code")
	q.Set("scope", "user.info.basic,video.publish,video.upload")
	q.Set("state", state)
	return "https://www.tiktok.com/v2/auth/authorize/?" + q.Encode(), nil
}

func (p *Provider) ExchangeCode(ctx context.Context, code string) (platform.TokenBundle, error) {
	if !p.IsConfigured() {
		return platform.TokenBundle{}, fmt.Errorf("TIKTOK_CLIENT_KEY / TIKTOK_CLIENT_SECRET belum dikonfigurasi")
	}

	form := url.Values{}
	form.Set("client_key", p.cfg.TikTokClientKey)
	form.Set("client_secret", p.cfg.TikTokSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", p.redirectURI())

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
		return platform.TokenBundle{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := p.doJSON(req, &tokResp); err != nil {
		return platform.TokenBundle{}, fmt.Errorf("tiktok exchange code gagal: %w", err)
	}
	if tokResp.Error != "" {
		return platform.TokenBundle{}, fmt.Errorf("tiktok oauth error: %s (%s)", tokResp.Error, tokResp.ErrorDesc)
	}

	displayName := tokResp.OpenID
	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBaseURL+"/user/info/?fields=open_id,display_name,username", nil)
	if err == nil {
		userReq.Header.Set("Authorization", "Bearer "+tokResp.AccessToken)
		var userResp struct {
			Data struct {
				User struct {
					DisplayName string `json:"display_name"`
					Username    string `json:"username"`
				} `json:"user"`
			} `json:"data"`
		}
		if err := p.doJSON(userReq, &userResp); err == nil {
			if userResp.Data.User.Username != "" {
				displayName = "@" + userResp.Data.User.Username
			} else if userResp.Data.User.DisplayName != "" {
				displayName = userResp.Data.User.DisplayName
			}
		}
	}

	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 86400
	}

	return platform.TokenBundle{
		AccessToken:       tokResp.AccessToken,
		RefreshToken:      tokResp.RefreshToken,
		ExpiresAt:         time.Now().UTC().Add(time.Duration(expiresIn) * time.Second),
		ExternalAccountID: tokResp.OpenID,
		DisplayName:       displayName,
		Scopes:            tokResp.Scope,
	}, nil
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

// StartPublish memicu TikTok PULL_FROM_URL dengan default privacy SELF_ONLY sesuai guardrail audit.
func (p *Provider) StartPublish(ctx context.Context, req platform.PublishRequest) (platform.PublishResult, error) {
	if req.VideoURL == "" {
		return platform.PublishResult{}, fmt.Errorf("TikTok PULL_FROM_URL membutuhkan R2 public video URL")
	}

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
		},
		"source_info": map[string]any{
			"source":    "PULL_FROM_URL",
			"video_url": req.VideoURL,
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
	if resp.Data.PublishID == "" {
		return platform.PublishResult{}, fmt.Errorf("response TikTok tidak berisi publish_id")
	}

	return platform.PublishResult{
		ContainerID:   resp.Data.PublishID,
		PendingPoll:   true,
		StatusMessage: fmt.Sprintf("TikTok PULL_FROM_URL dimulai (privacy: %s)", opts.PrivacyLevel),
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
			Status           string `json:"status"`
			FailReason       string `json:"fail_reason"`
			PubliclyPostID   []int64 `json:"publicaly_available_post_id"`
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
		return platform.PublishResult{}, fmt.Errorf("TikTok publish gagal: %s", resp.Data.FailReason)
	default:
		return platform.PublishResult{
			ContainerID:   containerID,
			PendingPoll:   true,
			StatusMessage: fmt.Sprintf("TikTok status: %s", resp.Data.Status),
		}, nil
	}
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
