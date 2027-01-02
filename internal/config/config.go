package config

import (
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port             string
	BaseURL          string
	DBPath           string
	TmpDir           string
	MasterKey        string
	Password         string
	APIToken         string
	MaxUploadMB      int64
	R2AccountID      string
	R2AccessKeyID    string
	R2SecretKey      string
	R2BucketName     string
	R2PublicBaseURL  string
	MetaAppID        string
	MetaAppSecret    string
	TikTokClientKey  string
	TikTokSecret     string
	YouTubeClientID  string
	YouTubeSecret    string
	TelegramBotToken string
	TelegramChatID   string
	WebhookURL       string
}

func Load() Config {
	_ = godotenv.Load()

	maxMB := int64(512)
	if v := os.Getenv("ZLFTR_MAX_UPLOAD_MB"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			maxMB = parsed
		}
	}

	return Config{
		Port:             envOr("ZLFTR_PORT", "8080"),
		BaseURL:          strings.TrimRight(envOr("ZLFTR_BASE_URL", "http://localhost:8080"), "/"),
		DBPath:           envOr("ZLFTR_DB_PATH", "./data/zlftr.db"),
		TmpDir:           envOr("ZLFTR_TMP_DIR", "./tmp/zlftr"),
		MasterKey:        os.Getenv("ZLFTR_MASTER_KEY"),
		Password:         os.Getenv("ZLFTR_PASSWORD"),
		APIToken:         os.Getenv("ZLFTR_API_TOKEN"),
		MaxUploadMB:      maxMB,
		R2AccountID:      os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:    os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretKey:      os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2BucketName:     envOr("R2_BUCKET_NAME", "zlftr-staging"),
		R2PublicBaseURL:  strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/"),
		MetaAppID:        os.Getenv("META_APP_ID"),
		MetaAppSecret:    os.Getenv("META_APP_SECRET"),
		TikTokClientKey:  os.Getenv("TIKTOK_CLIENT_KEY"),
		TikTokSecret:     os.Getenv("TIKTOK_CLIENT_SECRET"),
		YouTubeClientID:  os.Getenv("YOUTUBE_CLIENT_ID"),
		YouTubeSecret:    os.Getenv("YOUTUBE_CLIENT_SECRET"),
		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramChatID:   os.Getenv("TELEGRAM_CHAT_ID"),
		WebhookURL:       os.Getenv("WEBHOOK_URL"),
	}
}

func (c Config) AuthEnabled() bool {
	return c.Password != "" || c.APIToken != ""
}

// ValidateAuth menolak rahasia yang terlalu pendek untuk ditaruh di internet.
func (c Config) ValidateAuth() error {
	if c.Password != "" && len(c.Password) < 10 {
		return errors.New("ZLFTR_PASSWORD minimal 10 karakter")
	}
	if c.APIToken != "" && len(c.APIToken) < 32 {
		return errors.New("ZLFTR_API_TOKEN minimal 32 karakter, buat dengan: openssl rand -hex 32")
	}
	return nil
}

func (c Config) IsR2Configured() bool {
	return c.R2AccountID != "" &&
		c.R2AccessKeyID != "" &&
		c.R2SecretKey != "" &&
		c.R2BucketName != "" &&
		c.R2PublicBaseURL != ""
}

func (c Config) IsInstagramConfigured() bool {
	return c.MetaAppID != "" && c.MetaAppSecret != ""
}

func (c Config) IsTikTokConfigured() bool {
	return c.TikTokClientKey != "" && c.TikTokSecret != ""
}

func (c Config) IsYouTubeConfigured() bool {
	return c.YouTubeClientID != "" && c.YouTubeSecret != ""
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
