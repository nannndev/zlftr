package instagram

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/username/zlftr/internal/platform"
)

var graphAnalyticsBaseURL = graphBaseURL

// FetchVideoMetrics mengambil statistik Reels/video dari Instagram Graph API Insights.
func (p *Provider) FetchVideoMetrics(ctx context.Context, accessToken, platformPostID string) (platform.VideoMetrics, error) {
	if strings.TrimSpace(platformPostID) == "" {
		return platform.VideoMetrics{}, fmt.Errorf("platformPostID Instagram kosong")
	}

	q := url.Values{}
	q.Set("metric", "plays,likes,comments,shares,saved")
	q.Set("access_token", accessToken)

	endpoint := fmt.Sprintf("%s/%s/insights?%s", strings.TrimRight(graphAnalyticsBaseURL, "/"), url.PathEscape(platformPostID), q.Encode())

	var resp struct {
		Data []struct {
			Name   string `json:"name"`
			Values []struct {
				Value int64 `json:"value"`
			} `json:"values"`
			TotalValue *struct {
				Value int64 `json:"value"`
			} `json:"total_value"`
		} `json:"data"`
	}
	if err := p.getJSON(ctx, endpoint, &resp); err != nil {
		return platform.VideoMetrics{}, fmt.Errorf("ambil insights Instagram gagal: %w", err)
	}

	var out platform.VideoMetrics
	for _, item := range resp.Data {
		var val int64
		if len(item.Values) > 0 {
			val = item.Values[0].Value
		} else if item.TotalValue != nil {
			val = item.TotalValue.Value
		}
		switch strings.ToLower(item.Name) {
		case "plays", "views", "ig_reels_aggregated_all_plays_count":
			out.Views = val
		case "likes":
			out.Likes = val
		case "comments":
			out.Comments = val
		case "shares":
			out.Shares = val
		case "saved":
			out.Saves = val
		}
	}
	return out, nil
}
