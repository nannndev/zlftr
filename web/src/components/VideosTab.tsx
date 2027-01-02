import { useCallback, useEffect, useRef, useState } from "react";
import { Play, Search, Upload } from "lucide-react";
import {
  ActionButton,
  ConfirmDialog,
  Dialog,
  FieldInput,
  Notice,
  NoticeMessage,
  PageHeader,
  Panel,
  Segmented,
  Skeleton,
  StatusPill,
} from "@/components/ui/primitives";
import {
  MEDIA_STATUS_LABEL,
  MediaLibraryItem,
  deleteMedia,
  fetchMediaLibrary,
  formatBytes,
  formatDuration,
  retranscodeMedia,
  uploadMediaWithProgress,
} from "@/lib/api";
import { cn } from "@/lib/utils";

interface VideosTabProps {
  loading: boolean;
  media: MediaLibraryItem[];
  onRefreshMedia: () => Promise<void> | void;
  onRefreshPosts: () => Promise<void> | void;
  onCompose: (item: MediaLibraryItem) => void;
}

type StatusFilter = "all" | "ready" | "transcoding" | "failed" | "cleaned";

const STATUS_FILTERS: { value: StatusFilter; label: string }[] = [
  { value: "all", label: "Semua" },
  { value: "ready", label: "Siap" },
  { value: "transcoding", label: "Diproses" },
  { value: "failed", label: "Gagal" },
  { value: "cleaned", label: "Dihapus" },
];

