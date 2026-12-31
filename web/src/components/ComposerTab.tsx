import { useEffect, useState } from "react";
import {
  AlertCircle,
  Calendar,
  CheckCircle2,
  Eye,
  Film,
  Loader2,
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
import {
  Account,
  MediaAsset,
  createPost,
  fetchMedia,
  formatBytes,
  formatDuration,
  uploadMediaWithProgress,
} from "@/lib/api";

interface ComposerTabProps {
  accounts: Account[];
  activeMedia: MediaAsset | null;
  onMediaChange: (asset: MediaAsset | null) => void;
  onPostCreated: () => void;
  onGoAccounts: () => void;
}

export function ComposerTab({
  accounts,
  activeMedia,
  onMediaChange,
  onPostCreated,
  onGoAccounts,
}: ComposerTabProps) {
  const [videoPreviewUrl, setVideoPreviewUrl] = useState<string | null>(null);
  const [uploadProgress, setUploadProgress] = useState<number>(0);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [hashtags, setHashtags] = useState("#reels #shorts");
  const [scheduledAt, setScheduledAt] = useState("");
  const [selectedAccountIds, setSelectedAccountIds] = useState<Record<string, boolean>>({});
  const [tiktokPrivacy, setTiktokPrivacy] = useState("SELF_ONLY");
  const [youtubePrivacy, setYoutubePrivacy] = useState("public");
  const [igShareToFeed, setIgShareToFeed] = useState(true);
  const [showOverlay, setShowOverlay] = useState(true);

  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const activeAccounts = accounts.filter((a) => a.status === "active");

  // Auto-select semua akun aktif saat pertama kali tersedia
  useEffect(() => {
    setSelectedAccountIds((prev) => {
      const next = { ...prev };
      for (const acc of activeAccounts) {
        if (next[acc.id] === undefined) {
          next[acc.id] = true;
        }
      }
      return next;
    });
  }, [accounts]);

  // Fallback polling metadata saat media masih diproses
  useEffect(() => {
    if (
      !activeMedia ||
      activeMedia.status === "ready" ||
      activeMedia.status === "failed" ||
      activeMedia.status === "cleaned"
    ) {
      return;
    }
    const timer = window.setInterval(async () => {
      try {
        const fresh = await fetchMedia(activeMedia.id);
        onMediaChange(fresh);
      } catch {
        // ignore transient errors
      }
    }, 2500);
    return () => window.clearInterval(timer);
  }, [activeMedia, onMediaChange]);

  async function handleVideoPick(file: File | undefined) {
    if (!file) return;
    if (videoPreviewUrl) URL.revokeObjectURL(videoPreviewUrl);
    setVideoPreviewUrl(URL.createObjectURL(file));
    if (!title.trim()) {
      setTitle(file.name.replace(/\.[^.]+$/, "").replace(/[_-]+/g, " "));
    }

    setUploadError(null);
    setUploading(true);
    setUploadProgress(0);
    try {
      const asset = await uploadMediaWithProgress(file, setUploadProgress);
      onMediaChange(asset);
    } catch (err) {
      setUploadError(err instanceof Error ? err.message : "Upload gagal");
      onMediaChange(null);
    } finally {
      setUploading(false);
    }
  }

  function toggleAccount(id: string) {
    setSelectedAccountIds((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  const chosenAccounts = activeAccounts.filter((a) => selectedAccountIds[a.id]);
  const hasTikTok = chosenAccounts.some((a) => a.platform === "tiktok");
  const hasYouTube = chosenAccounts.some((a) => a.platform === "youtube");
  const hasInstagram = chosenAccounts.some((a) => a.platform === "instagram");

  async function handleSchedule() {
    setSubmitError(null);
    if (!activeMedia) {
      setSubmitError("Upload file video terlebih dahulu.");
      return;
    }
    if (!title.trim()) {
      setSubmitError("Judul wajib diisi.");
      return;
    }
    if (chosenAccounts.length === 0) {
      setSubmitError("Pilih minimal 1 akun tujuan di bawah.");
      return;
    }

    setSubmitting(true);
    try {
      const targets = chosenAccounts.map((acc) => {
        const options: Record<string, unknown> = {};
        if (acc.platform === "tiktok") options.privacy_level = tiktokPrivacy;
        if (acc.platform === "youtube") options.privacy_status = youtubePrivacy;
        if (acc.platform === "instagram") options.share_to_feed = igShareToFeed;
        return { account_id: acc.id, options };
      });

      const isoSchedule = scheduledAt
        ? new Date(scheduledAt).toISOString()
        : new Date().toISOString();

      await createPost({
        media_asset_id: activeMedia.id,
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: isoSchedule,
        targets,
      });

      setTitle("");
      setCaption("");
      setScheduledAt("");
      onMediaChange(null);
      if (videoPreviewUrl) {
        URL.revokeObjectURL(videoPreviewUrl);
        setVideoPreviewUrl(null);
      }
      onPostCreated();
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : "Gagal menjadwalkan post");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_290px]">
      <Panel className="space-y-5 p-5">
        <div className="flex items-center justify-between border-b border-border pb-3">
          <div>
            <h1 className="text-base font-semibold">Upload & Fan-out Video</h1>
            <p className="text-xs text-muted-foreground">
              Normalisasi otomatis 9:16 H.264/AAC → Staging R2 → Auto-delete pasca tayang.
            </p>
          </div>
          <StatusPill label="9:16 SHORT-FORM" muted />
        </div>

        {/* Dropzone */}
        <label className="flex cursor-pointer flex-col items-center justify-center rounded-md border border-dashed border-border bg-background px-4 py-6 text-center transition-colors hover:border-muted-foreground">
          {uploading ? (
            <Loader2 className="mb-2 h-5 w-5 animate-spin text-foreground" />
          ) : (
            <Upload className="mb-2 h-5 w-5 text-muted-foreground" />
          )}
          <span className="text-sm font-medium">
            {uploading
              ? `Mengunggah video... ${uploadProgress}%`
              : activeMedia
                ? activeMedia.original_filename
                : "Pilih file video (.mp4 / .mov / .webm)"}
          </span>
          <span className="mt-1 font-mono text-[11px] text-muted-foreground">
            FFprobe validasi otomatis • Re-encode 1080×1920 jika belum sesuai
          </span>
          <input
            type="file"
            accept="video/mp4,video/quicktime,video/webm,.mkv,.m4v"
            className="hidden"
            disabled={uploading}
            onChange={(e) => handleVideoPick(e.target.files?.[0])}
          />
        </label>

        {/* Upload progress bar */}
        {uploading && (
          <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
            <div
              className="h-full bg-foreground transition-all"
              style={{ width: `${uploadProgress}%` }}
            />
          </div>
        )}

        {uploadError && (
          <div className="flex items-center gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{uploadError}</span>
          </div>
        )}

        {/* Live Media Pipeline Status */}
        {activeMedia && (
          <div className="rounded-md border border-border bg-background p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {activeMedia.status === "ready" ? (
                  <CheckCircle2 className="h-4 w-4 text-foreground" />
                ) : activeMedia.status === "failed" ? (
                  <AlertCircle className="h-4 w-4 text-foreground" />
                ) : (
                  <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
                )}
                <span className="font-mono text-xs uppercase">
                  PIPELINE: {activeMedia.status}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2 font-mono text-[11px] text-muted-foreground">
                {activeMedia.width ? (
                  <span>
                    {activeMedia.width}×{activeMedia.height}
                  </span>
                ) : null}
                {activeMedia.duration_sec ? (
                  <span>• {formatDuration(activeMedia.duration_sec)}</span>
                ) : null}
                {activeMedia.file_size_bytes ? (
                  <span>• {formatBytes(activeMedia.file_size_bytes)}</span>
                ) : null}
                {activeMedia.r2_public_url ? (
                  <StatusPill label="R2 STAGED" />
                ) : null}
              </div>
            </div>
            {activeMedia.error_message && (
              <p className="mt-2 font-mono text-[11px] text-muted-foreground">
                Error: {activeMedia.error_message}
              </p>
            )}
          </div>
        )}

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
                Jadwal Tayang (Kosongkan = Tayang Sekarang)
              </label>
              <FieldInput
                type="datetime-local"
                value={scheduledAt}
                onChange={(e) => setScheduledAt(e.target.value)}
              />
            </div>
          </div>
        </div>

        {/* Target Accounts */}
        <div className="space-y-3 border-t border-border pt-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-muted-foreground">
              Target Akun Publikasi
            </span>
            <span className="font-mono text-[11px] text-muted-foreground">
              {chosenAccounts.length} / {activeAccounts.length} dipilih
            </span>
          </div>

          {activeAccounts.length === 0 ? (
            <div className="flex flex-col items-start justify-between gap-3 rounded-md border border-dashed border-border bg-background p-3 sm:flex-row sm:items-center">
              <div className="text-xs text-muted-foreground">
                Belum ada akun Instagram, TikTok, atau YouTube yang terhubung.
              </div>
              <ActionButton tone="outline" compact onClick={onGoAccounts}>
                Hubungkan Akun
              </ActionButton>
            </div>
          ) : (
            <div className="flex flex-wrap gap-2">
              {activeAccounts.map((acc) => {
                const on = !!selectedAccountIds[acc.id];
                return (
                  <button
                    key={acc.id}
                    type="button"
                    onClick={() => toggleAccount(acc.id)}
                    className={`rounded-md border px-3 py-1.5 font-mono text-xs transition-colors ${
                      on
                        ? "border-foreground bg-muted text-foreground"
                        : "border-border bg-background text-muted-foreground"
                    }`}
                  >
                    {on ? "[x] " : "[ ] "}
                    <span className="uppercase">{acc.platform}</span> · {acc.display_name}
                  </button>
                );
              })}
            </div>
          )}

          {/* Platform-specific options */}
          {(hasTikTok || hasYouTube || hasInstagram) && (
            <div className="grid grid-cols-1 gap-3 rounded-md border border-border bg-background p-3 sm:grid-cols-3">
              {hasTikTok && (
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    TikTok Privacy
                  </label>
                  <select
                    value={tiktokPrivacy}
                    onChange={(e) => setTiktokPrivacy(e.target.value)}
                    className="h-8 w-full rounded-md border border-input bg-card px-2 font-mono text-xs text-foreground"
                  >
                    <option value="SELF_ONLY">SELF_ONLY (Audit Safe)</option>
                    <option value="MUTUAL_FOLLOW_FRIENDS">FRIENDS</option>
                    <option value="PUBLIC_TO_EVERYONE">PUBLIC</option>
                  </select>
                </div>
              )}
              {hasYouTube && (
                <div>
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    YouTube Privacy
                  </label>
                  <select
                    value={youtubePrivacy}
                    onChange={(e) => setYoutubePrivacy(e.target.value)}
                    className="h-8 w-full rounded-md border border-input bg-card px-2 font-mono text-xs text-foreground"
                  >
                    <option value="public">PUBLIC</option>
                    <option value="unlisted">UNLISTED</option>
                    <option value="private">PRIVATE</option>
                  </select>
                </div>
              )}
              {hasInstagram && (
                <div className="flex flex-col justify-between">
                  <label className="mb-1 block font-mono text-[10px] uppercase text-muted-foreground">
                    Instagram Reels
                  </label>
                  <button
                    type="button"
                    onClick={() => setIgShareToFeed((v) => !v)}
                    className="h-8 rounded-md border border-input bg-card px-2 text-left font-mono text-xs text-foreground"
                  >
                    {igShareToFeed ? "[x] Share to Feed" : "[ ] Reels Only"}
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        {submitError && (
          <div className="flex items-center gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{submitError}</span>
          </div>
        )}

        <div className="flex justify-end pt-1">
          <ActionButton
            onClick={handleSchedule}
            disabled={
              submitting ||
              uploading ||
              !activeMedia ||
              activeMedia.status === "failed" ||
              !title.trim() ||
              chosenAccounts.length === 0
            }
          >
            <Send className="h-3.5 w-3.5" />
            {submitting
              ? "Menjadwalkan..."
              : scheduledAt
                ? "Jadwalkan Fan-out"
                : "Publish Sekarang"}
          </ActionButton>
        </div>
      </Panel>

      {/* 9:16 Live Preview */}
      <Panel className="flex flex-col items-center p-4">
        <div className="mb-3 flex w-full items-center justify-between">
          <span className="font-mono text-xs text-muted-foreground">
            PREVIEW 9:16
          </span>
          <button
            type="button"
            onClick={() => setShowOverlay((v) => !v)}
            className="inline-flex items-center gap-1 font-mono text-[10px] text-muted-foreground hover:text-foreground"
          >
            <Eye className="h-3 w-3" />
            {showOverlay ? "OVERLAY ON" : "OVERLAY OFF"}
          </button>
        </div>
        <div className="relative aspect-[9/16] w-full overflow-hidden rounded-md border border-border bg-background">
          {videoPreviewUrl || activeMedia ? (
            <>
              <video
                src={videoPreviewUrl || `/api/media/${activeMedia?.id}/stream`}
                controls
                className="h-full w-full object-cover"
              />
              {showOverlay && (title || caption || hashtags) && (
                <div className="pointer-events-none absolute inset-x-0 bottom-10 bg-gradient-to-t from-black/80 via-black/40 to-transparent p-3 text-left">
                  <div className="line-clamp-1 text-xs font-semibold text-white">
                    {title || "Judul Video"}
                  </div>
                  {caption && (
                    <div className="mt-0.5 line-clamp-2 text-[11px] text-white/80">
                      {caption}
                    </div>
                  )}
                  {hashtags && (
                    <div className="mt-1 line-clamp-1 font-mono text-[10px] text-white/60">
                      {hashtags}
                    </div>
                  )}
                </div>
              )}
            </>
          ) : (
            <div className="flex h-full flex-col items-center justify-center p-4 text-center">
              <Film className="mb-2 h-6 w-6 text-muted-foreground/50" />
              <span className="font-mono text-[11px] text-muted-foreground">
                Belum ada video dipilih
              </span>
            </div>
          )}
        </div>
        <div className="mt-3 flex w-full items-center justify-between font-mono text-[10px] text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <Calendar className="h-3 w-3" />
            {scheduledAt ? new Date(scheduledAt).toLocaleString("id-ID") : "Segera"}
          </span>
          <span>1080×1920</span>
        </div>
      </Panel>
    </div>
  );
}
