package storage

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/username/zlftr/internal/config"
)

type R2Client struct {
	cfg    config.Config
	client *s3.Client
}

func NewR2Client(cfg config.Config) *R2Client {
	r := &R2Client{cfg: cfg}
	if !cfg.IsR2Configured() {
		return r
	}

	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.R2AccountID)
	awsCfg := aws.Config{
		Region: "auto",
		Credentials: credentials.NewStaticCredentialsProvider(
			cfg.R2AccessKeyID,
			cfg.R2SecretKey,
			"",
		),
	}
	r.client = s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	return r
}

func (c *R2Client) IsConfigured() bool {
	return c != nil && c.client != nil
}

// UploadStaging mengunggah video ke prefix staging/ di Cloudflare R2 dan mengembalikan public URL.
func (c *R2Client) UploadStaging(ctx context.Context, objectKey, localPath string) (string, error) {
	if !c.IsConfigured() {
		return "", fmt.Errorf("Cloudflare R2 belum dikonfigurasi di .env")
	}

	f, err := os.Open(localPath)
	if err != nil {
		return "", fmt.Errorf("buka file lokal untuk upload R2: %w", err)
	}
	defer f.Close()

	cleanKey := strings.TrimPrefix(path.Clean("/"+objectKey), "/")
	_, err = c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.cfg.R2BucketName),
		Key:         aws.String(cleanKey),
		Body:        f,
		ContentType: aws.String("video/mp4"),
	})
	if err != nil {
		return "", fmt.Errorf("upload ke R2 gagal: %w", err)
	}

	publicURL := fmt.Sprintf("%s/%s", strings.TrimRight(c.cfg.R2PublicBaseURL, "/"), cleanKey)
	return publicURL, nil
}

// DeleteStaging menghapus object staging di Cloudflare R2 setelah publikasi selesai.
func (c *R2Client) DeleteStaging(ctx context.Context, objectKey string) error {
	if !c.IsConfigured() || objectKey == "" {
		return nil
	}
	cleanKey := strings.TrimPrefix(path.Clean("/"+objectKey), "/")
	_, err := c.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.cfg.R2BucketName),
		Key:    aws.String(cleanKey),
	})
	if err != nil {
		return fmt.Errorf("hapus object R2 gagal: %w", err)
	}
	return nil
}
