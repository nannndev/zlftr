import { useEffect, useState } from "react";
import {
  Calendar,
  CheckCircle2,
  Clock,
  Film,
  Layers,
  Link2,
  RefreshCw,
  Send,
  Upload,
} from "lucide-react";
import {
  ActionButton,
  FieldInput,
  FieldTextarea,
  Panel,
  StatusPill,
} from "@/components/ui/primitives";

type TabKey = "composer" | "queue" | "accounts";

interface QueueItem {
  id: string;
  title: string;
  scheduledAt: string;
  platforms: { name: "instagram" | "tiktok" | "youtube"; state: string }[];
}

const SAMPLE_QUEUE: QueueItem[] = [
  {
    id: "job_01",
    title: "Ep 01 — Kenapa Single Binary Go Irit RAM",
    scheduledAt: "Hari ini, 19:00 WIB",
    platforms: [
      { name: "instagram", state: "polling" },
      { name: "tiktok", state: "self_only" },
      { name: "youtube", state: "published" },
    ],
  },
  {
    id: "job_02",
    title: "Ep 02 — Trik SQLite WAL Tanpa Redis",
    scheduledAt: "Besok, 12:00 WIB",
    platforms: [
      { name: "instagram", state: "scheduled" },
      { name: "tiktok", state: "scheduled" },
      { name: "youtube", state: "scheduled" },
    ],
  },
];