export function VideosTab({
  loading,
  media,
  onRefreshMedia,
  onRefreshPosts,
  onCompose,
}: VideosTabProps) {
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [filteredMedia, setFilteredMedia] = useState<MediaLibraryItem[]>(media);
  const [loadingLibrary, setLoadingLibrary] = useState(false);

  // Quick upload state
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [feedback, setFeedback] = useState<NoticeMessage | null>(null);

  // Per-item busy states
  const [busyId, setBusyId] = useState<string | null>(null);

  // Modals
  const [previewItem, setPreviewItem] = useState<MediaLibraryItem | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MediaLibraryItem | null>(null);

  const isFiltered = statusFilter !== "all" || searchQuery.trim() !== "";

  const loadFiltered = useCallback(async () => {
    if (!isFiltered) {
      setFilteredMedia(media);
      return;
    }
    setLoadingLibrary(true);
    try {
      const res = await fetchMediaLibrary({
        status: statusFilter === "all" ? undefined : statusFilter,
        q: searchQuery.trim() || undefined,
      });
      setFilteredMedia(res.media);
    } catch {
      // Fallback to client-side filter if request fails
      const q = searchQuery.trim().toLowerCase();
      setFilteredMedia(
        media.filter((item) => {
          const statusOk =
            statusFilter === "all" ||
            item.status === statusFilter ||
            (statusFilter === "transcoding" &&
              (item.status === "uploaded" || item.status === "staging"));
          const qOk =
            !q ||
            item.original_filename.toLowerCase().includes(q) ||
            item.id.toLowerCase().includes(q);
          return statusOk && qOk;
        })
      );
    } finally {
      setLoadingLibrary(false);
    }
  }, [isFiltered, media, searchQuery, statusFilter]);

  useEffect(() => {
    if (!isFiltered) {
      setFilteredMedia(media);
      return;
    }
    const timer = window.setTimeout(() => {
      loadFiltered();
    }, 220);
    return () => window.clearTimeout(timer);
  }, [isFiltered, media, loadFiltered]);

  async function handleQuickUpload(file: File | undefined) {
    if (!file) return;
    setFeedback(null);
    setUploading(true);
    setUploadProgress(0);
    try {
      const asset = await uploadMediaWithProgress(file, setUploadProgress);
      setFeedback({
        kind: "ok",
        text: `"${asset.original_filename}" terunggah dan sedang diproses.`,
      });
      await onRefreshMedia();
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Video tidak terunggah, coba lagi.",
      });
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = "";
    }
  }

  async function handleRetranscode(item: MediaLibraryItem) {
    setFeedback(null);
    setBusyId(item.id);
    try {
      await retranscodeMedia(item.id);
      setFeedback({
        kind: "ok",
        text: `"${item.original_filename}" diproses ulang.`,
      });
      await onRefreshMedia();
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Video tidak bisa diproses ulang.",
      });
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div>
      <PageHeader title="Video">
        <input
          ref={fileInputRef}
          type="file"
          accept="video/mp4,video/quicktime,video/webm,.mkv,.m4v"
          className="hidden"
          onChange={(e) => handleQuickUpload(e.target.files?.[0])}
        />
        <ActionButton compact disabled={uploading} onClick={() => fileInputRef.current?.click()}>
          <Upload className="h-4 w-4" />
          {uploading ? `Mengunggah ${uploadProgress}%` : "Unggah video"}
        </ActionButton>
      </PageHeader>

      {feedback && <Notice className="mb-6" message={feedback} onClose={() => setFeedback(null)} />}

      <div className="mb-5 flex flex-wrap items-center gap-3">
        <div className="relative w-full sm:w-64">
          <Search className="pointer-events-none absolute left-3 top-3 h-4 w-4 text-muted-foreground" />
          <FieldInput
            type="search"
            aria-label="Cari nama file"
            placeholder="Cari nama file"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-9"
          />
        </div>
        <Segmented
          label="Status video"
          value={statusFilter}
          onChange={setStatusFilter}
          options={STATUS_FILTERS}
        />
      </div>

      {loading ? (
        <div className="grid grid-cols-2 gap-x-4 gap-y-7 md:grid-cols-3 xl:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="space-y-3">
              <Skeleton className="aspect-[9/16] rounded-lg" />
              <Skeleton className="h-5 w-4/5" />
            </div>
          ))}
        </div>
      ) : filteredMedia.length === 0 ? (
        <Panel className="flex flex-col items-center gap-4 px-6 py-16 text-center">
          <p className="text-muted-foreground">
            {loadingLibrary
              ? "Mencari video"
              : isFiltered
                ? "Tidak ada video yang cocok."
                : "Belum ada video."}
          </p>
          {isFiltered ? (
            <ActionButton
              tone="outline"
              compact
              onClick={() => {
                setSearchQuery("");
                setStatusFilter("all");
              }}
            >
              Hapus filter
            </ActionButton>
          ) : (
            <ActionButton disabled={uploading} onClick={() => fileInputRef.current?.click()}>
              Unggah video
            </ActionButton>
          )}
        </Panel>
      ) : (
        <ul className="grid grid-cols-2 gap-x-4 gap-y-7 md:grid-cols-3 xl:grid-cols-4">
          {filteredMedia.map((item) => {
            const gone = item.status === "cleaned";
            const canRetranscode = item.status === "failed" || item.status === "uploaded";
            return (
              <li key={item.id} className="flex min-w-0 flex-col">
                <button
                  type="button"
                  disabled={gone}
                  onClick={() => setPreviewItem(item)}
                  aria-label={gone ? "File sudah dihapus" : `Putar ${item.original_filename}`}
                  className="group relative aspect-[9/16] w-full overflow-hidden rounded-lg border border-border bg-card"
                >
                  {gone ? (
                    <span className="flex h-full items-center justify-center px-4 text-[13px] text-muted-foreground">
                      File sudah dihapus dari server
                    </span>
                  ) : (
                    <>
                      <Thumbnail id={item.id} />
                      <span className="absolute inset-0 flex items-center justify-center bg-black/50 text-white opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100">
                        <Play className="h-8 w-8 fill-current" />
                      </span>
                    </>
                  )}
                  {item.status !== "ready" && !gone && (
                    <span className="absolute left-2 top-2">
                      <StatusPill label={MEDIA_STATUS_LABEL[item.status]} muted />
                    </span>
                  )}
                  {item.duration_sec ? (
                    <span className="score absolute bottom-2 right-2 rounded bg-black/75 text-white px-1.5 py-1 text-sm">
                      {formatDuration(item.duration_sec)}
                    </span>
                  ) : null}
                </button>

                <p className="mt-3 truncate text-sm font-medium" title={item.original_filename}>
                  {item.original_filename}
                </p>
                <p className="text-[13px] text-muted-foreground">
                  {formatBytes(item.file_size_bytes)}, tayang {item.published_count} kali
                </p>
                {item.error_message && (
                  <p className="mt-1 break-words text-[13px] text-nolift">{item.error_message}</p>
                )}

                <div className="mt-auto flex flex-wrap gap-1.5 pt-3">
                  {canRetranscode ? (
                    <ActionButton
                      tone="outline"
                      compact
                      className="flex-1"
                      disabled={busyId === item.id}
                      onClick={() => handleRetranscode(item)}
                    >
                      Proses ulang
                    </ActionButton>
                  ) : (
                    !gone && (
                      <ActionButton
                        tone="outline"
                        compact
                        className="flex-1"
                        onClick={() => onCompose(item)}
                      >
                        Buat post
                      </ActionButton>
                    )
                  )}
                  <ActionButton tone="ghost" compact onClick={() => setDeleteTarget(item)}>
                    Hapus
                  </ActionButton>
                </div>
              </li>
            );
          })}
        </ul>
      )}

      {previewItem && (
        <Dialog
          title={previewItem.original_filename}
          onClose={() => setPreviewItem(null)}
          className="max-w-sm"
        >
          <video
            src={`/api/media/${previewItem.id}/stream`}
            controls
            autoPlay
            className="mx-auto aspect-[9/16] max-h-[70dvh] rounded-md bg-black object-contain"
          />
        </Dialog>
      )}

      {deleteTarget && (
        <ConfirmDialog
          title={`Hapus "${deleteTarget.original_filename}"?`}
          body={
            deleteTarget.post_count > 0
              ? `${deleteTarget.post_count} post yang memakai video ini ikut terhapus beserta jadwal, log, dan data performanya. Video yang sudah tayang tetap ada di platformnya.`
              : "File video dihapus permanen dari server."
          }
          action="Hapus video"
          onClose={() => setDeleteTarget(null)}
          onConfirm={async () => {
            await deleteMedia(deleteTarget.id, true);
            setFeedback({ kind: "ok", text: `"${deleteTarget.original_filename}" dihapus.` });
            await Promise.all([onRefreshMedia(), onRefreshPosts()]);
          }}
        />
      )}
    </div>
  );
}

function Thumbnail({ id }: { id: string }) {
  const [settled, setSettled] = useState(false);
  return (
    <>
      {!settled && <Skeleton className="absolute inset-0 rounded-none" />}
      <video
        src={`/api/media/${id}/stream`}
        preload="metadata"
        muted
        playsInline
        onLoadedMetadata={() => setSettled(true)}
        onError={() => setSettled(true)}
        className={cn(
          "h-full w-full object-cover transition-opacity duration-500",
          !settled && "opacity-0"
        )}
      />
    </>
  );
}
