import { useCallback, useEffect, useState } from "react";
import { BarChart3, BookOpen, Film, Layers, Link2, LogOut, Plus } from "lucide-react";
import { Notice, NoticeMessage } from "@/components/ui/primitives";
import { ComposerTab } from "@/components/ComposerTab";
import { VideosTab } from "@/components/VideosTab";
import { QueueTab } from "@/components/QueueTab";
import { AnalyticsTab } from "@/components/AnalyticsTab";
import { GuideTab } from "@/components/GuideTab";
import { Intro } from "@/components/Intro";
import { ThemeToggle } from "@/components/ThemeToggle";
import { AgentBadge } from "@/components/AgentBadge";
import { AccountsTab } from "@/components/AccountsTab";
import {
  Account,
  AgentActivity,
  HealthInfo,
  MediaAsset,
  MediaLibraryItem,
  Post,
  fetchAccounts,
  fetchAgents,
  fetchHealth,
  fetchMediaLibrary,
  fetchPosts,
} from "@/lib/api";
import { startTour } from "@/lib/tour";
import { cn } from "@/lib/utils";

const NAV = [
  { key: "composer", label: "Buat post", icon: Plus },
  { key: "queue", label: "Antrean", icon: Layers },
  { key: "videos", label: "Video", icon: Film },
  { key: "analytics", label: "Performa", icon: BarChart3 },
  { key: "accounts", label: "Akun", icon: Link2 },
] as const;

// Panduan di luar NAV supaya bilah bawah ponsel tetap lima tombol
const TABS = [...NAV.map((n) => n.key), "guide"] as const;
type TabKey = (typeof TABS)[number];

const INTRO_KEY = "zlftr:intro-seen";

function introSeen(): boolean {
  try {
    return localStorage.getItem(INTRO_KEY) !== null;
  } catch {
    return true;
  }
}

