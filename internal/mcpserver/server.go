// Package mcpserver membuka seluruh fungsi zlftr sebagai tool MCP (stdio) untuk AI agent.
// Setiap tool memanggil REST API daemon yang sedang berjalan, sehingga validasi dan event SSE tetap satu jalur.
package mcpserver

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = `zlftr publishes short vertical videos to Instagram Reels, TikTok and YouTube Shorts.

Typical flow: get_status -> list_accounts -> upload_video -> create_post -> list_posts (with post_id) to follow each platform job.
- If get_status lists other_agents, someone else is using zlftr right now. Tell the user, and check list_posts before you create, change or delete anything.
- A post can be created right after upload; its jobs wait until the video status is "ready". If the video becomes "failed", read error_message, then retranscode_video or upload again.
- Publishing is public and cannot be undone from here. Confirm title, caption, accounts and time with the user before create_post with publish_now, publish_post_now, or any delete.
- Files are removed once every job is published, or 7 days after a job failed (video status "cleaned"). Until then use retry_job on the failed job; a cleaned video cannot be published again, upload it again instead.
- Times must be RFC 3339 with an offset, e.g. 2027-01-15T19:00:00+07:00. Times returned by zlftr are UTC.`

type none struct{}

type idArg struct {
	ID string `json:"id" jsonschema:"the id of the item"`
}

type platformArg struct {
	Platform string `json:"platform" jsonschema:"instagram, tiktok or youtube"`
}

type uploadArgs struct {
	Path string `json:"path" jsonschema:"absolute path of a video file on the machine running this MCP server (.mp4 .mov .m4v .webm .mkv)"`
}

type listVideosArgs struct {
	Status string `json:"status,omitempty" jsonschema:"uploaded, transcoding, staging, ready, failed or cleaned"`
	Query  string `json:"query,omitempty" jsonschema:"text to find in the filename"`
}

type deleteVideoArgs struct {
	ID    string `json:"id" jsonschema:"video id"`
	Force bool   `json:"force,omitempty" jsonschema:"also delete every post that uses this video; without it a video in use is refused"`
}

type listPostsArgs struct {
	PostID string `json:"post_id,omitempty" jsonschema:"return only this post"`
	Status string `json:"status,omitempty" jsonschema:"draft, scheduled, processing, partial, published or failed"`
}

type options struct {
	PrivacyLevel   string `json:"privacy_level,omitempty" jsonschema:"TikTok only: SELF_ONLY (default), MUTUAL_FOLLOW_FRIENDS or PUBLIC_TO_EVERYONE. Unaudited TikTok apps may only use SELF_ONLY"`
	DisableDuet    bool   `json:"disable_duet,omitempty" jsonschema:"TikTok only"`
	DisableComment bool   `json:"disable_comment,omitempty" jsonschema:"TikTok only"`
	DisableStitch  bool   `json:"disable_stitch,omitempty" jsonschema:"TikTok only"`
	PrivacyStatus  string `json:"privacy_status,omitempty" jsonschema:"YouTube only: public (default), unlisted or private"`
	CategoryID     string `json:"category_id,omitempty" jsonschema:"YouTube only: numeric category id, default 22"`
	ShareToFeed    *bool  `json:"share_to_feed,omitempty" jsonschema:"Instagram only: also show the Reel in the feed, default true"`
}

type target struct {
	AccountID string   `json:"account_id" jsonschema:"account id from list_accounts"`
	Options   *options `json:"options,omitempty" jsonschema:"platform-specific settings"`
}

type createPostArgs struct {
	VideoID     string     `json:"video_id" jsonschema:"video id from upload_video or list_videos"`
	Title       string     `json:"title" jsonschema:"YouTube title and internal name"`
	Caption     string     `json:"caption,omitempty"`
	Hashtags    string     `json:"hashtags,omitempty" jsonschema:"space separated, e.g. #kopi #v60"`
	Targets     []target   `json:"targets" jsonschema:"accounts to publish to, at least one"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty" jsonschema:"future RFC 3339 time with offset; required unless publish_now is true"`
	PublishNow  bool       `json:"publish_now,omitempty" jsonschema:"publish as soon as the video is ready"`
}

type updatePostArgs struct {
	ID          string     `json:"id" jsonschema:"post id"`
	Title       *string    `json:"title,omitempty"`
	Caption     *string    `json:"caption,omitempty"`
	Hashtags    *string    `json:"hashtags,omitempty"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty" jsonschema:"future RFC 3339 time with offset"`
}

type publishNowArgs struct {
	ID      string   `json:"id" jsonschema:"post id"`
	Targets []target `json:"targets,omitempty" jsonschema:"extra accounts to add, or new options for accounts not yet published"`
}

