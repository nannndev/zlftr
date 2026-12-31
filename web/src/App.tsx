import { useCallback, useEffect, useState } from "react";
import {
  AlertCircle,
  BarChart3,
  CheckCircle2,
  Film,
  Layers,
  Link2,
  Upload,
  X,
} from "lucide-react";
import { StatusPill } from "@/components/ui/primitives";
import { ComposerTab } from "@/components/ComposerTab";
import { VideosTab } from "@/components/VideosTab";
import { QueueTab } from "@/components/QueueTab";
import { AnalyticsTab } from "@/components/AnalyticsTab";
import { AccountsTab } from "@/components/AccountsTab";
import {
  Account,
  HealthInfo,
  MediaAsset,
  MediaLibraryItem,
  Post,
  fetchAccounts,
  fetchHealth,
  fetchMediaLibrary,
  fetchPosts,
} from "@/lib/api";

type TabKey = "composer" | "videos" | "queue" | "analytics" | "accounts";

export default function App() {
  const [tab, setTab] = useState<TabKey>("composer");
  const [sseOnline, setSseOnline] = useState(false);
  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [configured, setConfigured] = useState<Record<string, boolean>>({});
  const [posts, setPosts] = useState<Post[]>([]);
  const [media, setMedia] = useState<MediaLibraryItem[]>([]);
  const [activeMedia, setActiveMedia] = useState<MediaAsset | null>(null);
  const [banner, setBanner] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const loadAll = useCallback(async () => {
    try {
      const [h, accRes, postRes, mediaRes] = await Promise.all([
        fetchHealth(),
        fetchAccounts(),
        fetchPosts(),
        fetchMediaLibrary(),
      ]);
      setHealth(h);
      setAccounts(accRes.accounts);
      setConfigured(accRes.configured);
      setPosts(postRes.posts);
      setMedia(mediaRes.media);
    } catch {
      // Backend mungkin belum berjalan saat dev UI terpisah
    }
  }, []);

  const refreshPosts = useCallback(async () => {
    try {
      const res = await fetchPosts();
      setPosts(res.posts);
    } catch {
      // ignore
    }
  }, []);

  const refreshMedia = useCallback(async () => {
    try {
      const res = await fetchMediaLibrary();
      setMedia(res.media);
    } catch {
      // ignore
    }
  }, []);

  const refreshAccounts = useCallback(async () => {
    try {
      const res = await fetchAccounts();
      setAccounts(res.accounts);
      setConfigured(res.configured);
    } catch {
      // ignore
    }
  }, []);

  // Baca query params dari redirect OAuth callback
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const qTab = params.get("tab");
    if (
      qTab === "composer" ||
      qTab === "videos" ||
      qTab === "queue" ||
      qTab === "analytics" ||
      qTab === "accounts"
    ) {
      setTab(qTab);
    }
    const connected = params.get("connected");
    const name = params.get("name");
    const oauthErr = params.get("oauth_error");
    if (connected) {
      setBanner({
        kind: "ok",
        text: `Akun ${connected.toUpperCase()} (${name || "terhubung"}) berhasil disambungkan.`,
      });
      window.history.replaceState({}, "", "/");
    } else if (oauthErr) {
      setBanner({ kind: "err", text: `OAuth gagal: ${oauthErr}` });
      window.history.replaceState({}, "", "/");
    }
  }, []);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  // Live SSE Event Stream
  useEffect(() => {
    const es = new EventSource("/api/events");
    es.addEventListener("connected", () => setSseOnline(true));
    es.onmessage = (evt) => {
      try {
        const msg = JSON.parse(evt.data) as {
          type: string;
          payload: Record<string, unknown>;
        };
        if (msg.type.startsWith("media.")) {
          setActiveMedia((prev) => {
            if (!prev || prev.id !== msg.payload.id) return prev;
            return {
              ...prev,
              status: (msg.payload.status as MediaAsset["status"]) || prev.status,
              width: (msg.payload.width as number) ?? prev.width,
              height: (msg.payload.height as number) ?? prev.height,
              duration_sec: (msg.payload.duration_sec as number) ?? prev.duration_sec,
              r2_public_url: (msg.payload.r2_public_url as string) ?? prev.r2_public_url,
              error_message: (msg.payload.error as string) ?? prev.error_message,
            };
          });
          refreshMedia();
          refreshPosts();
        } else if (msg.type.startsWith("post.")) {
          refreshPosts();
          refreshMedia();
        } else if (msg.type.startsWith("job.")) {
          refreshPosts();
        } else if (msg.type.startsWith("account.")) {
          refreshAccounts();
        }
      } catch {
        // ignore malformed event
      }
    };
    es.onerror = () => setSseOnline(false);
    return () => es.close();
  }, [refreshAccounts, refreshMedia, refreshPosts]);

  return (
    <div className="min-h-screen bg-background text-foreground">
      {/* Topbar */}
      <header className="sticky top-0 z-20 border-b border-border bg-background/95 backdrop-blur">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-4">
          <div className="flex items-center gap-3">
            <span className="font-mono text-sm font-semibold tracking-tight">
              zlftr
            </span>
            <span className="text-xs text-muted-foreground">/ zen lifter</span>
          </div>

          <div className="flex items-center gap-2">
            <span className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1 font-mono text-[11px] text-muted-foreground">
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  sseOnline ? "bg-foreground" : "bg-muted-foreground/40"
                }`}
              />
              {sseOnline ? "SSE LIVE" : "OFFLINE"}
            </span>
            <StatusPill
              label={health?.ffmpeg_available ? "FFMPEG 1-SLOT" : "NO FFMPEG"}
              muted={!health?.ffmpeg_available}
            />
            <StatusPill
              label={health?.r2_configured ? "R2 READY" : "LOCAL ONLY"}
              muted={!health?.r2_configured}
            />
          </div>
        </div>
      </header>

      {/* OAuth / System Banner */}
      {banner && (
        <div className="mx-auto max-w-6xl px-4 pt-4">
          <div className="flex items-center justify-between gap-2 rounded-md border border-border bg-card px-3.5 py-2.5 text-xs">
            <div className="flex items-center gap-2">
              {banner.kind === "ok" ? (
                <CheckCircle2 className="h-4 w-4 shrink-0 text-foreground" />
              ) : (
                <AlertCircle className="h-4 w-4 shrink-0 text-foreground" />
              )}
              <span>{banner.text}</span>
            </div>
            <button
              type="button"
              onClick={() => setBanner(null)}
              className="text-muted-foreground hover:text-foreground"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
      )}

      {/* Main Layout */}
      <div className="mx-auto grid max-w-6xl grid-cols-1 gap-6 px-4 py-6 md:grid-cols-[200px_1fr]">
        {/* Sidebar */}
        <nav className="flex flex-row gap-1 overflow-x-auto md:flex-col">
          {(
            [
              { key: "composer", label: "Composer", icon: Upload },
              { key: "videos", label: "Videos", icon: Film },
              { key: "queue", label: "Queue & Calendar", icon: Layers },
              { key: "analytics", label: "Analytics", icon: BarChart3 },
              { key: "accounts", label: "Accounts", icon: Link2 },
            ] as const
          ).map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              onClick={() => setTab(key)}
              className={`flex shrink-0 items-center justify-between rounded-md px-3 py-2 text-left text-sm transition-colors ${
                tab === key
                  ? "bg-muted font-medium text-foreground"
                  : "text-muted-foreground hover:bg-card hover:text-foreground"
              }`}
            >
              <span className="flex items-center gap-2.5">
                <Icon className="h-4 w-4" />
                {label}
              </span>
              {key === "videos" && media.length > 0 && (
                <span className="font-mono text-[10px] text-muted-foreground">
                  {media.length}
                </span>
              )}
              {key === "queue" && posts.length > 0 && (
                <span className="font-mono text-[10px] text-muted-foreground">
                  {posts.length}
                </span>
              )}
              {key === "accounts" && accounts.length > 0 && (
                <span className="font-mono text-[10px] text-muted-foreground">
                  {accounts.length}
                </span>
              )}
            </button>
          ))}
        </nav>

        {/* Content */}
        <main className="min-w-0">
          {tab === "composer" && (
            <ComposerTab
              accounts={accounts}
              activeMedia={activeMedia}
              onMediaChange={(asset) => {
                setActiveMedia(asset);
                if (asset) refreshMedia();
              }}
              onPostCreated={() => {
                refreshPosts();
                refreshMedia();
                setTab("queue");
              }}
              onGoAccounts={() => setTab("accounts")}
            />
          )}

          {tab === "videos" && (
            <VideosTab
              media={media}
              posts={posts}
              accounts={accounts}
              onRefreshMedia={refreshMedia}
              onRefreshPosts={refreshPosts}
              onGoAccounts={() => setTab("accounts")}
            />
          )}

          {tab === "queue" && (
            <QueueTab posts={posts} onRefresh={refreshPosts} />
          )}

          {tab === "analytics" && <AnalyticsTab />}

          {tab === "accounts" && (
            <AccountsTab
              accounts={accounts}
              configured={configured}
              onRefresh={refreshAccounts}
            />
          )}
        </main>
      </div>
    </div>
  );
}
