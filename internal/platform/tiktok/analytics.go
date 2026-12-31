package tiktok

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/username/zlftr/internal/platform"
)

var tiktokAnalyticsBaseURL = apiBaseURL

// FetchVideoMetrics mengambil statistik video dari TikTok Video Query API (/v2/video/query/).
func (p *Provider) FetchVideoMetrics(ctx context.Context, accessToken, platformPostID string) (platform.VideoMetrics, error) {
	if strings.TrimSpace(platformPostID) == "" {
		return platform.VideoMetrics{}, fmt.Errorf("platformPostID TikTok kosong")
	}

	payload := map[string]any{
		"filters": map[string]any{
			"video_ids": []string{platformPostID},
		},
	}
	raw, _ := json.Marshal(payload)

	endpoint := strings.TrimRight(tiktokAnalyticsBaseURL, "/") + "/video/query/?fields=id,view_count,like_count,comment_count,share_count"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return platform.VideoMetrics{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+accessToken)
	httpReq.Header.Set("Content-Type", "application/json; charset=UTF-8")

	var resp struct {
		Data struct {
			Videos []struct {
				ID           string `json:"id"`
				ViewCount    int64  `json:"view_count"`
				LikeCount    int64  `json:"like_count"`
				CommentCount int64  `json:"comment_count"`
				ShareCount   int64  `json:"share_count"`
			} `json:"videos"`
		} `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := p.doJSON(httpReq, &resp); err != nil {
		return platform.VideoMetrics{}, fmt.Errorf("ambil metrik TikTok gagal: %w", err)
	}
	if resp.Error.Code != "" && resp.Error.Code != "ok" {
		return platform.VideoMetrics{}, fmt.Errorf("tiktok video query error %s: %s", resp.Error.Code, resp.Error.Message)
	}
	if len(resp.Data.Videos) == 0 {
		return platform.VideoMetrics{}, fmt.Errorf("video TikTok %s tidak ditemukan", platformPostID)
	}

	v := resp.Data.Videos[0]
	return platform.VideoMetrics{
		Views:    v.ViewCount,
		Likes:    v.LikeCount,
		Comments: v.CommentCount,
		Shares:   v.ShareCount,
	}, nil
}
