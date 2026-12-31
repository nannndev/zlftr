package platform

import "context"

type PublishRequest struct {
	JobID       string
	Title       string
	Caption     string
	Hashtags    string
	VideoURL    string
	LocalPath   string
	AccessToken string
	OptionsJSON string
}

type PublishResult struct {
	ContainerID string
	PostID      string
	Permalink   string
	PendingPoll bool
}

type Provider interface {
	Name() string
	StartPublish(ctx context.Context, req PublishRequest) (PublishResult, error)
	PollStatus(ctx context.Context, accessToken, containerID string) (PublishResult, error)
}
