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

// FetchChannel mengambil angka channel dan 50 video terbarunya, termasuk yang tidak diunggah lewat zlftr.
// shortcut: hanya 50 video terbaru (satu halaman API), tambah pageToken kalau perlu riwayat lengkap.
func (p *Provider) FetchChannel(ctx context.Context, accessToken, _ string) (platform.Channel, error) {
	get := func(path string, q url.Values, out any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, youtubeAnalyticsBaseURL+path+"?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		return p.doJSON(req, out)
	}

	// YouTube mengirim semua angka sebagai string
	var chResp struct {
		Items []struct {
			Statistics struct {
				Views             int64 `json:"viewCount,string"`
				Subscribers       int64 `json:"subscriberCount,string"`
				Videos            int64 `json:"videoCount,string"`
				HiddenSubscribers bool  `json:"hiddenSubscriberCount"`
			} `json:"statistics"`
			ContentDetails struct {
				RelatedPlaylists struct {
					Uploads string `json:"uploads"`
				} `json:"relatedPlaylists"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	if err := get("/channels", url.Values{"part": {"statistics,contentDetails"}, "mine": {"true"}}, &chResp); err != nil {
		return platform.Channel{}, fmt.Errorf("ambil channel YouTube gagal: %w", err)
	}
	if len(chResp.Items) == 0 {
		return platform.Channel{}, fmt.Errorf("channel YouTube tidak ditemukan")
	}
	st := chResp.Items[0].Statistics
	ch := platform.Channel{Views: &st.Views, VideoCount: st.Videos, Videos: []platform.ChannelVideo{}}
	if !st.HiddenSubscribers {
		ch.Subscribers = &st.Subscribers
	}

	var list struct {
		Items []struct {
			ContentDetails struct {
				VideoID string `json:"videoId"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	uploads := chResp.Items[0].ContentDetails.RelatedPlaylists.Uploads
	err := get("/playlistItems", url.Values{"part": {"contentDetails"}, "playlistId": {uploads}, "maxResults": {"50"}}, &list)
	// Channel yang belum pernah mengunggah menjawab 404 untuk playlist ini
	if uploads == "" || (err != nil && strings.Contains(err.Error(), "HTTP 404")) || (err == nil && len(list.Items) == 0) {
		return ch, nil
	}
	if err != nil {
		return platform.Channel{}, fmt.Errorf("ambil daftar video YouTube gagal: %w", err)
	}

	ids := make([]string, len(list.Items))
	for i, it := range list.Items {
		ids[i] = it.ContentDetails.VideoID
	}
	var vids struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title       string `json:"title"`
				PublishedAt string `json:"publishedAt"`
				Thumbnails  struct {
					Medium struct {
						URL string `json:"url"`
					} `json:"medium"`
				} `json:"thumbnails"`
			} `json:"snippet"`
			Status struct {
				Privacy string `json:"privacyStatus"`
			} `json:"status"`
			Statistics struct {
				Views    string `json:"viewCount"`
				Likes    string `json:"likeCount"`
				Comments string `json:"commentCount"`
			} `json:"statistics"`
		} `json:"items"`
	}
	if err := get("/videos", url.Values{"part": {"snippet,status,statistics"}, "id": {strings.Join(ids, ",")}, "maxResults": {"50"}}, &vids); err != nil {
		return platform.Channel{}, fmt.Errorf("ambil statistik video YouTube gagal: %w", err)
	}
	// Angka bisa tidak dikirim, misalnya saat komentar dimatikan
	count := func(raw string) int64 {
		n, _ := strconv.ParseInt(raw, 10, 64)
		return n
	}
	for _, v := range vids.Items {
		views := count(v.Statistics.Views)
		ch.Videos = append(ch.Videos, platform.ChannelVideo{
			ID: v.ID, Title: v.Snippet.Title, URL: "https://www.youtube.com/watch?v=" + v.ID,
			Thumbnail: v.Snippet.Thumbnails.Medium.URL, PublishedAt: v.Snippet.PublishedAt, Privacy: v.Status.Privacy,
			Views: &views, Likes: count(v.Statistics.Likes), Comments: count(v.Statistics.Comments),
		})
	}
	return ch, nil
}
