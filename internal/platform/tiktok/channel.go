package tiktok

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/username/zlftr/internal/platform"
)

const (
	videoPageSize = 20 // batas TikTok per permintaan
	maxVideoPages = 3
)

// FetchChannel mengambil angka akun dan video publik terbarunya. TikTok tidak menyertakan video privat.
// shortcut: hanya 60 video terbaru, naikkan maxVideoPages kalau perlu riwayat lebih panjang.
func (p *Provider) FetchChannel(ctx context.Context, accessToken, _ string) (platform.Channel, error) {
	var user struct {
		User struct {
			Followers int64 `json:"follower_count"`
			Likes     int64 `json:"likes_count"`
			Videos    int64 `json:"video_count"`
		} `json:"user"`
	}
	if err := p.query(ctx, accessToken, http.MethodGet, "/user/info/?fields=follower_count,likes_count,video_count", nil, &user); err != nil {
		return platform.Channel{}, err
	}
	ch := platform.Channel{
		Subscribers: &user.User.Followers, Likes: &user.User.Likes, VideoCount: user.User.Videos,
		Videos: []platform.ChannelVideo{},
	}

	body := map[string]any{"max_count": videoPageSize}
	for range maxVideoPages {
		var page struct {
			Videos []struct {
				ID          string `json:"id"`
				Title       string `json:"title"`
				Description string `json:"video_description"`
				Cover       string `json:"cover_image_url"`
				URL         string `json:"share_url"`
				CreatedAt   int64  `json:"create_time"`
				Views       int64  `json:"view_count"`
				Likes       int64  `json:"like_count"`
				Comments    int64  `json:"comment_count"`
			} `json:"videos"`
			Cursor  int64 `json:"cursor"`
			HasMore bool  `json:"has_more"`
		}
		if err := p.query(ctx, accessToken, http.MethodPost, "/video/list/?fields=id,title,video_description,cover_image_url,share_url,create_time,view_count,like_count,comment_count", body, &page); err != nil {
			return platform.Channel{}, err
		}
		for _, v := range page.Videos {
			ch.Videos = append(ch.Videos, platform.ChannelVideo{
				ID: v.ID, Title: cmp.Or(v.Title, v.Description, "Tanpa judul"), URL: v.URL, Thumbnail: v.Cover,
				PublishedAt: time.Unix(v.CreatedAt, 0).UTC().Format(time.RFC3339), Privacy: "public",
				Views: &v.Views, Likes: v.Likes, Comments: v.Comments,
			})
		}
		if !page.HasMore {
			break
		}
		body["cursor"] = page.Cursor
	}
	return ch, nil
}

func (p *Provider) query(ctx context.Context, accessToken, method, path string, body, data any) error {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, method, apiBaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	resp := struct {
		Data  any `json:"data"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{Data: data}
	err = p.doJSON(req, &resp)
	if err == nil && resp.Error.Code != "" && resp.Error.Code != "ok" {
		err = fmt.Errorf("%s: %s", resp.Error.Code, resp.Error.Message)
	}
	if err != nil && strings.Contains(err.Error(), "scope_not_authorized") {
		return fmt.Errorf("Izin membaca video belum diberikan. Buka halaman Akun, klik Tambah akun di TikTok, lalu hubungkan lagi akun ini")
	}
	if err != nil {
		return fmt.Errorf("ambil data akun TikTok gagal: %w", err)
	}
	return nil
}