export default function App({ onLogout }: { onLogout?: () => Promise<void> }) {
  const [tab, setTabState] = useState<TabKey>(
    () =>
      TABS.find((t) => t === new URLSearchParams(window.location.search).get("tab")) ??
      "composer"
  );
  const [loading, setLoading] = useState(true);
  const [showIntro, setShowIntro] = useState(
    () => !introSeen() && !/[?&](connected|oauth_error)=/.test(window.location.search)
  );
  const [sseOnline, setSseOnline] = useState(false);
  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [configured, setConfigured] = useState<Record<string, boolean>>({});
  const [posts, setPosts] = useState<Post[]>([]);
  const [media, setMedia] = useState<MediaLibraryItem[]>([]);
  const [activeMedia, setActiveMedia] = useState<MediaAsset | null>(null);
  const [agents, setAgents] = useState<AgentActivity[]>([]);
  const [banner, setBanner] = useState<NoticeMessage | null>(null);

  function setTab(key: TabKey) {
    setTabState(key);
    window.history.replaceState({}, "", `/?tab=${key}`);
    window.scrollTo(0, 0);
  }

  function closeIntro() {
    setShowIntro(false);
    try {
      localStorage.setItem(INTRO_KEY, "1");
    } catch {
      // mode privat: perkenalan muncul lagi lain kali
    }
  }

  function beginTour() {
    closeIntro();
    setTab("composer");
    // Tunggu animasi masuk selesai supaya sorotan pas di tempatnya
    window.setTimeout(startTour, 350);
  }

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
      setBanner({
        kind: "err",
        text: "Data tidak bisa dimuat. Pastikan server zlftr berjalan, lalu muat ulang halaman.",
      });
    } finally {
      setLoading(false);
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

  const changeMedia = useCallback(
    (asset: MediaAsset | null) => {
      setActiveMedia(asset);
      if (asset) refreshMedia();
    },
    [refreshMedia]
  );

  // Baca query params dari redirect OAuth callback
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const connected = params.get("connected");
    const name = params.get("name");
    const oauthErr = params.get("oauth_error");
    if (connected) {
      setBanner({
        kind: "ok",
        text: `Akun ${name || connected} terhubung.`,
      });
      window.history.replaceState({}, "", "/?tab=accounts");
    } else if (oauthErr) {
      setBanner({ kind: "err", text: `Akun tidak terhubung: ${oauthErr}` });
      window.history.replaceState({}, "", "/?tab=accounts");
    }
  }, []);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  // Server yang memutuskan kapan agent dianggap selesai, jadi tanyakan lagi selama masih ada yang aktif
  const agentActive = agents.length > 0;
  useEffect(() => {
    const load = () => fetchAgents().then((res) => setAgents(res.agents), () => {});
    load();
    if (!agentActive) return;
    const timer = window.setInterval(load, 15_000);
    return () => window.clearInterval(timer);
  }, [agentActive]);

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
            if (msg.type === "media.deleted") return null;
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
        } else if (msg.type === "agent.activity") {
          setAgents(msg.payload.agents as AgentActivity[]);
        }
      } catch {
        // ignore malformed event
      }
    };
    es.onerror = () => setSseOnline(false);
    return () => es.close();
  }, [refreshAccounts, refreshMedia, refreshPosts]);

  const attention = posts.filter((p) => p.status === "failed" || p.status === "partial").length;

  const system = [
    { ok: sseOnline, text: sseOnline ? "Terhubung" : "Server terputus" },
    {
      ok: !!health?.ffmpeg_available,
      text: health?.ffmpeg_available ? "FFmpeg siap" : "FFmpeg tidak ada",
    },
  ];

  return (
    <div className="mx-auto min-h-dvh max-w-[1240px] md:grid md:grid-cols-[208px_minmax(0,1fr)]">
      <header className="flex items-center justify-between px-4 pt-5 md:sticky md:top-0 md:h-dvh md:flex-col md:items-stretch md:justify-start md:border-r md:border-border md:py-7">
        <span className="metal-text text-xl font-bold tracking-tight [font-stretch:125%] md:mb-8 md:px-3">
          zlftr
        </span>

        {/* Di ponsel navigasi menempel di bawah agar terjangkau ibu jari */}
        <nav
          aria-label="Utama"
          className="fixed inset-x-0 bottom-0 z-20 grid grid-cols-5 border-t border-border bg-background pb-[env(safe-area-inset-bottom)] md:static md:flex md:flex-col md:gap-1 md:border-0 md:pb-0"
        >
          {NAV.map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              type="button"
              data-tour={key}
              aria-current={tab === key ? "page" : undefined}
              onClick={() => setTab(key)}
              className={cn(
                "relative flex flex-col items-center gap-1 py-2.5 text-[11px] font-medium transition-colors -outline-offset-2 md:flex-row md:gap-3 md:rounded-md md:px-3 md:py-2 md:text-sm",
                tab === key
                  ? "text-foreground md:bg-muted"
                  : "text-muted-foreground hover:text-foreground"
              )}
            >
              <Icon className="h-5 w-5 md:h-4 md:w-4" />
              {label}
              {key === "queue" && attention > 0 && (
                <span className="absolute right-3 top-1.5 flex h-5 min-w-5 items-center justify-center rounded-full bg-nolift px-1 text-[11px] font-bold text-background md:static md:ml-auto">
                  {attention}
                  <span className="sr-only"> perlu perhatian</span>
                </span>
              )}
            </button>
          ))}
        </nav>

        <button
          type="button"
          data-tour="guide"
          aria-current={tab === "guide" ? "page" : undefined}
          onClick={() => setTab("guide")}
          className={cn(
            "ml-auto mr-1 flex items-center gap-3 rounded-md p-2 text-sm font-medium transition-colors md:mx-0 md:mt-1 md:px-3",
            tab === "guide"
              ? "bg-muted text-foreground"
              : "text-muted-foreground hover:text-foreground"
          )}
        >
          <BookOpen className="h-5 w-5 md:h-4 md:w-4" />
          <span className="sr-only md:not-sr-only">Panduan</span>
        </button>
        <ThemeToggle />
        {onLogout && (
          <button
            type="button"
            onClick={() =>
              onLogout().catch(() =>
                setBanner({ kind: "err", text: "Belum bisa keluar, server tidak terjangkau. Coba lagi." })
              )
            }
            className="-ml-2 mr-3 flex items-center gap-3 rounded-md p-2 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground md:mx-0 md:mt-1 md:px-3"
          >
            <LogOut className="h-5 w-5 md:h-4 md:w-4" />
            <span className="sr-only md:not-sr-only">Keluar</span>
          </button>
        )}

        <ul className="flex gap-3 md:mt-auto md:flex-col md:gap-2 md:px-3">
          {(health ? system : system.slice(0, 1)).map((item) => (
            <li
              key={item.text}
              title={item.text}
              className="relative flex items-center gap-2 text-xs text-muted-foreground"
            >
              <span
                aria-hidden
                className={cn(
                  "h-2 w-2 rounded-full border",
                  item.ok ? "border-foreground bg-foreground" : "border-muted-foreground"
                )}
              />
              <span className="sr-only md:not-sr-only">{item.text}</span>
            </li>
          ))}
        </ul>
      </header>

      <main className="min-w-0 px-4 pb-28 pt-6 md:px-8 md:py-7">
        {banner && <Notice className="mb-6" message={banner} onClose={() => setBanner(null)} />}

        {/* Tetap terpasang supaya draf tidak hilang saat pindah tab */}
        <div hidden={tab !== "composer"} className="enter">
          <ComposerTab
            loading={loading}
            accounts={accounts}
            activeMedia={activeMedia}
            onMediaChange={changeMedia}
            onPostCreated={() => {
              refreshPosts();
              refreshMedia();
              setTab("queue");
            }}
            onGoAccounts={() => setTab("accounts")}
          />
        </div>

        {tab !== "composer" && (
          <div key={tab} className="enter">
            {tab === "videos" && (
              <VideosTab
                loading={loading}
                media={media}
                onRefreshMedia={refreshMedia}
                onRefreshPosts={refreshPosts}
                onCompose={(item) => {
                  setActiveMedia(item);
                  setTab("composer");
                }}
              />
            )}

            {tab === "queue" && (
              <QueueTab
                loading={loading}
                posts={posts}
                accounts={accounts}
                onRefresh={refreshPosts}
                onCompose={() => setTab("composer")}
              />
            )}

            {tab === "analytics" && <AnalyticsTab accounts={accounts} />}

            {tab === "accounts" && (
              <AccountsTab
                loading={loading}
                accounts={accounts}
                configured={configured}
                onRefresh={() => {
                  refreshAccounts();
                  refreshPosts();
                }}
              />
            )}
            {tab === "guide" && (
              <GuideTab
                health={health}
                accounts={accounts}
                posts={posts}
                onTour={beginTour}
                onGoAccounts={() => setTab("accounts")}
                onCompose={() => setTab("composer")}
              />
            )}
          </div>
        )}
      </main>

      <AgentBadge agents={agents} />
      {showIntro && <Intro onClose={closeIntro} onTour={beginTour} />}
    </div>
  );
}
