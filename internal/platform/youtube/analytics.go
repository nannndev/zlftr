package youtube

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/username/zlftr/internal/platform"
)

var youtubeAnalyticsBaseURL = "https://www.googleapis.com/youtube/v3"

// FetchVideoMetrics mengambil statistik video dari YouTube Data API v3 (/youtube/v3/videos?part=statistics).
func (p *Provider) FetchVideoMetrics(ctx context.Context, accessToken, platformPostID string) (platform.VideoMetrics, error) {
	if strings.TrimSpace(platformPostID) == "" {
		return platform.VideoMetrics{}, fmt.Errorf("platformPostID YouTube kosong")
	}

	q := url.Values{}
	q.Set("part", "statistics")
	q.Set("id", platformPostID)

	endpoint := strings.TrimRight(youtubeAnalyticsBaseURL, "/") + "/videos?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return platform.VideoMetrics{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	var resp struct {
		Items []struct {
			ID         string `json:"id"`
			Statistics struct {
				ViewCount     string `json:"viewCount"`
				LikeCount     string `json:"likeCount"`
				CommentCount  string `json:"commentCount"`
				FavoriteCount string `json:"favoriteCount"`
			} `json:"statistics"`
		} `json:"items"`
	}
	if err := p.doJSON(req, &resp); err != nil {
		return platform.VideoMetrics{}, fmt.Errorf("ambil statistik YouTube gagal: %w", err)
	}
	if len(resp.Items) == 0 {
		return platform.VideoMetrics{}, fmt.Errorf("video YouTube %s tidak ditemukan", platformPostID)
	}

	st := resp.Items[0].Statistics
	parseCount := func(raw string) int64 {
		n, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		return n
	}

	return platform.VideoMetrics{
		Views:    parseCount(st.ViewCount),
		Likes:    parseCount(st.LikeCount),
		Comments: parseCount(st.CommentCount),
		Saves:    parseCount(st.FavoriteCount),
	}, nil
}
