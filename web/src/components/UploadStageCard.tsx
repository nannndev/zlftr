import * as React from "react";
import {
  Bookmark,
  Check,
  Disc3,
  Eye,
  EyeOff,
  Film,
  Heart,
  MessageCircle,
  Play,
  RotateCcw,
  Share2,
  Upload,
  X,
} from "lucide-react";
import { ActionButton, Notice, Panel } from "@/components/ui/primitives";
import {
  MEDIA_STATUS_LABEL,
  MediaAsset,
  UploadProgressDetail,
  fetchMedia,
  formatBytes,
  formatDuration,
  retranscodeMedia,
} from "@/lib/api";
import { cn } from "@/lib/utils";

interface UploadStageCardProps {
  videoRef: React.RefObject<HTMLVideoElement>;
  activeMedia: MediaAsset | null;
  uploading: boolean;
  uploadProgress: number;
  uploadDetail: UploadProgressDetail | null;
  uploadingFile: File | null;
  localPreviewUrl: string | null;
  uploadError: string | null;
  hasCover: boolean;
  coverVersion: number;
  previewOverlay: boolean;
  onTogglePreviewOverlay: () => void;
  previewTitle: string;
  previewCaption: string;
  previewHashtags: string;
  previewHandle: string;
  onPickVideo: (file: File | undefined) => void;
  onCancelUpload: () => void;
  onDetachMedia: () => void;
  onOpenGallery: () => void;
  onMediaUpdated: (asset: MediaAsset) => void;
}

type LampStageState = "off" | "busy" | "on" | "failed";

interface PipelineStage {
  num: string;
  label: string;
  state: LampStageState;
}

function getPipelineStages(
  uploading: boolean,
  media: MediaAsset | null
): PipelineStage[] {
  if (uploading) {
    return [
      { num: "1", label: "Unggah", state: "busy" },
      { num: "2", label: "FFmpeg 9:16", state: "off" },
      { num: "3", label: "Tautan R2", state: "off" },
      { num: "4", label: "Siap tayang", state: "off" },
    ];
  }

  if (!media || media.status === "cleaned") {
    return [
      { num: "1", label: "Unggah", state: "off" },
      { num: "2", label: "FFmpeg 9:16", state: "off" },
      { num: "3", label: "Tautan R2", state: "off" },
      { num: "4", label: "Siap tayang", state: "off" },
    ];
  }

  switch (media.status) {
    case "uploaded":
    case "transcoding":
      return [
        { num: "1", label: "Unggah", state: "on" },
        { num: "2", label: "FFmpeg 9:16", state: "busy" },
        { num: "3", label: "Tautan R2", state: "off" },
        { num: "4", label: "Siap tayang", state: "off" },
      ];
    case "staging":
      return [
        { num: "1", label: "Unggah", state: "on" },
        { num: "2", label: "FFmpeg 9:16", state: "on" },
        { num: "3", label: "Tautan R2", state: "busy" },
        { num: "4", label: "Siap tayang", state: "off" },
      ];
    case "ready":
      return [
        { num: "1", label: "Unggah", state: "on" },
        { num: "2", label: "FFmpeg 9:16", state: "on" },
        { num: "3", label: "Tautan R2", state: "on" },
        { num: "4", label: "Siap tayang", state: "on" },
      ];
    case "failed":
      return [
        { num: "1", label: "Unggah", state: "on" },
        { num: "2", label: "FFmpeg 9:16", state: "failed" },
        { num: "3", label: "Tautan R2", state: "off" },
        { num: "4", label: "Siap tayang", state: "off" },
      ];
  }
}

function formatMBValue(bytes: number): string {
  return (Math.max(0, bytes) / (1024 * 1024)).toFixed(1);
}

function formatTransferRate(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) return "-- MB/dtk";
  if (bytesPerSec < 1024 * 1024) {
    return `${Math.round(bytesPerSec / 1024)} KB/dtk`;
  }
  return `${(bytesPerSec / (1024 * 1024)).toFixed(1)} MB/dtk`;
}

function formatEta(etaSec: number, pct: number): string {
  if (pct >= 100) return "Menyelesaikan...";
  if (!Number.isFinite(etaSec) || etaSec <= 0) return "Menghitung...";
  const rounded = Math.max(1, Math.ceil(etaSec));
  if (rounded < 60) return `~${rounded} dtk`;
  const m = Math.floor(rounded / 60);
  const s = rounded % 60;
  return s > 0 ? `~${m}m ${s}d` : `~${m} mnt`;
}

