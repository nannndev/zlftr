package storage

import (
	"context"
	"fmt"
	"path"

	"github.com/username/zlftr/internal/config"
)

type R2Client struct {
	cfg config.Config
}

func NewR2Client(cfg config.Config) *R2Client {
	return &R2Client{cfg: cfg}
}

// UploadStaging mengunggah video ke prefix staging/ di Cloudflare R2.
// Pasang github.com/aws/aws-sdk-go-v2/service/s3 saat kredensial R2 sudah siap.
func (c *R2Client) UploadStaging(_ context.Context, objectKey, _ string) (string, error) {
	if c.cfg.R2PublicBaseURL == "" {
		return "", fmt.Errorf("R2_PUBLIC_BASE_URL belum diisi di .env")
	}
	publicURL := fmt.Sprintf("%s/%s", c.cfg.R2PublicBaseURL, path.Clean(objectKey))
	return publicURL, nil
}

func (c *R2Client) DeleteStaging(_ context.Context, _ string) error {
	return nil
}
