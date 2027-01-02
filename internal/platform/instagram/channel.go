package instagram

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/username/zlftr/internal/platform"
)

// FetchChannel mengambil angka akun dan video terbarunya.
// shortcut: hanya video dari 50 postingan terbaru, tambah paging kalau perlu riwayat lebih panjang.
func (p *Provider) FetchChannel(ctx context.Context, accessToken, externalAccountID string) (platform.Channel, error) {
	base := graphBaseURL + "/" + url.PathEscape(externalAccountID)
	auth := "&access_token=" + url.QueryEscape(accessToken)

	var user struct {
		Followers int64 `json:"followers_count"`
		Posts     int64 `json:"media_count"`
	}
	if err := p.getJSON(ctx, base+"?fields=followers_count,media_count"+auth, &user); err != nil {
		return platform.Channel{}, fmt.Errorf("ambil data akun Instagram gagal: %w", err)
	}

	var media struct {
		Data []struct {
			ID        string `json:"id"`
			Caption   string `json:"caption"`
			Type      string `json:"media_type"`
			Permalink string `json:"permalink"`
			Thumbnail string `json:"thumbnail_url"`
			Timestamp string `json:"timestamp"`
			Likes     int64  `json:"like_count"`
			Comments  int64  `json:"comments_count"`
			Insights  struct {
				Data []struct {
					Values []struct {
						Value int64 `json:"value"`
					} `json:"values"`
				} `json:"data"`
			} `json:"insights"`
		} `json:"data"`
	}
	list := base + "/media?limit=50&fields=id,caption,media_type,permalink,thumbnail_url,timestamp,like_count,comments_count"
	// Meta menolak seluruh daftar kalau satu postingan saja tidak punya insight, jadi ulangi tanpa jumlah tayangan
	if err := p.getJSON(ctx, list+",insights.metric(views)"+auth, &media); err != nil {
		if err := p.getJSON(ctx, list+auth, &media); err != nil {
			return platform.Channel{}, fmt.Errorf("ambil daftar video Instagram gagal: %w", err)
		}
	}

	ch := platform.Channel{Subscribers: &user.Followers, VideoCount: user.Posts, Videos: []platform.ChannelVideo{}}
	for _, m := range media.Data {
		if m.Type != "VIDEO" {
			continue
		}
		v := platform.ChannelVideo{
			ID: m.ID, Title: cmp.Or(m.Caption, "Tanpa judul"), URL: m.Permalink, Thumbnail: m.Thumbnail,
			PublishedAt: m.Timestamp, Privacy: "public", Likes: m.Likes, Comments: m.Comments,
		}
		// Meta menulis zona waktu sebagai +0000, yang tidak dibaca semua browser
		if t, err := time.Parse("2006-01-02T15:04:05-0700", m.Timestamp); err == nil {
			v.PublishedAt = t.UTC().Format(time.RFC3339)
		}
		if d := m.Insights.Data; len(d) > 0 && len(d[0].Values) > 0 {
			v.Views = &d[0].Values[0].Value
		}
		ch.Videos = append(ch.Videos, v)
	}
	return ch, nil
}
