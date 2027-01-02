import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  BookmarkPlus,
  Camera,
  Check,
  ImagePlus,
  Search,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import {
  ActionButton,
  Dialog,
  Field,
  FieldInput,
  FieldSelect,
  FieldTextarea,
  Notice,
  NoticeMessage,
  PageHeader,
  Panel,
  Segmented,
  Skeleton,
} from "@/components/ui/primitives";
import { PlatformIcon } from "@/components/PlatformIcon";
import { UploadStageCard } from "@/components/UploadStageCard";
import {
  Account,
  CaptionPreset,
  MediaAsset,
  MediaLibraryItem,
  PLATFORM_LABEL,
  PlatformName,
  UploadProgressDetail,
  captureMediaCoverFrame,
  createPost,
  createPreset,
  deleteMediaCover,
  deletePreset,
  fetchMedia,
  fetchMediaLibrary,
  fetchPresets,
  formatBytes,
  formatDuration,
  titleFromFilename,
  uploadMediaCoverFile,
  uploadMediaWithProgress,
} from "@/lib/api";
import { cn } from "@/lib/utils";

// Pilihan pertama adalah bawaan
const AUDIENCE: Record<
  PlatformName,
  { option: string; choices: { value: string; label: string }[] }
> = {
  instagram: {
    option: "share_to_feed",
    choices: [
      { value: "feed", label: "Reels dan feed" },
      { value: "reels", label: "Reels saja" },
    ],
  },
  tiktok: {
    option: "privacy_level",
    choices: [
      { value: "SELF_ONLY", label: "Hanya saya" },
      { value: "MUTUAL_FOLLOW_FRIENDS", label: "Teman" },
      { value: "PUBLIC_TO_EVERYONE", label: "Semua orang" },
    ],
  },
  youtube: {
    option: "privacy_status",
    choices: [
      { value: "public", label: "Publik" },
      { value: "unlisted", label: "Tidak publik" },
      { value: "private", label: "Pribadi" },
    ],
  },
};

const YOUTUBE_TITLE_LIMIT = 100;
const CAPTION_CHAR_LIMIT = 2200;