export default function App() {
  const [tab, setTab] = useState<TabKey>("composer");
  const [sseOnline, setSseOnline] = useState(false);
  const [videoPreviewUrl, setVideoPreviewUrl] = useState<string | null>(null);
  const [videoName, setVideoName] = useState<string>("");
  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [hashtags, setHashtags] = useState("#reels #shorts #coding");
  const [scheduledAt, setScheduledAt] = useState("");
  const [targets, setTargets] = useState({
    instagram: true,
    tiktok: true,
    youtube: true,
  });
  const [queue, setQueue] = useState<QueueItem[]>(SAMPLE_QUEUE);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const es = new EventSource("/api/events");
    es.addEventListener("connected", () => setSseOnline(true));
    es.onerror = () => setSseOnline(false);
    return () => es.close();
  }, []);

  function handleVideoPick(file: File | undefined) {
    if (!file) return;
    if (videoPreviewUrl) URL.revokeObjectURL(videoPreviewUrl);
    setVideoPreviewUrl(URL.createObjectURL(file));
    setVideoName(file.name);
  }

  async function handleSchedule() {
    if (!title.trim()) return;
    setSubmitting(true);
    try {
      await fetch("/api/posts", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title,
          caption,
          hashtags,
          scheduled_at: scheduledAt || new Date().toISOString(),
        }),
      });
    } catch {
      // Fallback UI lokal saat backend Go belum dinyalakan
    }

    const activePlatforms = (
      Object.entries(targets) as [keyof typeof targets, boolean][]
    )
      .filter(([, on]) => on)
      .map(([name]) => ({ name, state: "pending" }));

    setQueue((prev) => [
      {
        id: `job_${Date.now()}`,
        title,
        scheduledAt: scheduledAt || "Segera diproses",
        platforms: activePlatforms,
      },
      ...prev,
    ]);
    setTitle("");
    setCaption("");
    setSubmitting(false);
    setTab("queue");
  }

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

          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1 font-mono text-[11px] text-muted-foreground">
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  sseOnline ? "bg-foreground" : "bg-muted-foreground/40"
                }`}
              />
              {sseOnline ? "SSE LIVE" : "OFFLINE PREVIEW"}
            </span>
            <StatusPill label="FFMPEG 1-SLOT" muted />
          </div>
        </div>
      </header>

      {/* Main Layout */}
      <div className="mx-auto grid max-w-6xl grid-cols-1 gap-6 px-4 py-6 md:grid-cols-[200px_1fr]">
        {/* Sidebar */}
        <nav className="flex flex-row gap-1 md:flex-col">
          {(
            [
              { key: "composer", label: "Composer", icon: Upload },
              { key: "queue", label: "Queue & Log", icon: Layers },
              { key: "accounts", label: "Accounts", icon: Link2 },
            ] as const
          ).map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              onClick={() => setTab(key)}
              className={`flex items-center gap-2.5 rounded-md px-3 py-2 text-left text-sm transition-colors ${
                tab === key
                  ? "bg-muted font-medium text-foreground"
                  : "text-muted-foreground hover:bg-card hover:text-foreground"
              }`}
            >
              <Icon className="h-4 w-4" />
              {label}
            </button>
          ))}
        </nav>

        {/* Content */}
        <main>
          {tab === "composer" && (
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_280px]">
              <Panel className="space-y-5 p-5">
                <div className="flex items-center justify-between border-b border-border pb-3">
                  <div>
                    <h1 className="text-base font-semibold">
                      Upload & Fan-out Video
                    </h1>
                    <p className="text-xs text-muted-foreground">
                      Normalisasi otomatis 9:16 H.264/AAC → Staging R2 → Auto-delete pasca tayang.
                    </p>
                  </div>
                  <StatusPill label="9:16 SHORT-FORM" muted />
                </div>

                {/* Dropzone */}
                <label className="flex cursor-pointer flex-col items-center justify-center rounded-md border border-dashed border-border bg-background px-4 py-6 text-center transition-colors hover:border-muted-foreground">
                  <Film className="mb-2 h-5 w-5 text-muted-foreground" />
                  <span className="text-sm font-medium">
                    {videoName || "Pilih file video (.mp4 / .mov)"}
                  </span>
                  <span className="mt-1 font-mono text-[11px] text-muted-foreground">
                    Maks rekomendasi 1080x1920 • FFmpeg re-encode otomatis jika belum sesuai
                  </span>
                  <input
                    type="file"
                    accept="video/mp4,video/quicktime"
                    className="hidden"
                    onChange={(e) => handleVideoPick(e.target.files?.[0])}
                  />
                </label>

                <div className="space-y-3">
                  <div>
                    <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
                      Judul / Title (YouTube Shorts & Referensi Internal)
                    </label>
                    <FieldInput
                      placeholder="Misal: Cara hemat RAM VPS pakai Go + SQLite"
                      value={title}
                      onChange={(e) => setTitle(e.target.value)}
                    />
                  </div>

                  <div>
                    <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
                      Caption
                    </label>
                    <FieldTextarea
                      placeholder="Tulis caption untuk Instagram Reels, TikTok, dan deskripsi YouTube..."
                      value={caption}
                      onChange={(e) => setCaption(e.target.value)}
                    />
                  </div>

                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <div>
                      <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
                        Hashtags
                      </label>
                      <FieldInput
                        value={hashtags}
                        onChange={(e) => setHashtags(e.target.value)}
                      />
                    </div>
                    <div>
                      <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
                        Jadwal Tayang (Opsional)
                      </label>
                      <FieldInput
                        type="datetime-local"
                        value={scheduledAt}
                        onChange={(e) => setScheduledAt(e.target.value)}
                      />
                    </div>
                  </div>
                </div>

                {/* Target Platform Toggles */}
                <div className="space-y-2 border-t border-border pt-4">
                  <span className="block text-xs font-medium text-muted-foreground">
                    Target Publikasi
                  </span>
                  <div className="flex flex-wrap gap-2">
                    {(["instagram", "tiktok", "youtube"] as const).map((p) => (
                      <button
                        key={p}
                        type="button"
                        onClick={() =>
                          setTargets((prev) => ({ ...prev, [p]: !prev[p] }))
                        }
                        className={`rounded-md border px-3 py-1.5 font-mono text-xs uppercase transition-colors ${
                          targets[p]
                            ? "border-foreground bg-muted text-foreground"
                            : "border-border bg-background text-muted-foreground"
                        }`}
                      >
                        {targets[p] ? "[x] " : "[ ] "}
                        {p}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="flex justify-end pt-2">
                  <ActionButton
                    onClick={handleSchedule}
                    disabled={submitting || !title.trim()}
                  >
                    <Send className="h-3.5 w-3.5" />
                    {submitting ? "Menjadwalkan..." : "Masukkan ke Antrean"}
                  </ActionButton>
                </div>
              </Panel>

              {/* 9:16 Live Preview */}
              <Panel className="flex flex-col items-center p-4">
                <div className="mb-3 flex w-full items-center justify-between">
                  <span className="font-mono text-xs text-muted-foreground">
                    PREVIEW 9:16
                  </span>
                  <Calendar className="h-3.5 w-3.5 text-muted-foreground" />
                </div>
                <div className="relative aspect-[9/16] w-full overflow-hidden rounded-md border border-border bg-background">
                  {videoPreviewUrl ? (
                    <video
                      src={videoPreviewUrl}
                      controls
                      className="h-full w-full object-cover"
                    />
                  ) : (
                    <div className="flex h-full flex-col items-center justify-center p-4 text-center">
                      <Film className="mb-2 h-6 w-6 text-muted-foreground/50" />
                      <span className="font-mono text-[11px] text-muted-foreground">
                        Belum ada video dipilih
                      </span>
                    </div>
                  )}
                </div>
              </Panel>
            </div>
          )}

          {tab === "queue" && (
            <Panel className="divide-y divide-border">
              <div className="flex items-center justify-between p-4">
                <div>
                  <h2 className="text-sm font-semibold">Publish Queue</h2>
                  <p className="text-xs text-muted-foreground">
                    Status fan-out per platform — retry terisolasi tanpa mengulang kanal yang sudah tayang.
                  </p>
                </div>
                <StatusPill label={`${queue.length} POSTS`} muted />
              </div>

              {queue.map((item) => (
                <div
                  key={item.id}
                  className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="space-y-1">
                    <div className="text-sm font-medium">{item.title}</div>
                    <div className="flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
                      <Clock className="h-3 w-3" />
                      {item.scheduledAt}
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {item.platforms.map((pl) => (
                      <StatusPill
                        key={pl.name}
                        label={`${pl.name}: ${pl.state}`}
                        muted={pl.state !== "published"}
                      />
                    ))}
                    <ActionButton tone="outline" compact>
                      <RefreshCw className="h-3 w-3" />
                      Retry
                    </ActionButton>
                  </div>
                </div>
              ))}
            </Panel>
          )}

          {tab === "accounts" && (
            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
              {[
                {
                  name: "Instagram Reels",
                  api: "Instagram Graph API",
                  note: "Wajib akun Business / Creator. Token di-refresh otomatis.",
                },
                {
                  name: "TikTok",
                  api: "Content Posting API",
                  note: "Default SELF_ONLY sebelum app lolos audit publik TikTok.",
                },
                {
                  name: "YouTube Shorts",
                  api: "YouTube Data API v3",
                  note: "Set OAuth Consent Screen ke Production agar token awet.",
                },
              ].map((acc) => (
                <Panel key={acc.name} className="flex flex-col justify-between p-4">
                  <div className="space-y-2">
                    <div className="flex items-center justify-between">
                      <h3 className="text-sm font-semibold">{acc.name}</h3>
                      <CheckCircle2 className="h-4 w-4 text-muted-foreground" />
                    </div>
                    <div className="font-mono text-[11px] text-muted-foreground">
                      {acc.api}
                    </div>
                    <p className="text-xs leading-relaxed text-muted-foreground">
                      {acc.note}
                    </p>
                  </div>
                  <ActionButton tone="outline" compact className="mt-4 w-full">
                    Hubungkan OAuth
                  </ActionButton>
                </Panel>
              ))}
            </div>
          )}
        </main>
      </div>
    </div>
  );
}
