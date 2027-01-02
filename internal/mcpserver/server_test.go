package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/username/zlftr/internal/api"
	"github.com/username/zlftr/internal/config"
	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/db"
	"github.com/username/zlftr/internal/platform"
	"github.com/username/zlftr/internal/platform/instagram"
	"github.com/username/zlftr/internal/platform/tiktok"
	"github.com/username/zlftr/internal/platform/youtube"
)

func TestAgentFlow(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	const token = "token-agent-yang-panjang"
	cfg := config.Config{APIToken: token, TmpDir: filepath.Join(tmp, "tmp"), MaxUploadMB: 5}
	store, err := db.OpenSQLite(filepath.Join(tmp, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Exec(`INSERT INTO accounts (id, platform, external_account_id, display_name, access_token_enc)
		VALUES ('yt', 'youtube', 'UC1', 'Chan', x'00')`); err != nil {
		t.Fatal(err)
	}
	router := api.NewRouter(api.Deps{
		Config: cfg, DB: store, Broker: api.NewSSEBroker(), Cipher: crypto.NewDevCipher(),
		Providers: platform.NewRegistry(instagram.New(cfg), tiktok.New(cfg), youtube.New(cfg)),
	})
	srv := httptest.NewServer(http.HandlerFunc(router.ServeHTTP))
	defer srv.Close()

	ct, st := mcp.NewInMemoryTransports()
	if _, err := New(srv.URL, token).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	doc, err := os.ReadFile("../../docs/mcp.md")
	if err != nil {
		t.Fatal(err)
	}
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if !strings.Contains(string(doc), "### `"+tool.Name+"`") {
			t.Errorf("docs/mcp.md belum menjelaskan %s", tool.Name)
		}
	}

	call := func(name string, args map[string]any) (map[string]any, string, bool) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		var out map[string]any
		_ = json.Unmarshal([]byte(text), &out)
		return out, text, res.IsError
	}
	ok := func(name string, args map[string]any) map[string]any {
		t.Helper()
		out, text, isErr := call(name, args)
		if isErr {
			t.Fatalf("%s: %s", name, text)
		}
		return out
	}
	refused := func(name, want string, args map[string]any) {
		t.Helper()
		if _, text, isErr := call(name, args); !isErr || !strings.Contains(text, want) {
			t.Fatalf("%s harus ditolak dengan %q, dapat: %s", name, want, text)
		}
	}

	if _, err := (client{base: srv.URL}).call(ctx, "GET", "/api/health", nil); err == nil || !strings.Contains(err.Error(), "ZLFTR_API_TOKEN") {
		t.Fatalf("tanpa token harus ditolak dengan petunjuk, dapat: %v", err)
	}

	file := filepath.Join(tmp, "clip.mp4")
	if err := os.WriteFile(file, []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("upload_video", "absolute", map[string]any{"path": "clip.mp4"})
	video := ok("upload_video", map[string]any{"path": file})["id"]

	post := func(extra map[string]any) map[string]any {
		args := map[string]any{"video_id": video, "title": "Tes",
			"targets": []any{map[string]any{"account_id": "yt", "options": map[string]any{"privacy_status": "private"}}}}
		for k, v := range extra {
			args[k] = v
		}
		return args
	}
	future := time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	refused("create_post", "either", post(nil))
	refused("create_post", "either", post(map[string]any{"publish_now": true, "scheduled_at": future}))
	refused("create_post", "past", post(map[string]any{"scheduled_at": "2020-01-01T00:00:00Z"}))
	refused("create_post", "", post(map[string]any{"scheduled_at": "besok pagi"}))
	id := ok("create_post", post(map[string]any{"scheduled_at": future}))["id"]

	ok("update_post", map[string]any{"id": id, "caption": "baru"})
	posts := ok("list_posts", map[string]any{"post_id": id})["posts"].([]any)
	if len(posts) != 1 {
		t.Fatalf("list_posts = %v", posts)
	}
	got := posts[0].(map[string]any)
	job := got["jobs"].([]any)[0].(map[string]any)
	if got["title"] != "Tes" || got["caption"] != "baru" || !strings.Contains(job["platform_options_json"].(string), "private") {
		t.Fatalf("post tidak sesuai: %v", got)
	}
	if n := len(ok("list_posts", map[string]any{"status": "failed"})["posts"].([]any)); n != 0 {
		t.Fatalf("filter status bocor: %d", n)
	}

	refused("delete_video", "409", map[string]any{"id": video})
	ok("publish_post_now", map[string]any{"id": id})
	refused("retry_job", "409", map[string]any{"id": job["id"]})
	for _, status := range []string{"published", "failed"} {
		if _, err := store.Exec(`UPDATE publish_jobs SET status = ? WHERE id = ?`, status, job["id"]); err != nil {
			t.Fatal(err)
		}
		if status == "published" {
			refused("retry_job", "409", map[string]any{"id": job["id"]})
		}
	}
	ok("retry_job", map[string]any{"id": job["id"]})
	if logs := ok("get_job_logs", map[string]any{"id": job["id"]})["logs"].([]any); len(logs) == 0 {
		t.Fatal("retry harus tercatat di log")
	}
	ok("delete_post", map[string]any{"id": id})
	ok("get_video", map[string]any{"id": video})
	ok("retranscode_video", map[string]any{"id": video})
	ok("delete_video", map[string]any{"id": video})
	for _, name := range []string{"get_status", "list_accounts", "list_videos", "get_analytics", "sync_analytics"} {
		ok(name, map[string]any{})
	}
	if others := ok("get_status", map[string]any{})["other_agents"].([]any); len(others) != 0 {
		t.Fatalf("agent melihat dirinya sendiri: %v", others)
	}
	ct2, st2 := mcp.NewInMemoryTransports()
	if _, err := New(srv.URL, token).Connect(ctx, st2, nil); err != nil {
		t.Fatal(err)
	}
	cs2, err := mcp.NewClient(&mcp.Implementation{Name: "lain"}, nil).Connect(ctx, ct2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs2.Close()
	if _, err := cs2.CallTool(ctx, &mcp.CallToolParams{Name: "list_posts", Arguments: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	others := ok("get_status", map[string]any{})["other_agents"].([]any)
	if len(others) != 1 || others[0].(map[string]any)["name"] != "lain" || others[0].(map[string]any)["tool"] != "list_posts" {
		t.Fatalf("agent lain harus terlihat: %v", others)
	}
	refused("connect_account", "400", map[string]any{"platform": "youtube"})
	refused("refresh_account", "400", map[string]any{"id": "yt"})
	ok("disconnect_account", map[string]any{"id": "yt"})
}
