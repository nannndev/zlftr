package config

import "os"

type Config struct {
	Port            string
	BaseURL         string
	DBPath          string
	TmpDir          string
	MasterKey       string
	R2AccountID     string
	R2AccessKeyID   string
	R2SecretKey     string
	R2BucketName    string
	R2PublicBaseURL string
	MetaAppID       string
	MetaAppSecret   string
	TikTokClientKey string
	TikTokSecret    string
	YouTubeClientID string
	YouTubeSecret   string
}

func Load() Config {
	return Config{
		Port:            envOr("ZLFTR_PORT", "8080"),
		BaseURL:         envOr("ZLFTR_BASE_URL", "http://localhost:8080"),
		DBPath:          envOr("ZLFTR_DB_PATH", "./data/zlftr.db"),
		TmpDir:          envOr("ZLFTR_TMP_DIR", "./tmp/zlftr"),
		MasterKey:       os.Getenv("ZLFTR_MASTER_KEY"),
		R2AccountID:     os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:   os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretKey:     os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2BucketName:    envOr("R2_BUCKET_NAME", "zlftr-staging"),
		R2PublicBaseURL: os.Getenv("R2_PUBLIC_BASE_URL"),
		MetaAppID:       os.Getenv("META_APP_ID"),
		MetaAppSecret:   os.Getenv("META_APP_SECRET"),
		TikTokClientKey: os.Getenv("TIKTOK_CLIENT_KEY"),
		TikTokSecret:    os.Getenv("TIKTOK_CLIENT_SECRET"),
		YouTubeClientID: os.Getenv("YOUTUBE_CLIENT_ID"),
		YouTubeSecret:   os.Getenv("YOUTUBE_CLIENT_SECRET"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