function extractFormatBadge(filename?: string): string {
  if (!filename) return "VIDEO";
  const match = /\.([a-zA-Z0-9]{2,5})$/.exec(filename.trim());
  return match ? match[1].toUpperCase() : "VIDEO";
}

export function UploadStageCard({
  videoRef,
  activeMedia,
  uploading,
  uploadProgress,
  uploadDetail,
  uploadingFile,
  localPreviewUrl,
  uploadError,
  hasCover,
  coverVersion,
  previewOverlay,
  onTogglePreviewOverlay,
  previewTitle,
  previewCaption,
  previewHashtags,
  previewHandle,
  onPickVideo,
  onCancelUpload,
  onDetachMedia,
  onOpenGallery,
  onMediaUpdated,
}: UploadStageCardProps) {
  const [dragging, setDragging] = React.useState(false);
  const dragDepthRef = React.useRef(0);
  const [retranscoding, setRetranscoding] = React.useState(false);
  const [retranscodeErr, setRetranscodeErr] = React.useState<string | null>(null);
  const [streamFallback, setStreamFallback] = React.useState(false);
  const [intrinsicMeta, setIntrinsicMeta] = React.useState<{
    width?: number;
    height?: number;
    duration?: number;
  }>({});
  const [videoPaused, setVideoPaused] = React.useState(true);

  const mediaId = activeMedia?.id;
  const mediaStatus = activeMedia?.status;

  React.useEffect(() => {
    setStreamFallback(false);
    setIntrinsicMeta({});
    setRetranscodeErr(null);
    setVideoPaused(true);
  }, [mediaId]);

  React.useEffect(() => {
    if (mediaStatus === "ready") {
      setStreamFallback(false);
    }
  }, [mediaStatus]);

  function handleDragEnter(e: React.DragEvent) {
    e.preventDefault();
    if (uploading) return;
    dragDepthRef.current += 1;
    setDragging(true);
  }

  function handleDragOver(e: React.DragEvent) {
    e.preventDefault();
    if (!uploading && !dragging) setDragging(true);
  }

  function handleDragLeave(e: React.DragEvent) {
    e.preventDefault();
    dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
    if (dragDepthRef.current === 0) {
      setDragging(false);
    }
  }

  function handleDrop(e: React.DragEvent) {
    e.preventDefault();
    dragDepthRef.current = 0;
    setDragging(false);
    if (uploading) return;
    const file = e.dataTransfer.files?.[0];
    if (file) onPickVideo(file);
  }

  async function handleRetranscode() {
    if (!activeMedia || retranscoding) return;
    setRetranscodeErr(null);
    setRetranscoding(true);
    try {
      await retranscodeMedia(activeMedia.id);
      const fresh = await fetchMedia(activeMedia.id);
      onMediaUpdated(fresh);
    } catch (err) {
      setRetranscodeErr(
        err instanceof Error ? err.message : "Gagal memproses ulang video."
      );
    } finally {
      setRetranscoding(false);
    }
  }

  function togglePreviewPlayback() {
    const el = videoRef.current;
    if (!el) return;
    if (el.paused) {
      void el.play().catch(() => {});
    } else {
      el.pause();
    }
  }

  // SVG circular progress ring geometry
  const radius = 46;
  const circumference = 2 * Math.PI * radius;
  const clampedPct = Math.min(100, Math.max(0, uploadProgress));
  const strokeOffset = circumference - (clampedPct / 100) * circumference;

  const totalBytes = uploadDetail?.total || uploadingFile?.size || 0;
  const loadedBytes =
    uploadDetail?.loaded ?? Math.round((clampedPct / 100) * totalBytes);

  const stages = getPipelineStages(uploading, activeMedia);
  const showPipeline = uploading || !!activeMedia;

  const resWidth = activeMedia?.width || intrinsicMeta.width;
  const resHeight = activeMedia?.height || intrinsicMeta.height;
  const durationSec = activeMedia?.duration_sec || intrinsicMeta.duration;
  const formatBadge = extractFormatBadge(activeMedia?.original_filename);
  const isCleaned = activeMedia?.status === "cleaned";

  const videoSrc =
    activeMedia && !isCleaned
      ? streamFallback && localPreviewUrl
        ? localPreviewUrl
        : `/api/media/${activeMedia.id}/stream`
      : undefined;

  return (
    <div className="mx-auto w-full max-w-[272px] lg:max-w-none">
      {/* Bingkai 9:16: dropzone magnetis, HUD unggah langsung, dan pemutar pratinjau */}
      <div
        data-tour="video"
        onDragEnter={handleDragEnter}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onDrop={handleDrop}
        className={cn(
          "relative aspect-[9/16] overflow-hidden rounded-xl border-2 bg-card transition-all duration-200",
          dragging
            ? "drop-magnetic border-foreground"
            : activeMedia || uploading
              ? "border-border"
              : "border-dashed border-border hover:border-foreground/60"
        )}
      >
        {uploading ? (
          <div className="relative flex h-full w-full flex-col justify-between overflow-hidden bg-black text-white">
            {/* Pratinjau blob lokal seketika di balik kaca gelap */}
            {localPreviewUrl && (
              <video
                src={localPreviewUrl}
                muted
                autoPlay
                loop
                playsInline
                aria-hidden
                className="pointer-events-none absolute inset-0 h-full w-full scale-[1.02] object-cover opacity-45 blur-[1.5px]"
              />
            )}
            <div
              aria-hidden
              className="pointer-events-none absolute inset-0 bg-gradient-to-b from-black/70 via-black/65 to-black/85 backdrop-blur-[2px]"
            />

            {/* Header chip nama file yang sedang diunggah */}
            <div className="relative z-10 flex items-center justify-between gap-2 px-3.5 pt-3.5">
              <span className="inline-flex items-center gap-1.5 rounded bg-white/15 px-2 py-0.5 text-[11px] font-semibold tracking-wide text-white backdrop-blur-sm">
                <span className="lamp lamp-busy lamp-pulse h-2.5 w-2.5 rounded-full border" />
                UNGGAH
              </span>
              {uploadingFile && (
                <span
                  title={uploadingFile.name}
                  className="min-w-0 truncate text-xs text-white/75"
                >
                  {uploadingFile.name}
                </span>
              )}
            </div>

            {/* Cincin progres SVG melingkar + angka papan skor */}
            <div className="relative z-10 flex flex-col items-center justify-center px-5">
              <div className="relative flex h-32 w-32 items-center justify-center">
                <svg
                  viewBox="0 0 112 112"
                  aria-hidden
                  className="h-full w-full -rotate-90"
                >
                  <circle
                    cx="56"
                    cy="56"
                    r={radius}
                    fill="none"
                    stroke="rgba(255,255,255,0.16)"
                    strokeWidth="6"
                  />
                  <circle
                    cx="56"
                    cy="56"
                    r={radius}
                    fill="none"
                    stroke="#ffffff"
                    strokeWidth="6"
                    strokeLinecap="round"
                    strokeDasharray={circumference}
                    strokeDashoffset={strokeOffset}
                    className="upload-ring-circle"
                  />
                </svg>
                <div className="absolute inset-0 flex flex-col items-center justify-center text-center">
                  <span className="score text-4xl text-white">
                    {clampedPct}%
                  </span>
                  <span className="mt-1 text-[11px] font-medium text-white/70">
                    {formatEta(uploadDetail?.etaSec ?? 0, clampedPct)}
                  </span>
                </div>
              </div>
            </div>

            {/* Bilah progres metalik, statistik transfer langsung, dan tombol Batalkan */}
            <div className="relative z-10 space-y-3 px-4 pb-4">
              <div
                role="progressbar"
                aria-label="Progres unggah video"
                aria-valuenow={clampedPct}
                aria-valuemin={0}
                aria-valuemax={100}
                className="h-2 w-full overflow-hidden rounded-full bg-white/15 ring-1 ring-white/20"
              >
                <div
                  className="metal-bar-fill h-full rounded-full"
                  style={{ width: `${Math.max(3, clampedPct)}%` }}
                />
              </div>

              <div className="flex items-center justify-between gap-2 text-[11px] tabular-nums text-white/85">
                <span>
                  {formatMBValue(loadedBytes)} / {formatMBValue(totalBytes)} MB
                </span>
                <span>{formatTransferRate(uploadDetail?.bytesPerSec ?? 0)}</span>
              </div>

              <button
                type="button"
                onClick={onCancelUpload}
                className="flex h-8 w-full items-center justify-center gap-1.5 rounded-md border border-white/25 bg-white/10 text-xs font-medium text-white transition hover:bg-white/20"
              >
                <X className="h-3.5 w-3.5" />
                Batalkan
              </button>
            </div>
          </div>
        ) : activeMedia ? (
          isCleaned ? (
            <div className="flex h-full flex-col items-center justify-center gap-3 px-6 text-center">
              <p className="text-sm font-medium text-muted-foreground">
                File video sudah dihapus dari server.
              </p>
              <label className="metal inline-flex h-9 cursor-pointer items-center justify-center gap-2 rounded-md px-3.5 text-[13px] font-medium">
                <Upload className="h-4 w-4" />
                Pilih video baru
                <VideoFileInput onPick={onPickVideo} />
              </label>
            </div>
          ) : (
            <div className="relative h-full w-full bg-black">
              <video
                ref={videoRef}
                key={activeMedia.id}
                src={videoSrc}
                poster={
                  hasCover
                    ? `/api/media/${activeMedia.id}/cover?t=${coverVersion}`
                    : undefined
                }
                controls={!previewOverlay}
                playsInline
                preload="metadata"
                onPlay={() => setVideoPaused(false)}
                onPause={() => setVideoPaused(true)}
                onLoadedMetadata={(e) => {
                  const el = e.currentTarget;
                  setIntrinsicMeta({
                    width: el.videoWidth || undefined,
                    height: el.videoHeight || undefined,
                    duration:
                      Number.isFinite(el.duration) && el.duration > 0
                        ? el.duration
                        : undefined,
                  });
                }}
                onError={() => {
                  if (localPreviewUrl && !streamFallback) {
                    setStreamFallback(true);
                  }
                }}
                className="h-full w-full object-contain"
              />

              {/* Overlay zona aman 9:16 & pratinjau caption langsung */}
              {previewOverlay && (
                <div
                  onClick={togglePreviewPlayback}
                  role="button"
                  tabIndex={0}
                  aria-label={
                    videoPaused
                      ? "Putar video di mode pratinjau tampilan"
                      : "Jeda video di mode pratinjau tampilan"
                  }
                  onKeyDown={(e) => {
                    if (e.key === " " || e.key === "Enter") {
                      e.preventDefault();
                      togglePreviewPlayback();
                    }
                  }}
                  className="absolute inset-0 flex cursor-pointer flex-col justify-between bg-gradient-to-b from-black/45 via-transparent to-black/80 text-white"
                >
                  {/* Batas zona aman atas */}
                  <div className="mx-3 mt-2.5 flex items-center justify-between border-b border-dashed border-white/40 pb-1.5 text-[10px] font-medium uppercase tracking-wider text-white/80">
                    <span>Zona aman 9:16</span>
                    <span>Reels • TikTok • Shorts</span>
                  </div>

                  {/* Indikator putar tengah saat dijeda */}
                  {videoPaused && (
                    <div className="pointer-events-none mx-auto flex h-11 w-11 items-center justify-center rounded-full border border-white/30 bg-black/50 text-white backdrop-blur-sm">
                      <Play className="ml-0.5 h-5 w-5 fill-current" />
                    </div>
                  )}

                  {/* Rel kanan tombol platform + teks caption bawah */}
                  <div className="relative flex items-end justify-between gap-2 px-3 pb-3.5 pt-8">
                    <div className="min-w-0 flex-1 space-y-1 pr-2 text-left drop-shadow-[0_1px_2px_rgba(0,0,0,0.9)]">
                      <p className="truncate text-xs font-semibold text-white">
                        @{previewHandle}
                      </p>
                      <p className="line-clamp-2 text-[13px] font-semibold leading-snug text-white">
                        {previewTitle.trim() || "Judul video tampil di sini"}
                      </p>
                      {previewCaption.trim() && (
                        <p className="line-clamp-3 whitespace-pre-line text-xs leading-relaxed text-white/90">
                          {previewCaption.trim()}
                        </p>
                      )}
                      {previewHashtags.trim() && (
                        <p className="line-clamp-1 text-xs font-medium text-white/80">
                          {previewHashtags.trim()}
                        </p>
                      )}
                    </div>

                    {/* Panduan zona tombol kanan */}
                    <div
                      aria-hidden
                      className="flex w-10 shrink-0 flex-col items-center gap-2.5 rounded-lg border border-dashed border-white/40 bg-black/35 py-2.5 text-white/80 backdrop-blur-[1px]"
                    >
                      <Heart className="h-4 w-4" />
                      <MessageCircle className="h-4 w-4" />
                      <Bookmark className="h-4 w-4" />
                      <Share2 className="h-4 w-4" />
                      <Disc3 className="h-4 w-4" />
                    </div>
                  </div>
                </div>
              )}
            </div>
          )
        ) : (
          <label className="group flex h-full cursor-pointer flex-col items-center justify-center gap-3.5 px-6 text-center transition-colors focus-within:bg-muted/70 hover:bg-muted/60">
            <span className="panel flex h-12 w-12 items-center justify-center rounded-full border border-border transition-transform duration-200 group-hover:scale-105">
              <Upload className="h-5 w-5" />
            </span>
            <div className="space-y-1">
              <span className="block font-semibold">
                Pilih atau jatuhkan video
              </span>
              <span className="block text-[13px] leading-relaxed text-muted-foreground">
                MP4, MOV, M4V, WebM, atau MKV. Ukuran disesuaikan ke 9:16
                otomatis.
              </span>
            </div>
            <span className="rounded border border-border bg-background/80 px-2.5 py-1 text-[11px] font-medium text-muted-foreground">
              Bingkai vertikal 1080×1920
            </span>
            <VideoFileInput onPick={onPickVideo} />
          </label>
        )}

        {/* Lapisan sorotan saat menyeret file ke atas bingkai */}
        {dragging && !uploading && (
          <div className="pointer-events-none absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 bg-background/85 px-6 text-center backdrop-blur-sm">
            <Upload className="h-7 w-7" />
            <span className="text-sm font-semibold">
              {activeMedia
                ? "Lepaskan untuk mengganti video"
                : "Lepaskan video untuk mengunggah"}
            </span>
          </div>
        )}
      </div>

      {/* Bilah aksi cepat di bawah bingkai 9:16: Galeri & Pratinjau tampilan */}
      {!uploading && (
        <div className="mt-2.5 flex flex-wrap gap-2">
          <ActionButton
            tone="outline"
            compact
            className="flex-1"
            onClick={onOpenGallery}
          >
            <Film className="h-3.5 w-3.5" />
            Pilih dari galeri
          </ActionButton>
          {activeMedia && !isCleaned && (
            <ActionButton
              tone={previewOverlay ? "solid" : "outline"}
              compact
              aria-pressed={previewOverlay}
              onClick={onTogglePreviewOverlay}
              title="Tampilkan panduan zona aman 9:16 dan pratinjau teks di atas video"
            >
              {previewOverlay ? (
                <EyeOff className="h-3.5 w-3.5" />
              ) : (
                <Eye className="h-3.5 w-3.5" />
              )}
              Pratinjau tampilan
            </ActionButton>
          )}
        </div>
      )}

      {/* Stepper 4 tahap menggunakan lampu juri angkat besi */}
      {showPipeline && (
        <Panel className="mt-3 p-3 enter">
          <div className="mb-2.5 flex items-center justify-between gap-2">
            <span className="text-xs font-medium text-muted-foreground">
              Tahap kesiapan video
            </span>
            <span
              className={cn(
                "text-xs font-semibold",
                activeMedia?.status === "failed"
                  ? "text-nolift"
                  : activeMedia?.status === "ready"
                    ? "text-foreground"
                    : "text-muted-foreground"
              )}
            >
              {uploading
                ? `Mengunggah ${clampedPct}%`
                : activeMedia
                  ? MEDIA_STATUS_LABEL[activeMedia.status]
                  : ""}
            </span>
          </div>

          <ol
            aria-label="Tahap pemrosesan video"
            className="grid grid-cols-4 gap-1.5"
          >
            {stages.map((stage, idx) => {
              const prevDone = idx === 0 || stages[idx - 1].state === "on";
              return (
                <li
                  key={stage.num}
                  className="relative flex flex-col items-center text-center"
                >
                  {idx > 0 && (
                    <span
                      aria-hidden
                      className={cn(
                        " absolute -left-1/2 top-2.5 h-0.5 w-full -translate-y-1/2 rounded-full",
                        stage.state === "on"
                          ? "bg-foreground"
                          : stage.state === "busy" && prevDone
                            ? "stage-track-busy"
                            : "bg-border"
                      )}
                    />
                  )}
                  <span
                    aria-hidden
                    style={{
                      animationDelay:
                        stage.state === "on" ? `${idx * 70}ms` : undefined,
                    }}
                    className={cn(
                      "lamp relative z-10 flex h-5 w-5 items-center justify-center rounded-full text-[10px] font-bold",
                      stage.state === "on" && "lamp-on light-on text-neutral-900",
                      stage.state === "busy" && "lamp-busy lamp-pulse text-white",
                      stage.state === "failed" && "lamp-failed light-on"
                    )}
                  >
                    {stage.state === "on" ? (
                      <Check className="h-3 w-3" strokeWidth={3} />
                    ) : stage.state === "failed" ? (
                      <X className="h-3 w-3" strokeWidth={3} />
                    ) : null}
                  </span>
                  <span
                    className={cn(
                      "mt-1.5 text-[11px] leading-tight",
                      stage.state === "on" || stage.state === "busy"
                        ? "font-medium text-foreground"
                        : stage.state === "failed"
                          ? "font-semibold text-nolift"
                          : "text-muted-foreground"
                    )}
                  >
                    {stage.num}. {stage.label}
                  </span>
                </li>
              );
            })}
          </ol>

          {activeMedia?.status === "failed" && (
            <div className="mt-3 space-y-2 border-t border-border pt-2.5">
              {activeMedia.error_message && (
                <p className="break-words text-xs text-nolift">
                  {activeMedia.error_message}
                </p>
              )}
              {retranscodeErr && (
                <p className="break-words text-xs text-nolift">
                  {retranscodeErr}
                </p>
              )}
              <ActionButton
                tone="outline"
                compact
                disabled={retranscoding}
                onClick={handleRetranscode}
                className="w-full"
              >
                <RotateCcw className="h-3.5 w-3.5" />
                {retranscoding ? "Memproses ulang..." : "Proses ulang"}
              </ActionButton>
            </div>
          )}
        </Panel>
      )}

      {/* Chip metadata lampiran video lengkap + aksi Ganti / Lepas */}
      {activeMedia && !uploading && (
        <Panel className="mt-2.5 p-3 text-[13px] enter">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5">
                <span className="shrink-0 rounded bg-foreground px-1.5 py-0.5 text-[10px] font-bold tracking-wider text-background">
                  {formatBadge}
                </span>
                <p
                  title={activeMedia.original_filename}
                  className="min-w-0 truncate font-medium"
                >
                  {activeMedia.original_filename}
                </p>
              </div>

              <div className="mt-2 flex flex-wrap gap-1.5 text-[11px] tabular-nums text-muted-foreground">
                {resWidth && resHeight ? (
                  <span className="rounded bg-muted px-1.5 py-0.5 font-medium text-foreground">
                    {resWidth}×{resHeight}
                  </span>
                ) : null}
                {durationSec ? (
                  <span className="rounded bg-muted px-1.5 py-0.5">
                    {formatDuration(durationSec)}
                  </span>
                ) : null}
                {activeMedia.file_size_bytes ? (
                  <span className="rounded bg-muted px-1.5 py-0.5">
                    {formatBytes(activeMedia.file_size_bytes)}
                  </span>
                ) : null}
                <span
                  className={cn(
                    "rounded px-1.5 py-0.5",
                    activeMedia.r2_public_url
                      ? "bg-foreground/10 font-medium text-foreground"
                      : "bg-muted"
                  )}
                >
                  {activeMedia.r2_public_url
                    ? "R2 siap"
                    : activeMedia.status === "staging"
                      ? "Menautkan R2"
                      : "File lokal"}
                </span>
              </div>
            </div>
          </div>

          <div className="mt-2.5 flex items-center justify-end gap-3 border-t border-border pt-2 text-xs">
            <label className="relative cursor-pointer rounded font-medium text-foreground underline underline-offset-4 hover:opacity-80 focus-within:outline focus-within:outline-2 focus-within:outline-ring">
              Ganti
              <VideoFileInput onPick={onPickVideo} />
            </label>
            <button
              type="button"
              onClick={onDetachMedia}
              className="rounded font-medium text-muted-foreground underline underline-offset-4 hover:text-foreground"
            >
              Lepas
            </button>
          </div>
        </Panel>
      )}

      {uploadError && (
        <Notice
          className="mt-3"
          message={{ kind: "err", text: uploadError }}
        />
      )}
    </div>
  );
}

export function VideoFileInput({
  onPick,
}: {
  onPick: (file: File | undefined) => void;
}) {
  return (
    <input
      type="file"
      accept="video/mp4,video/quicktime,video/webm,.mkv,.m4v"
      className="sr-only"
      onChange={(e) => {
        onPick(e.target.files?.[0]);
        e.target.value = "";
      }}
    />
  );
}