type analyticsArgs struct {
	Platform string `json:"platform,omitempty" jsonschema:"instagram, tiktok or youtube; omit for all"`
	Days     int    `json:"days,omitempty" jsonschema:"window in days, 1-365, default 30"`
}

type client struct{ base, token, session string }

// caller menandai permintaan HTTP dengan agent dan tool asalnya, supaya dashboard bisa menampilkannya.
type caller struct{ agent, tool string }

type callerKey struct{}

// New membuat MCP server yang meneruskan tool call ke daemon zlftr di baseURL.
func New(baseURL, token string) *mcp.Server {
	c := client{base: baseURL, token: token, session: rand.Text()}
	s := mcp.NewServer(&mcp.Implementation{Name: "zlftr", Version: "0.1.0"}, &mcp.ServerOptions{Instructions: instructions})

	yes, no := true, false
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}
	write := &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no}
	publish := &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &yes}
	remote := &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &yes}
	destroy := &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no}

	add(s, "get_status", "Server time, FFmpeg and R2 availability, which platforms have OAuth credentials, and other agents using zlftr right now.", read,
		c.status)

	add(s, "list_accounts", "Connected accounts with status and token expiry.", read,
		func(ctx context.Context, _ none) (any, error) { return c.call(ctx, "GET", "/api/accounts", nil) })
	add(s, "connect_account", "Get a login URL, valid 10 minutes, that the user must open in a browser to connect an account.", remote,
		func(ctx context.Context, a platformArg) (any, error) {
			return c.call(ctx, "GET", "/api/oauth/"+url.PathEscape(a.Platform)+"/start?format=json", nil)
		})
	add(s, "refresh_account", "Renew an account's OAuth token.", remote,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "POST", "/api/accounts/"+url.PathEscape(a.ID)+"/refresh", nil)
		})
	add(s, "disconnect_account", "Disconnect an account. Also deletes its publish jobs, logs and metrics.", destroy,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "DELETE", "/api/accounts/"+url.PathEscape(a.ID), nil)
		})

	add(s, "upload_video", "Upload a local video file. Processing to 9:16 H.264 starts automatically; follow it with get_video.", write,
		func(ctx context.Context, a uploadArgs) (any, error) { return c.upload(ctx, a.Path) })
	add(s, "list_videos", "Videos in the library, newest first, with processing status and post counts.", read,
		func(ctx context.Context, a listVideosArgs) (any, error) {
			return c.call(ctx, "GET", "/api/media?"+url.Values{"status": {a.Status}, "q": {a.Query}}.Encode(), nil)
		})
	add(s, "get_video", "One video's processing status, size, duration and error.", read,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "GET", "/api/media/"+url.PathEscape(a.ID), nil)
		})
	add(s, "retranscode_video", "Process a failed video again.", write,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "POST", "/api/media/"+url.PathEscape(a.ID)+"/retranscode", nil)
		})
	add(s, "delete_video", "Permanently delete a video and its files. Does not remove anything already published.", destroy,
		func(ctx context.Context, a deleteVideoArgs) (any, error) {
			return c.call(ctx, "DELETE", "/api/media/"+url.PathEscape(a.ID)+"?force="+strconv.FormatBool(a.Force), nil)
		})

	add(s, "list_posts", "Latest 100 posts with the publish job, link and last error for each account.", read, c.listPosts)
	add(s, "create_post", "Schedule or publish a video to one or more accounts.", publish, c.createPost)
	add(s, "update_post", "Change a post's text or time. Accounts that already published keep the old text.", publish, c.updatePost)
	add(s, "publish_post_now", "Publish a scheduled post immediately, or rerun all its failed jobs.", publish,
		func(ctx context.Context, a publishNowArgs) (any, error) {
			return c.call(ctx, "POST", "/api/posts/"+url.PathEscape(a.ID)+"/deploy", map[string]any{"targets": a.Targets})
		})
	add(s, "delete_post", "Delete a post and cancel its unpublished jobs. Videos already live on a platform stay there.", destroy,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "DELETE", "/api/posts/"+url.PathEscape(a.ID), nil)
		})
	add(s, "retry_job", "Retry one failed publish job. Scheduled and published jobs are refused.", publish,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "POST", "/api/jobs/"+url.PathEscape(a.ID)+"/retry", nil)
		})
	add(s, "get_job_logs", "Latest 100 log lines of one publish job, newest first.", read,
		func(ctx context.Context, a idArg) (any, error) {
			return c.call(ctx, "GET", "/api/jobs/"+url.PathEscape(a.ID)+"/logs", nil)
		})

	add(s, "get_analytics", "Totals, per-platform and daily metrics, and top videos.", read,
		func(ctx context.Context, a analyticsArgs) (any, error) {
			q := url.Values{"platform": {a.Platform}}
			if a.Days != 0 {
				q.Set("days", strconv.Itoa(a.Days))
			}
			return c.call(ctx, "GET", "/api/analytics/overview?"+q.Encode(), nil)
		})
	add(s, "sync_analytics", "Fetch fresh metrics from every platform.", remote,
		func(ctx context.Context, _ none) (any, error) { return c.call(ctx, "POST", "/api/analytics/sync", nil) })

	return s
}