function countHashtags(raw: string): number {
  const matches = raw.match(/#[\p{L}\p{N}_]+/gu);
  return matches ? matches.length : 0;
}

interface ComposerTabProps {
  loading: boolean;
  accounts: Account[];
  activeMedia: MediaAsset | null;
  mediaLibrary?: MediaLibraryItem[];
  onMediaChange: (asset: MediaAsset | null) => void;
  onPostCreated: () => void;
  onGoAccounts: () => void;
}

export function ComposerTab({
  loading,
  accounts,
  activeMedia,
  mediaLibrary,
  onMediaChange,
  onPostCreated,
  onGoAccounts,
}: ComposerTabProps) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const uploadAbortRef = useRef<AbortController | null>(null);
  const localPreviewUrlRef = useRef<string | null>(null);

  const [uploadProgress, setUploadProgress] = useState<number>(0);
  const [uploadDetail, setUploadDetail] = useState<UploadProgressDetail | null>(null);
  const [uploadingFile, setUploadingFile] = useState<File | null>(null);
  const [localPreviewUrl, setLocalPreviewUrl] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);

  // Pratinjau zona aman 9:16
  const [previewOverlay, setPreviewOverlay] = useState(false);

  // Sampul / Thumbnail (Cover)
  const [hasCover, setHasCover] = useState<boolean>(Boolean(activeMedia?.has_cover));
  const [coverVersion, setCoverVersion] = useState<number>(() => Date.now());
  const [coverBusy, setCoverBusy] = useState(false);
  const [coverNotice, setCoverNotice] = useState<NoticeMessage | null>(null);

  // Galeri pilih video
  const [galleryOpen, setGalleryOpen] = useState(false);
  const [galleryLoading, setGalleryLoading] = useState(false);
  const [galleryItems, setGalleryItems] = useState<MediaLibraryItem[]>([]);
  const [galleryQuery, setGalleryQuery] = useState("");

  // Form konten post
  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [hashtags, setHashtags] = useState("#reels #shorts");
  const [timing, setTiming] = useState<"now" | "later">("now");
  const [scheduledAt, setScheduledAt] = useState("");
  const [selectedAccountIds, setSelectedAccountIds] = useState<Record<string, boolean>>({});
  const [audience, setAudience] = useState<Record<string, string>>({});

  // Template caption & hashtag (Presets)
  const [presets, setPresets] = useState<CaptionPreset[]>([]);
  const [presetDialogOpen, setPresetDialogOpen] = useState(false);
  const [presetName, setPresetName] = useState("");
  const [presetBusy, setPresetBusy] = useState(false);
  const [presetNotice, setPresetNotice] = useState<NoticeMessage | null>(null);

  // Status pengiriman / simpan draf
  const [submitting, setSubmitting] = useState(false);
  const [savingDraft, setSavingDraft] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const activeAccounts = accounts.filter((a) => a.status === "active");

  const revokePreviewUrl = useCallback(() => {
    if (localPreviewUrlRef.current) {
      URL.revokeObjectURL(localPreviewUrlRef.current);
      localPreviewUrlRef.current = null;
    }
    setLocalPreviewUrl(null);
  }, []);

  useEffect(() => {
    return () => {
      uploadAbortRef.current?.abort();
      if (localPreviewUrlRef.current) {
        URL.revokeObjectURL(localPreviewUrlRef.current);
        localPreviewUrlRef.current = null;
      }
    };
  }, []);

  // Muat daftar template caption & hashtag
  useEffect(() => {
    let active = true;
    fetchPresets()
      .then((res) => {
        if (active && Array.isArray(res.presets)) {
          setPresets(res.presets);
        }
      })
      .catch(() => {
        // abaikan jika server belum siap
      });
    return () => {
      active = false;
    };
  }, []);

  // Judul awal dari nama file, tanpa menimpa yang sudah diketik
  const mediaId = activeMedia?.id;
  const mediaName = activeMedia?.original_filename;
  const mediaHasCover = activeMedia?.has_cover;

  useEffect(() => {
    if (mediaName) setTitle((prev) => prev || titleFromFilename(mediaName));
  }, [mediaId, mediaName]);

  useEffect(() => {
    setHasCover(Boolean(mediaHasCover));
    setCoverVersion(Date.now());
  }, [mediaId, mediaHasCover]);

  useEffect(() => {
    setCoverNotice(null);
    if (!mediaId) {
      setPreviewOverlay(false);
    }
  }, [mediaId]);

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

  // Muat video siap tayang saat dialog galeri dibuka
  useEffect(() => {
    if (!galleryOpen) return;
    const propReady = (mediaLibrary ?? []).filter((m) => m.status === "ready");
    if (propReady.length > 0) {
      setGalleryItems(propReady);
      return;
    }
    let active = true;
    setGalleryLoading(true);
    fetchMediaLibrary({ status: "ready" })
      .then((res) => {
        if (active) {
          setGalleryItems(res.media.filter((m) => m.status === "ready"));
        }
      })
      .catch(() => {
        if (active) setGalleryItems([]);
      })
      .finally(() => {
        if (active) setGalleryLoading(false);
      });
    return () => {
      active = false;
    };
  }, [galleryOpen, mediaLibrary]);

  async function handleVideoPick(file: File | undefined) {
    if (!file || uploading) return;
    setUploadError(null);
    setCoverNotice(null);

    revokePreviewUrl();
    const blobUrl = URL.createObjectURL(file);
    localPreviewUrlRef.current = blobUrl;
    setLocalPreviewUrl(blobUrl);
    setUploadingFile(file);

    const controller = new AbortController();
    uploadAbortRef.current = controller;

    setUploading(true);
    setUploadProgress(0);
    setUploadDetail({
      loaded: 0,
      total: file.size,
      bytesPerSec: 0,
      etaSec: 0,
    });

    try {
      const asset = await uploadMediaWithProgress(
        file,
        (pct, detail) => {
          setUploadProgress(pct);
          if (detail) setUploadDetail(detail);
        },
        { signal: controller.signal }
      );
      onMediaChange(asset);
    } catch (err) {
      const aborted =
        controller.signal.aborted ||
        (err instanceof DOMException && err.name === "AbortError");
      revokePreviewUrl();
      if (!aborted) {
        setUploadError(err instanceof Error ? err.message : "Upload gagal");
      }
    } finally {
      uploadAbortRef.current = null;
      setUploading(false);
      setUploadingFile(null);
      setUploadDetail(null);
    }
  }

  function handleCancelUpload() {
    uploadAbortRef.current?.abort();
  }

  function handleDetachMedia() {
    revokePreviewUrl();
    setPreviewOverlay(false);
    setCoverNotice(null);
    onMediaChange(null);
  }

  async function handleCoverFilePick(file: File | undefined) {
    if (!file || !activeMedia || coverBusy) return;
    setCoverNotice(null);
    setCoverBusy(true);
    try {
      await uploadMediaCoverFile(activeMedia.id, file);
      setHasCover(true);
      setCoverVersion(Date.now());
      onMediaChange({ ...activeMedia, has_cover: true });
      setCoverNotice({ kind: "ok", text: "Sampul khusus berhasil dipasang." });
    } catch (err) {
      setCoverNotice({
        kind: "err",
        text: err instanceof Error ? err.message : "Sampul gagal diunggah.",
      });
    } finally {
      setCoverBusy(false);
    }
  }

  async function handleCaptureCoverFrame() {
    if (!activeMedia || coverBusy) return;
    const rawTime = videoRef.current?.currentTime ?? 0;
    const offsetSec = Number.isFinite(rawTime) && rawTime >= 0 ? Number(rawTime.toFixed(2)) : 0;
    setCoverNotice(null);
    setCoverBusy(true);
    try {
      await captureMediaCoverFrame(activeMedia.id, offsetSec);
      setHasCover(true);
      setCoverVersion(Date.now());
      onMediaChange({ ...activeMedia, has_cover: true });
      setCoverNotice({
        kind: "ok",
        text: `Frame pada ${formatDuration(offsetSec || 0.1)} dijadikan sampul.`,
      });
    } catch (err) {
      setCoverNotice({
        kind: "err",
        text:
          err instanceof Error
            ? err.message
            : "Gagal mengambil frame dari video.",
      });
    } finally {
      setCoverBusy(false);
    }
  }

  async function handleDeleteCover() {
    if (!activeMedia || coverBusy) return;
    setCoverNotice(null);
    setCoverBusy(true);
    try {
      await deleteMediaCover(activeMedia.id);
      setHasCover(false);
      setCoverVersion(Date.now());
      onMediaChange({ ...activeMedia, has_cover: false });
      setCoverNotice({ kind: "ok", text: "Sampul dihapus." });
    } catch (err) {
      setCoverNotice({
        kind: "err",
        text: err instanceof Error ? err.message : "Sampul gagal dihapus.",
      });
    } finally {
      setCoverBusy(false);
    }
  }

  function handleApplyPreset(preset: CaptionPreset) {
    setCaption(preset.caption);
    setHashtags(preset.hashtags);
    setPresetNotice({
      kind: "ok",
      text: `Template "${preset.name}" diterapkan.`,
    });
  }

  async function handleCreatePreset(e: React.FormEvent) {
    e.preventDefault();
    const cleanName = presetName.trim();
    if (!cleanName || presetBusy) return;
    setPresetBusy(true);
    setPresetNotice(null);
    try {
      const created = await createPreset({
        name: cleanName,
        caption,
        hashtags,
      });
      setPresets((prev) => [created, ...prev]);
      setPresetName("");
      setPresetDialogOpen(false);
      setPresetNotice({
        kind: "ok",
        text: `Template "${created.name}" disimpan.`,
      });
    } catch (err) {
      setPresetNotice({
        kind: "err",
        text: err instanceof Error ? err.message : "Template gagal disimpan.",
      });
    } finally {
      setPresetBusy(false);
    }
  }

  async function handleDeletePreset(preset: CaptionPreset) {
    try {
      await deletePreset(preset.id);
      setPresets((prev) => prev.filter((p) => p.id !== preset.id));
    } catch (err) {
      setPresetNotice({
        kind: "err",
        text: err instanceof Error ? err.message : "Template gagal dihapus.",
      });
    }
  }

  function toggleAccount(id: string) {
    setSelectedAccountIds((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  const chosenAccounts = activeAccounts.filter((a) => selectedAccountIds[a.id]);

  const previewHandle = useMemo(() => {
    const first = chosenAccounts[0]?.display_name || activeAccounts[0]?.display_name;
    if (!first) return "kreator.zlftr";
    return first.replace(/^@/, "").trim().replace(/\s+/g, ".").toLowerCase();
  }, [chosenAccounts, activeAccounts]);

  const filteredGallery = useMemo(() => {
    const q = galleryQuery.trim().toLowerCase();
    if (!q) return galleryItems;
    return galleryItems.filter((item) =>
      item.original_filename.toLowerCase().includes(q)
    );
  }, [galleryItems, galleryQuery]);

  const titleLen = title.length;
  const captionLen = caption.length;
  const combinedCaptionLen =
    caption.trim() && hashtags.trim()
      ? caption.length + 1 + hashtags.length
      : caption.length + hashtags.length;
  const hashtagCount = useMemo(() => countHashtags(hashtags), [hashtags]);

  const canSaveDraft =
    !uploading &&
    !!activeMedia &&
    activeMedia.status !== "failed" &&
    activeMedia.status !== "cleaned" &&
    title.trim().length > 0;

  const missing = uploading
    ? "Tunggu sampai video selesai diunggah."
    : !activeMedia
      ? "Pilih video dulu."
      : activeMedia.status === "failed" || activeMedia.status === "cleaned"
        ? "Video ini tidak bisa dipakai. Pilih video lain."
        : !title.trim()
          ? "Isi judul dulu."
          : chosenAccounts.length === 0
            ? "Pilih minimal satu akun, atau simpan sebagai draf."
            : timing === "later" && !scheduledAt
              ? "Pilih tanggal dan jam tayang."
              : null;

  function buildTargets() {
    return chosenAccounts.map((acc) => {
      const { option, choices } = AUDIENCE[acc.platform];
      const value = audience[acc.id] ?? choices[0].value;
      const options = {
        [option]: option === "share_to_feed" ? value === "feed" : value,
      };
      return { account_id: acc.id, options };
    });
  }

  function resetComposerAfterSave() {
    revokePreviewUrl();
    setPreviewOverlay(false);
    setTitle("");
    setCaption("");
    setScheduledAt("");
    setTiming("now");
    // Mulai kosong lagi supaya post berikutnya tidak ikut terkirim ke akun yang salah
    setSelectedAccountIds({});
    setAudience({});
    onMediaChange(null);
    onPostCreated();
  }

  async function handleSaveDraft() {
    if (!activeMedia || !canSaveDraft || submitting || savingDraft) return;
    setSubmitError(null);
    setSavingDraft(true);
    try {
      const parsedDate =
        timing === "later" && scheduledAt ? new Date(scheduledAt) : new Date();
      const isoSchedule = Number.isNaN(parsedDate.getTime())
        ? new Date().toISOString()
        : parsedDate.toISOString();

      await createPost({
        media_asset_id: activeMedia.id,
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: isoSchedule,
        targets: buildTargets(),
        is_draft: true,
      });

      resetComposerAfterSave();
    } catch (err) {
      setSubmitError(
        err instanceof Error ? err.message : "Draf tidak tersimpan, coba lagi."
      );
    } finally {
      setSavingDraft(false);
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!activeMedia || missing || savingDraft) return;
    setSubmitError(null);
    if (timing === "later" && new Date(scheduledAt) <= new Date()) {
      setSubmitError("Jadwal sudah lewat. Pilih waktu yang akan datang.");
      return;
    }

    setSubmitting(true);
    try {
      const isoSchedule = (
        timing === "later" ? new Date(scheduledAt) : new Date()
      ).toISOString();

      await createPost({
        media_asset_id: activeMedia.id,
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: isoSchedule,
        targets: buildTargets(),
      });

      resetComposerAfterSave();
    } catch (err) {
      setSubmitError(
        err instanceof Error ? err.message : "Post tidak tersimpan, coba lagi."
      );
    } finally {
      setSubmitting(false);
    }
  }

  const busy = submitting || savingDraft;

  return (
    <>
      <form onSubmit={handleSubmit}>
        <PageHeader title="Buat post" />
        <div className="grid gap-8 lg:grid-cols-[minmax(0,308px)_minmax(0,1fr)]">
          {/* Kolom kiri: Panggung 9:16 + Lampiran Sampul */}
          <div className="space-y-3">
            <UploadStageCard
              videoRef={videoRef}
              activeMedia={activeMedia}
              uploading={uploading}
              uploadProgress={uploadProgress}
              uploadDetail={uploadDetail}
              uploadingFile={uploadingFile}
              localPreviewUrl={localPreviewUrl}
              uploadError={uploadError}
              hasCover={hasCover}
              coverVersion={coverVersion}
              previewOverlay={previewOverlay}
              onTogglePreviewOverlay={() => setPreviewOverlay((p) => !p)}
              previewTitle={title}
              previewCaption={caption}
              previewHashtags={hashtags}
              previewHandle={previewHandle}
              onPickVideo={handleVideoPick}
              onCancelUpload={handleCancelUpload}
              onDetachMedia={handleDetachMedia}
              onOpenGallery={() => {
                setGalleryQuery("");
                setGalleryOpen(true);
              }}
              onMediaUpdated={onMediaChange}
            />

            {/* Lampiran Sampul / Thumbnail (Cover) */}
            {activeMedia && !uploading && activeMedia.status !== "cleaned" && (
              <Panel className="mx-auto w-full max-w-[272px] p-3 lg:max-w-none enter">
                <div className="flex items-start gap-3">
                  <div className="relative aspect-[9/16] w-14 shrink-0 overflow-hidden rounded-md border border-border bg-muted">
                    {hasCover ? (
                      <img
                        key={coverVersion}
                        src={`/api/media/${activeMedia.id}/cover?t=${coverVersion}`}
                        alt="Sampul video"
                        onError={() => setHasCover(false)}
                        className="h-full w-full object-cover"
                      />
                    ) : (
                      <div className="flex h-full w-full flex-col items-center justify-center px-1 text-center text-[10px] leading-tight text-muted-foreground">
                        Otomatis
                      </div>
                    )}
                  </div>

                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold">Sampul video</span>
                      <span className="text-[11px] text-muted-foreground">
                        {hasCover ? "Terpasang" : "Belum dipilih"}
                      </span>
                    </div>

                    <p className="text-[12px] leading-snug text-muted-foreground">
                      Geser video ke momen terbaik lalu ambil frame, atau unggah
                      gambar sendiri.
                    </p>

                    <div className="flex flex-wrap gap-1.5 pt-0.5">
                      <button
                        type="button"
                        disabled={coverBusy}
                        onClick={handleCaptureCoverFrame}
                        className="inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-card px-2.5 text-xs font-medium text-foreground transition hover:bg-muted disabled:opacity-40"
                      >
                        <Camera className="h-3.5 w-3.5" />
                        Ambil frame saat ini
                      </button>

                      <label
                        className={cn(
                          "inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md border border-border bg-card px-2.5 text-xs font-medium text-foreground transition hover:bg-muted focus-within:outline focus-within:outline-2 focus-within:outline-ring",
                          coverBusy && "pointer-events-none opacity-40"
                        )}
                      >
                        <ImagePlus className="h-3.5 w-3.5" />
                        Unggah sampul
                        <input
                          type="file"
                          accept="image/jpeg,image/png,image/webp,.jpg,.jpeg,.png,.webp"
                          className="sr-only"
                          disabled={coverBusy}
                          onChange={(e) => {
                            handleCoverFilePick(e.target.files?.[0]);
                            e.target.value = "";
                          }}
                        />
                      </label>

                      {hasCover && (
                        <button
                          type="button"
                          disabled={coverBusy}
                          onClick={handleDeleteCover}
                          className="inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs font-medium text-muted-foreground transition hover:bg-muted hover:text-nolift disabled:opacity-40"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          Hapus sampul
                        </button>
                      )}
                    </div>
                  </div>
                </div>

                {coverNotice && (
                  <Notice
                    className="mt-2.5 py-2 text-xs"
                    message={coverNotice}
                    onClose={() => setCoverNotice(null)}
                  />
                )}
              </Panel>
            )}
          </div>

          {/* Kolom kanan: Judul, Template, Caption, Hashtag, Target Akun, Jadwal */}
          <div className="min-w-0 space-y-6">
            <div className="space-y-4">
              {/* Judul dengan indikator batas YouTube 100 karakter */}
              <div>
                <div className="mb-1.5 flex items-baseline justify-between gap-2">
                  <label
                    htmlFor="composer-title"
                    className="text-[13px] font-medium text-muted-foreground"
                  >
                    Judul
                  </label>
                  <span
                    className={cn(
                      "text-xs tabular-nums",
                      titleLen > YOUTUBE_TITLE_LIMIT
                        ? "font-semibold text-nolift"
                        : "text-muted-foreground"
                    )}
                  >
                    {titleLen}/{YOUTUBE_TITLE_LIMIT}
                    {titleLen > YOUTUBE_TITLE_LIMIT
                      ? " (melebihi batas judul YouTube)"
                      : " • YouTube"}
                  </span>
                </div>
                <FieldInput
                  id="composer-title"
                  placeholder="Dipakai sebagai judul di YouTube Shorts"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                />
              </div>

              {/* Bilah Template Caption & Hashtag */}
              <div className="rounded-lg border border-border bg-card/70 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                    <Sparkles className="h-3.5 w-3.5" />
                    Template caption & hashtag
                  </span>
                  <button
                    type="button"
                    disabled={!caption.trim() && !hashtags.trim()}
                    onClick={() => {
                      setPresetNotice(null);
                      setPresetDialogOpen(true);
                    }}
                    className="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium text-foreground transition hover:bg-muted disabled:pointer-events-none disabled:opacity-40"
                  >
                    <BookmarkPlus className="h-3.5 w-3.5" />
                    Simpan template
                  </button>
                </div>

                {presets.length > 0 ? (
                  <ul className="mt-2 flex flex-wrap gap-1.5">
                    {presets.map((preset) => (
                      <li
                        key={preset.id}
                        className="inline-flex max-w-full items-center rounded-md border border-border bg-background text-xs"
                      >
                        <button
                          type="button"
                          onClick={() => handleApplyPreset(preset)}
                          title={`Terapkan template "${preset.name}"`}
                          className="truncate px-2.5 py-1 font-medium text-foreground transition hover:bg-muted"
                        >
                          {preset.name}
                        </button>
                        <button
                          type="button"
                          onClick={() => handleDeletePreset(preset)}
                          aria-label={`Hapus template ${preset.name}`}
                          className="border-l border-border px-1.5 py-1 text-muted-foreground transition hover:bg-muted hover:text-nolift"
                        >
                          <X className="h-3 w-3" />
                        </button>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="mt-1.5 text-xs text-muted-foreground">
                    Belum ada template tersimpan. Tulis caption & hashtag lalu
                    simpan agar bisa dipakai lagi dalam 1 klik.
                  </p>
                )}

                {presetNotice && (
                  <Notice
                    className="mt-2.5 py-2 text-xs"
                    message={presetNotice}
                    onClose={() => setPresetNotice(null)}
                  />
                )}
              </div>

              {/* Caption dengan penghitung karakter batas IG/TikTok 2.200 */}
              <div>
                <div className="mb-1.5 flex items-baseline justify-between gap-2">
                  <label
                    htmlFor="composer-caption"
                    className="text-[13px] font-medium text-muted-foreground"
                  >
                    Caption
                  </label>
                  <span
                    className={cn(
                      "text-xs tabular-nums",
                      combinedCaptionLen > CAPTION_CHAR_LIMIT
                        ? "font-semibold text-nolift"
                        : combinedCaptionLen > 1950
                          ? "font-medium text-foreground"
                          : "text-muted-foreground"
                    )}
                  >
                    {captionLen.toLocaleString("id-ID")}/
                    {CAPTION_CHAR_LIMIT.toLocaleString("id-ID")}
                    {combinedCaptionLen > CAPTION_CHAR_LIMIT
                      ? " (total caption + hashtag melebihi 2.200)"
                      : " • IG & TikTok"}
                  </span>
                </div>
                <FieldTextarea
                  id="composer-caption"
                  placeholder="Ceritakan konteks singkat video ini..."
                  value={caption}
                  onChange={(e) => setCaption(e.target.value)}
                />
              </div>

              {/* Hashtag dengan penghitung jumlah tag */}
              <div>
                <div className="mb-1.5 flex items-baseline justify-between gap-2">
                  <label
                    htmlFor="composer-hashtags"
                    className="text-[13px] font-medium text-muted-foreground"
                  >
                    Hashtag
                  </label>
                  <span
                    className={cn(
                      "text-xs tabular-nums",
                      hashtagCount > 30
                        ? "font-semibold text-nolift"
                        : "text-muted-foreground"
                    )}
                  >
                    {hashtagCount} hashtag
                    {hashtagCount > 30
                      ? " (maks 30 di Instagram)"
                      : hashtagCount > 5
                        ? " • 3–5 tag biasanya paling fokus"
                        : ""}
                  </span>
                </div>
                <FieldInput
                  id="composer-hashtags"
                  placeholder="#reels #shorts #angkatbesi"
                  value={hashtags}
                  onChange={(e) => setHashtags(e.target.value)}
                />
              </div>
            </div>

            <fieldset data-tour="targets" className="min-w-0">
              <legend className="mb-2 text-[13px] font-medium text-muted-foreground">
                Tayang di
              </legend>
              {loading ? (
                <Skeleton className="h-32" />
              ) : activeAccounts.length === 0 ? (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-border p-4">
                  <p className="text-sm text-muted-foreground">
                    Belum ada akun yang terhubung. Anda tetap bisa menyimpan
                    post sebagai draf.
                  </p>
                  <ActionButton tone="outline" compact onClick={onGoAccounts}>
                    Hubungkan akun
                  </ActionButton>
                </div>
              ) : (
                <ul className="divide-y divide-border rounded-lg border border-border bg-card">
                  {activeAccounts.map((acc) => {
                    const on = !!selectedAccountIds[acc.id];
                    return (
                      <li
                        key={acc.id}
                        className="flex min-h-14 flex-wrap items-center gap-x-3 gap-y-2 px-4 py-2"
                      >
                        <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 py-1">
                          <input
                            type="checkbox"
                            checked={on}
                            onChange={() => toggleAccount(acc.id)}
                            className="h-4 w-4 shrink-0 accent-foreground"
                          />
                          <PlatformIcon
                            platform={acc.platform}
                            className="h-6 w-6"
                          />
                          <span className="min-w-0">
                            <span className="block text-sm font-medium">
                              {PLATFORM_LABEL[acc.platform]}
                            </span>
                            <span className="block truncate text-[13px] text-muted-foreground">
                              {acc.display_name}
                            </span>
                          </span>
                        </label>
                        {on && (
                          <FieldSelect
                            aria-label={`Siapa yang bisa melihat di ${PLATFORM_LABEL[acc.platform]} ${acc.display_name}`}
                            className="w-36"
                            value={
                              audience[acc.id] ??
                              AUDIENCE[acc.platform].choices[0].value
                            }
                            onChange={(e) =>
                              setAudience((prev) => ({
                                ...prev,
                                [acc.id]: e.target.value,
                              }))
                            }
                          >
                            {AUDIENCE[acc.platform].choices.map((c) => (
                              <option key={c.value} value={c.value}>
                                {c.label}
                              </option>
                            ))}
                          </FieldSelect>
                        )}
                      </li>
                    );
                  })}
                </ul>
              )}
            </fieldset>

            <div
              data-tour="timing"
              className="flex flex-wrap items-center gap-3"
            >
              <Segmented
                label="Waktu tayang"
                value={timing}
                onChange={setTiming}
                options={[
                  { value: "now", label: "Sekarang" },
                  { value: "later", label: "Jadwalkan" },
                ]}
              />
              {timing === "later" && (
                <FieldInput
                  type="datetime-local"
                  aria-label="Tanggal dan jam tayang"
                  className="w-auto"
                  value={scheduledAt}
                  onChange={(e) => setScheduledAt(e.target.value)}
                />
              )}
            </div>

            {submitError && (
              <Notice message={{ kind: "err", text: submitError }} />
            )}

            <div className="flex flex-wrap items-center gap-3 border-t border-border pt-6">
              <ActionButton type="submit" disabled={busy || !!missing}>
                {submitting
                  ? "Menyimpan..."
                  : timing === "later"
                    ? "Jadwalkan"
                    : "Tayangkan sekarang"}
              </ActionButton>
              <ActionButton
                tone="outline"
                disabled={busy || !canSaveDraft}
                onClick={handleSaveDraft}
              >
                {savingDraft ? "Menyimpan draf..." : "Simpan draf"}
              </ActionButton>
              <p className="text-sm text-muted-foreground">
                {missing ?? `Dikirim ke ${chosenAccounts.length} akun.`}
              </p>
            </div>
          </div>
        </div>
      </form>

      {/* Dialog Pilih Video dari Galeri */}
      {galleryOpen && (
        <Dialog
          title="Pilih video dari galeri"
          onClose={() => setGalleryOpen(false)}
          className="max-w-2xl"
        >
          <div className="space-y-4">
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-muted-foreground" />
              <FieldInput
                data-autofocus
                type="search"
                placeholder="Cari video siap tayang..."
                aria-label="Cari video siap tayang"
                value={galleryQuery}
                onChange={(e) => setGalleryQuery(e.target.value)}
                className="pl-9"
              />
            </div>

            {galleryLoading ? (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                {[0, 1, 2].map((i) => (
                  <Skeleton key={i} className="aspect-[9/16] rounded-lg" />
                ))}
              </div>
            ) : filteredGallery.length === 0 ? (
              <Panel className="px-4 py-10 text-center text-sm text-muted-foreground">
                {galleryItems.length === 0
                  ? "Belum ada video berstatus Siap di galeri. Unggah video baru langsung di bingkai 9:16."
                  : "Tidak ada video yang cocok dengan pencarian."}
              </Panel>
            ) : (
              <ul className="grid max-h-[58dvh] grid-cols-2 gap-3 overflow-y-auto pr-1 sm:grid-cols-3">
                {filteredGallery.map((item) => {
                  const isCurrent = activeMedia?.id === item.id;
                  return (
                    <li key={item.id}>
                      <button
                        type="button"
                        onClick={() => {
                          revokePreviewUrl();
                          onMediaChange(item);
                          setGalleryOpen(false);
                        }}
                        className={cn(
                          "group flex w-full flex-col overflow-hidden rounded-lg border bg-card text-left transition hover:border-foreground",
                          isCurrent
                            ? "border-foreground ring-2 ring-foreground/20"
                            : "border-border"
                        )}
                      >
                        <div className="relative aspect-[9/16] w-full overflow-hidden bg-muted">
                          {item.has_cover ? (
                            <img
                              src={`/api/media/${item.id}/cover`}
                              alt={item.original_filename}
                              className="h-full w-full object-cover"
                            />
                          ) : (
                            <video
                              src={`/api/media/${item.id}/stream`}
                              preload="metadata"
                              muted
                              playsInline
                              className="h-full w-full object-cover"
                            />
                          )}
                          {isCurrent && (
                            <span className="metal absolute left-2 top-2 inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-semibold">
                              <Check className="h-3 w-3" />
                              Dipilih
                            </span>
                          )}
                          {item.duration_sec ? (
                            <span className="score absolute bottom-2 right-2 rounded bg-black/75 px-1.5 py-0.5 text-xs text-white">
                              {formatDuration(item.duration_sec)}
                            </span>
                          ) : null}
                        </div>
                        <div className="p-2.5">
                          <p
                            title={item.original_filename}
                            className="truncate text-xs font-medium"
                          >
                            {item.original_filename}
                          </p>
                          <p className="mt-0.5 text-[11px] tabular-nums text-muted-foreground">
                            {[
                              item.width && item.height
                                ? `${item.width}×${item.height}`
                                : null,
                              formatBytes(item.file_size_bytes),
                            ]
                              .filter(Boolean)
                              .join(" • ")}
                          </p>
                        </div>
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </div>
        </Dialog>
      )}

      {/* Dialog Simpan Template Caption & Hashtag */}
      {presetDialogOpen && (
        <Dialog
          title="Simpan template caption & hashtag"
          onClose={() => setPresetDialogOpen(false)}
        >
          <form onSubmit={handleCreatePreset} className="space-y-4">
            <Field label="Nama template">
              <FieldInput
                data-autofocus
                required
                placeholder="Mis. Latihan harian angkat besi"
                value={presetName}
                onChange={(e) => setPresetName(e.target.value)}
              />
            </Field>
            <div className="rounded-md bg-muted p-3 text-xs text-muted-foreground space-y-1">
              <p className="line-clamp-2 text-foreground">
                {caption.trim() || "(Tanpa teks caption)"}
              </p>
              {hashtags.trim() && (
                <p className="truncate font-medium">{hashtags.trim()}</p>
              )}
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <ActionButton
                tone="ghost"
                compact
                onClick={() => setPresetDialogOpen(false)}
              >
                Batal
              </ActionButton>
              <ActionButton
                type="submit"
                compact
                disabled={presetBusy || !presetName.trim()}
              >
                {presetBusy ? "Menyimpan..." : "Simpan"}
              </ActionButton>
            </div>
          </form>
        </Dialog>
      )}
    </>
  );
}
