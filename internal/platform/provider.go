package platform

import (
	"context"
	"strings"
	"time"
)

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
	ExchangeCode(ctx context.Context, code string) (TokenBundle, error)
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