func add[In any](s *mcp.Server, name, desc string, ann *mcp.ToolAnnotations, fn func(context.Context, In) (any, error)) {
	mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc, Annotations: ann},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			who := caller{tool: name}
			if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
				who.agent = cmp.Or(p.ClientInfo.Title, p.ClientInfo.Name)
			}
			out, err := fn(context.WithValue(ctx, callerKey{}, who), in)
			return nil, out, err
		})
}

func (c client) status(ctx context.Context, _ none) (any, error) {
	raw, err := c.call(ctx, "GET", "/api/health", nil)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if raw, err = c.call(ctx, "GET", "/api/agents", nil); err != nil {
		return nil, err
	}
	var others struct {
		Agents []any `json:"agents"`
	}
	if err := json.Unmarshal(raw, &others); err != nil {
		return nil, err
	}
	out["other_agents"] = others.Agents
	return out, nil
}

func (c client) listPosts(ctx context.Context, a listPostsArgs) (any, error) {
	raw, err := c.call(ctx, "GET", "/api/posts", nil)
	if err != nil {
		return nil, err
	}
	var body struct {
		Posts []map[string]any `json:"posts"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	posts := make([]map[string]any, 0, len(body.Posts))
	for _, p := range body.Posts {
		if (a.PostID == "" || p["id"] == a.PostID) && (a.Status == "" || p["status"] == a.Status) {
			posts = append(posts, p)
		}
	}
	return map[string]any{"posts": posts}, nil
}

func (c client) createPost(ctx context.Context, a createPostArgs) (any, error) {
	if a.PublishNow == (a.ScheduledAt != nil) {
		return nil, errors.New("set either scheduled_at or publish_now")
	}
	at := time.Now()
	if a.ScheduledAt != nil {
		if err := requireFuture(*a.ScheduledAt); err != nil {
			return nil, err
		}
		at = *a.ScheduledAt
	}
	return c.call(ctx, "POST", "/api/posts", map[string]any{
		"media_asset_id": a.VideoID,
		"title":          a.Title,
		"caption":        a.Caption,
		"hashtags":       a.Hashtags,
		"scheduled_at":   at.Format(time.RFC3339),
		"targets":        a.Targets,
	})
}

func (c client) updatePost(ctx context.Context, a updatePostArgs) (any, error) {
	if a.ScheduledAt != nil {
		if err := requireFuture(*a.ScheduledAt); err != nil {
			return nil, err
		}
	}
	return c.call(ctx, "PATCH", "/api/posts/"+url.PathEscape(a.ID), a)
}

// Jadwal yang sudah lewat langsung tayang di daemon; agent yang salah tahun tidak boleh memicu itu.
func requireFuture(t time.Time) error {
	if now := time.Now(); !t.After(now) {
		return fmt.Errorf("scheduled_at %s is in the past, it is now %s", t.Format(time.RFC3339), now.Format(time.RFC3339))
	}
	return nil
}

func (c client) upload(ctx context.Context, path string) (json.RawMessage, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("path must be absolute")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	pr, pw := io.Pipe()
	defer pr.Close()
	mw := multipart.NewWriter(pw)
	go func() {
		part, err := mw.CreateFormFile("video", filepath.Base(path))
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()
	return c.do(ctx, "POST", "/api/media/upload", mw.FormDataContentType(), pr)
}

func (c client) call(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	if body == nil {
		return c.do(ctx, method, path, "", nil)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, method, path, "application/json", bytes.NewReader(raw))
}

func (c client) do(ctx context.Context, method, path, contentType string, body io.Reader) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	who, _ := ctx.Value(callerKey{}).(caller)
	req.Header.Set("X-Zlftr-Session", c.session)
	req.Header.Set("X-Zlftr-Tool", who.tool)
	// Karakter kontrol di nama client akan membuat semua permintaan ditolak
	req.Header.Set("X-Zlftr-Agent", strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, who.agent))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("zlftr is not reachable at %s, start it or set ZLFTR_BASE_URL: %w", c.base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("zlftr refused the API token, set ZLFTR_API_TOKEN for this MCP server to the same value as on the daemon")
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(raw))
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("%s did not answer with JSON, check ZLFTR_BASE_URL", c.base)
	}
	return raw, nil
}
