package platform

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
)

type VideoMetrics struct {
	Views    int64
	Likes    int64
	Comments int64
	Shares   int64
	Saves    int64
}

// MetricsProvider adalah antarmuka opsional untuk mengambil metrik performa video dari platform.
type MetricsProvider interface {
	FetchVideoMetrics(ctx context.Context, accessToken, platformPostID string) (VideoMetrics, error)
}

// ChannelProvider dipenuhi platform yang isi channel-nya bisa dibaca dengan izin login yang ada.
type ChannelProvider interface {
	FetchChannel(ctx context.Context, accessToken, externalAccountID string) (Channel, error)
}

type Channel struct {
	Subscribers *int64         `json:"subscribers,omitempty"` // nil kalau disembunyikan pemiliknya
	Views       *int64         `json:"views,omitempty"`       // hanya ada di YouTube
	Likes       *int64         `json:"likes,omitempty"`       // hanya ada di TikTok
	VideoCount  int64          `json:"video_count"`
	Videos      []ChannelVideo `json:"videos"`
}

type ChannelVideo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Thumbnail   string `json:"thumbnail"`
	PublishedAt string `json:"published_at"`
	Privacy     string `json:"privacy"`
	Views       *int64 `json:"views,omitempty"` // nil kalau platform tidak memberikannya
	Likes       int64  `json:"likes"`
	Comments    int64  `json:"comments"`
}

// ComputeEngagementRate menghitung persentase engagement (likes+comments+shares+saves)/views*100.
func ComputeEngagementRate(m VideoMetrics) float64 {
	if m.Views <= 0 {
		return 0
	}
	rate := float64(m.Likes+m.Comments+m.Shares+m.Saves) / float64(m.Views) * 100.0
	return math.Round(rate*100) / 100
}

type PublishRequest struct {
	JobID             string
	ExternalAccountID string
	Title             string
	Caption           string
	Hashtags          string
	VideoURL          string
	LocalPath         string
	AccessToken       string
	OptionsJSON       string
}

// ErrRejected menandai kiriman yang ditolak final oleh platform: percobaan berikutnya harus mengirim ulang, bukan mengecek container lama.
var ErrRejected = errors.New("ditolak platform")

type PublishResult struct {
	ContainerID   string
	PostID        string
	Permalink     string
	PendingPoll   bool
	StatusMessage string
}

type TokenBundle struct {
	AccessToken       string
	RefreshToken      string
	ExpiresAt         time.Time
	ExternalAccountID string
	DisplayName       string
	Scopes            string
}

type Provider interface {
	Name() string
	IsConfigured() bool
	AuthURL(state string) (string, error)
	// ExchangeCode mengembalikan semua akun yang diizinkan dalam satu login, minimal satu.
	// state adalah nilai yang sama dengan yang diberikan ke AuthURL.
	ExchangeCode(ctx context.Context, code, state string) ([]TokenBundle, error)
	RefreshToken(ctx context.Context, currentAccessToken, currentRefreshToken string) (TokenBundle, error)
	StartPublish(ctx context.Context, req PublishRequest) (PublishResult, error)
	PollStatus(ctx context.Context, req PublishRequest, containerID string) (PublishResult, error)
}

type Registry struct {
	providers map[string]Provider
}

func NewRegistry(list ...Provider) *Registry {
	m := make(map[string]Provider, len(list))
	for _, p := range list {
		m[p.Name()] = p
	}
	return &Registry{providers: m}
}

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.providers[strings.ToLower(name)]
	return p, ok
}

func (r *Registry) ConfiguredMap() map[string]bool {
	out := make(map[string]bool, len(r.providers))
	for name, p := range r.providers {
		out[name] = p.IsConfigured()
	}
	return out
}

// ComposeCaption menggabungkan caption dan hashtags secara rapi.
func ComposeCaption(caption, hashtags string) string {
	c := strings.TrimSpace(caption)
	h := strings.TrimSpace(hashtags)
	if c == "" {
		return h
	}
	if h == "" {
		return c
	}
	return c + "\n\n" + h
}
