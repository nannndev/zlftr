import { useCallback, useEffect, useRef, useState } from "react";
import {
  AlertCircle,
  Calendar,
  CheckCircle2,
  Clock,
  ExternalLink,
  Film,
  Loader2,
  Pencil,
  Play,
  RefreshCw,
  Rocket,
  Search,
  Send,
  Trash2,
  Upload,
  X,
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
  MediaLibraryItem,
  Post,
  createPost,
  deleteMedia,
  deletePost,
  deployPost,
  fetchMediaLibrary,
  formatBytes,
  formatDuration,
  parseSQLiteDate,
  retranscodeMedia,
  updatePost,
  uploadMediaWithProgress,
} from "@/lib/api";

interface VideosTabProps {
  media: MediaLibraryItem[];
  posts: Post[];
  accounts: Account[];
  onRefreshMedia: () => Promise<void> | void;
  onRefreshPosts: () => Promise<void> | void;
  onGoAccounts: () => void;
}

type StatusFilter = "all" | "ready" | "transcoding" | "failed" | "cleaned";
type SubTab = "library" | "posts";

const STATUS_FILTERS: { key: StatusFilter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "ready", label: "Ready" },
  { key: "transcoding", label: "Transcoding" },
  { key: "failed", label: "Failed" },
  { key: "cleaned", label: "Cleaned" },
];

function toDatetimeLocalValue(raw: string): string {
  if (!raw) return "";
  const d = parseSQLiteDate(raw);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(
    d.getHours()
  )}:${pad(d.getMinutes())}`;
}

export function VideosTab({
  media,
  posts,
  accounts,
  onRefreshMedia,
  onRefreshPosts,
  onGoAccounts,
}: VideosTabProps) {
  const [subTab, setSubTab] = useState<SubTab>("library");
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [filteredMedia, setFilteredMedia] = useState<MediaLibraryItem[]>(media);
  const [loadingLibrary, setLoadingLibrary] = useState(false);

  // Quick upload state
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [feedback, setFeedback] = useState<{ kind: "ok" | "err"; text: string } | null>(
    null
  );

  // Per-item busy states
  const [busyId, setBusyId] = useState<string | null>(null);

  // Modals
  const [previewItem, setPreviewItem] = useState<MediaLibraryItem | null>(null);
  const [deployItem, setDeployItem] = useState<MediaLibraryItem | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<MediaLibraryItem | null>(null);
  const [editingPost, setEditingPost] = useState<Post | null>(null);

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
        text: `Uploaded "${asset.original_filename}" — pipeline processing started.`,
      });
      await onRefreshMedia();
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Upload failed",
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
        text: `Re-transcode queued for "${item.original_filename}".`,
      });
      await onRefreshMedia();
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Failed to re-transcode media",
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleConfirmDelete() {
    if (!deleteTarget) return;
    setFeedback(null);
    setBusyId(deleteTarget.id);
    try {
      await deleteMedia(deleteTarget.id, true);
      setFeedback({
        kind: "ok",
        text: `Deleted "${deleteTarget.original_filename}".`,
      });
      setDeleteTarget(null);
      await Promise.all([onRefreshMedia(), onRefreshPosts()]);
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Failed to delete media",
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleDeployPostNow(post: Post) {
    setFeedback(null);
    setBusyId(post.id);
    try {
      const res = await deployPost(post.id);
      setFeedback({
        kind: "ok",
        text: `Deployed "${post.title}" immediately (${res.deployed_jobs} job${
          res.deployed_jobs === 1 ? "" : "s"
        } queued).`,
      });
      await onRefreshPosts();
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Failed to deploy post",
      });
    } finally {
      setBusyId(null);
    }
  }

  async function handleDeletePost(post: Post) {
    setFeedback(null);
    setBusyId(post.id);
    try {
      await deletePost(post.id);
      setFeedback({ kind: "ok", text: `Deleted post "${post.title}".` });
      await Promise.all([onRefreshPosts(), onRefreshMedia()]);
    } catch (err) {
      setFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Failed to delete post",
      });
    } finally {
      setBusyId(null);
    }
  }

  const displayedMedia = filteredMedia;

  return (
    <div className="space-y-4">
      {/* Top Header & Sub-tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold">Video Library & Deploy</h1>
          <p className="text-xs text-muted-foreground">
            Manage uploaded 9:16 assets, preview streams, re-transcode, and deploy posts to connected channels.
          </p>
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-md border border-border bg-card p-0.5">
            <button
              type="button"
              onClick={() => setSubTab("library")}
              className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                subTab === "library"
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <Film className="h-3.5 w-3.5" />
              Video Library
              <span className="opacity-70">{media.length}</span>
            </button>
            <button
              type="button"
              onClick={() => setSubTab("posts")}
              className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                subTab === "posts"
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <Rocket className="h-3.5 w-3.5" />
              Deployed Posts
              <span className="opacity-70">{posts.length}</span>
            </button>
          </div>

          <input
            ref={fileInputRef}
            type="file"
            accept="video/mp4,video/quicktime,video/webm,.mkv,.m4v"
            className="hidden"
            disabled={uploading}
            onChange={(e) => handleQuickUpload(e.target.files?.[0])}
          />
          <ActionButton
            compact
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
          >
            {uploading ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Upload className="h-3.5 w-3.5" />
            )}
            {uploading ? `Uploading ${uploadProgress}%` : "Upload Video"}
          </ActionButton>
        </div>
      </div>

      {/* Upload Progress */}
      {uploading && (
        <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
          <div
            className="h-full bg-foreground transition-all"
            style={{ width: `${uploadProgress}%` }}
          />
        </div>
      )}

      {/* Feedback Banner */}
      {feedback && (
        <div className="flex items-center justify-between gap-2 rounded-md border border-border bg-card px-3.5 py-2.5 text-xs">
          <div className="flex items-center gap-2">
            {feedback.kind === "ok" ? (
              <CheckCircle2 className="h-4 w-4 shrink-0 text-foreground" />
            ) : (
              <AlertCircle className="h-4 w-4 shrink-0 text-foreground" />
            )}
            <span>{feedback.text}</span>
          </div>
          <button
            type="button"
            onClick={() => setFeedback(null)}
            className="text-muted-foreground hover:text-foreground"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {subTab === "library" ? (
        <div className="space-y-4">
          {/* Search & Status Filter Bar */}
          <Panel className="flex flex-col gap-3 p-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="relative w-full sm:max-w-xs">
              <Search className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
              <FieldInput
                placeholder="Search videos by filename..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-8"
              />
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              {STATUS_FILTERS.map((f) => (
                <button
                  key={f.key}
                  type="button"
                  onClick={() => setStatusFilter(f.key)}
                  className={`rounded-md border px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider transition-colors ${
                    statusFilter === f.key
                      ? "border-foreground/40 bg-muted text-foreground"
                      : "border-border bg-background text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {f.label}
                </button>
              ))}
              {loadingLibrary && (
                <Loader2 className="ml-1 h-3.5 w-3.5 animate-spin text-muted-foreground" />
              )}
            </div>
          </Panel>

          {/* Video Grid */}
          {displayedMedia.length === 0 ? (
            <Panel className="p-10 text-center">
              <Film className="mx-auto mb-2 h-7 w-7 text-muted-foreground/50" />
              <p className="text-sm font-medium">
                {isFiltered ? "No videos match your filter" : "No videos in library yet"}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {isFiltered
                  ? "Try clearing the search query or selecting another status pill."
                  : "Upload a short-form video to normalize 9:16 and deploy to Instagram, TikTok, or YouTube."}
              </p>
              {!isFiltered && (
                <div className="mt-4">
                  <ActionButton
                    tone="outline"
                    compact
                    onClick={() => fileInputRef.current?.click()}
                  >
                    <Upload className="h-3.5 w-3.5" />
                    Upload Video
                  </ActionButton>
                </div>
              )}
            </Panel>
          ) : (
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {displayedMedia.map((item) => {
                const isCleaned = item.status === "cleaned";
                const canRetranscode =
                  item.status === "failed" || item.status === "uploaded";
                const canDeploy = !isCleaned && item.status !== "failed";

                return (
                  <Panel
                    key={item.id}
                    className="flex flex-col overflow-hidden"
                  >
                    {/* 9:16 Preview Area */}
                    <div className="relative aspect-[9/16] max-h-[300px] w-full overflow-hidden border-b border-border bg-background">
                      {!isCleaned ? (
                        <video
                          src={`/api/media/${item.id}/stream`}
                          preload="metadata"
                          muted
                          playsInline
                          className="h-full w-full object-cover"
                        />
                      ) : (
                        <div className="flex h-full flex-col items-center justify-center p-4 text-center">
                          <Film className="mb-2 h-6 w-6 text-muted-foreground/40" />
                          <span className="font-mono text-[11px] uppercase text-muted-foreground">
                            Cleaned from local disk
                          </span>
                        </div>
                      )}

                      {/* Top Status Overlays */}
                      <div className="pointer-events-none absolute inset-x-2 top-2 flex flex-wrap items-center justify-between gap-1.5">
                        <StatusPill
                          label={item.status}
                          muted={item.status !== "ready"}
                        />
                        {item.r2_public_url && <StatusPill label="R2 STAGED" />}
                      </div>

                      {/* Duration Overlay */}
                      {item.duration_sec ? (
                        <div className="pointer-events-none absolute bottom-2 right-2 rounded bg-background/85 px-1.5 py-0.5 font-mono text-[10px] text-foreground">
                          {formatDuration(item.duration_sec)}
                        </div>
                      ) : null}

                      {/* Click-to-preview overlay button */}
                      {!isCleaned && (
                        <button
                          type="button"
                          onClick={() => setPreviewItem(item)}
                          title="Preview 9:16 video"
                          className="absolute inset-0 flex items-center justify-center bg-black/0 opacity-0 transition-all hover:bg-black/40 hover:opacity-100"
                        >
                          <span className="inline-flex h-10 w-10 items-center justify-center rounded-full border border-foreground/40 bg-background/80 text-foreground">
                            <Play className="h-4 w-4 translate-x-0.5" />
                          </span>
                        </button>
                      )}
                    </div>

                    {/* Metadata & Actions */}
                    <div className="flex flex-1 flex-col justify-between gap-3 p-3.5">
                      <div className="space-y-1.5">
                        <div
                          className="truncate text-sm font-medium"
                          title={item.original_filename}
                        >
                          {item.original_filename}
                        </div>

                        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[11px] text-muted-foreground">
                          <span>
                            {item.width && item.height
                              ? `${item.width}×${item.height}`
                              : "Pending probe"}
                          </span>
                          <span>•</span>
                          <span>{formatDuration(item.duration_sec)}</span>
                          <span>•</span>
                          <span>{formatBytes(item.file_size_bytes)}</span>
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-2 pt-0.5 font-mono text-[11px] text-muted-foreground">
                          <span>
                            {item.post_count} post{item.post_count === 1 ? "" : "s"} •{" "}
                            {item.published_count} live
                          </span>
                          {item.created_at && (
                            <span>
                              {parseSQLiteDate(item.created_at).toLocaleDateString()}
                            </span>
                          )}
                        </div>

                        {item.error_message && (
                          <div className="rounded border border-border bg-background px-2 py-1 font-mono text-[10px] text-muted-foreground">
                            {item.error_message}
                          </div>
                        )}
                      </div>

                      {/* Action Buttons */}
                      <div className="flex flex-wrap items-center gap-1.5 border-t border-border pt-2.5">
                        <ActionButton
                          compact
                          disabled={!canDeploy}
                          onClick={() => setDeployItem(item)}
                          className="flex-1"
                        >
                          <Send className="h-3 w-3" />
                          Deploy
                        </ActionButton>

                        <ActionButton
                          tone="outline"
                          compact
                          disabled={isCleaned}
                          onClick={() => setPreviewItem(item)}
                          title="Preview video"
                        >
                          <Play className="h-3 w-3" />
                          Preview
                        </ActionButton>

                        {canRetranscode && (
                          <ActionButton
                            tone="outline"
                            compact
                            disabled={busyId === item.id}
                            onClick={() => handleRetranscode(item)}
                            title="Re-transcode video"
                          >
                            <RefreshCw
                              className={`h-3 w-3 ${
                                busyId === item.id ? "animate-spin" : ""
                              }`}
                            />
                            Re-transcode
                          </ActionButton>
                        )}

                        <ActionButton
                          tone="ghost"
                          compact
                          disabled={busyId === item.id}
                          onClick={() => setDeleteTarget(item)}
                          title="Delete video"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </ActionButton>
                      </div>
                    </div>
                  </Panel>
                );
              })}
            </div>
          )}
        </div>
      ) : (
        /* Managed / Deployed Posts Section */
        <Panel className="divide-y divide-border">
          {posts.length === 0 ? (
            <div className="p-10 text-center">
              <p className="text-sm font-medium">No deployed or scheduled posts yet</p>
              <p className="mt-1 text-xs text-muted-foreground">
                Pick a video from the Video Library and click Deploy to publish or schedule.
              </p>
            </div>
          ) : (
            posts.map((post) => {
              const canDeployNow =
                post.status === "scheduled" ||
                post.status === "draft" ||
                post.status === "failed" ||
                post.status === "partial";

              return (
                <div key={post.id} className="space-y-3 p-4">
                  <div className="flex flex-col justify-between gap-3 sm:flex-row sm:items-start">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-medium">{post.title}</span>
                        <StatusPill
                          label={post.status}
                          muted={post.status !== "published"}
                        />
                        <StatusPill
                          label={`media: ${post.media.status}`}
                          muted={post.media.status !== "ready"}
                        />
                      </div>

                      {post.caption && (
                        <p className="line-clamp-2 text-xs text-muted-foreground">
                          {post.caption}
                        </p>
                      )}

                      <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-muted-foreground">
                        <span className="inline-flex items-center gap-1">
                          <Clock className="h-3 w-3" />
                          {parseSQLiteDate(post.scheduled_at).toLocaleString()}
                        </span>
                        <span>{post.media.original_filename}</span>
                        {post.hashtags && <span>{post.hashtags}</span>}
                      </div>
                    </div>

                    <div className="flex shrink-0 flex-wrap items-center gap-1.5">
                      {canDeployNow && (
                        <ActionButton
                          compact
                          disabled={busyId === post.id}
                          onClick={() => handleDeployPostNow(post)}
                        >
                          {busyId === post.id ? (
                            <Loader2 className="h-3 w-3 animate-spin" />
                          ) : (
                            <Rocket className="h-3 w-3" />
                          )}
                          Deploy Now
                        </ActionButton>
                      )}

                      <ActionButton
                        tone="outline"
                        compact
                        onClick={() => setEditingPost(post)}
                      >
                        <Pencil className="h-3 w-3" />
                        Edit
                      </ActionButton>

                      <ActionButton
                        tone="ghost"
                        compact
                        disabled={busyId === post.id}
                        onClick={() => handleDeletePost(post)}
                        title="Delete post"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </ActionButton>
                    </div>
                  </div>

                  {/* Per-channel job chips */}
                  {post.jobs.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                      {post.jobs.map((job) => (
                        <div
                          key={job.id}
                          className="inline-flex items-center gap-2 rounded-md border border-border bg-background px-2.5 py-1 text-xs"
                        >
                          <StatusPill
                            label={`${job.platform}: ${job.status}`}
                            muted={job.status !== "published"}
                          />
                          <span className="font-mono text-[11px] text-muted-foreground">
                            {job.account_name}
                          </span>
                          {job.platform_permalink && (
                            <a
                              href={job.platform_permalink}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex items-center gap-1 font-mono text-[11px] text-foreground hover:underline"
                            >
                              <ExternalLink className="h-3 w-3" />
                              Open
                            </a>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </Panel>
      )}

      {/* Preview Modal */}
      {previewItem && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4"
          onClick={() => setPreviewItem(null)}
        >
          <Panel
            className="w-full max-w-sm overflow-hidden p-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="mb-3 flex items-center justify-between gap-2">
              <div className="min-w-0">
                <div className="truncate text-sm font-medium">
                  {previewItem.original_filename}
                </div>
                <div className="font-mono text-[11px] text-muted-foreground">
                  {previewItem.width && previewItem.height
                    ? `${previewItem.width}×${previewItem.height}`
                    : "9:16"}{" "}
                  • {formatDuration(previewItem.duration_sec)} •{" "}
                  {formatBytes(previewItem.file_size_bytes)}
                </div>
              </div>
              <button
                type="button"
                onClick={() => setPreviewItem(null)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="aspect-[9/16] max-h-[65vh] w-full overflow-hidden rounded-md border border-border bg-background">
              <video
                src={`/api/media/${previewItem.id}/stream`}
                controls
                autoPlay
                className="h-full w-full object-contain"
              />
            </div>

            <div className="mt-3 flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5">
                <StatusPill
                  label={previewItem.status}
                  muted={previewItem.status !== "ready"}
                />
                {previewItem.r2_public_url && <StatusPill label="R2 STAGED" />}
              </div>
              {previewItem.status !== "cleaned" &&
                previewItem.status !== "failed" && (
                  <ActionButton
                    compact
                    onClick={() => {
                      const target = previewItem;
                      setPreviewItem(null);
                      setDeployItem(target);
                    }}
                  >
                    <Send className="h-3 w-3" />
                    Deploy
                  </ActionButton>
                )}
            </div>
          </Panel>
        </div>
      )}

      {/* Deploy Video Modal */}
      {deployItem && (
        <DeployVideoModal
          item={deployItem}
          accounts={accounts}
          onClose={() => setDeployItem(null)}
          onGoAccounts={() => {
            setDeployItem(null);
            onGoAccounts();
          }}
          onSuccess={async (message) => {
            setDeployItem(null);
            setFeedback({ kind: "ok", text: message });
            await Promise.all([onRefreshPosts(), onRefreshMedia()]);
          }}
        />
      )}

      {/* Delete Media Confirmation Modal */}
      {deleteTarget && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4"
          onClick={() => setDeleteTarget(null)}
        >
          <Panel
            className="w-full max-w-md space-y-4 p-5"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold">Delete Video Asset</h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Permanently remove{" "}
                  <span className="font-mono text-foreground">
                    {deleteTarget.original_filename}
                  </span>{" "}
                  from the media library?
                </p>
              </div>
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            {deleteTarget.post_count > 0 && (
              <div className="flex items-start gap-2 rounded-md border border-border bg-background p-3 text-xs text-muted-foreground">
                <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-foreground" />
                <span>
                  This video is linked to {deleteTarget.post_count} post
                  {deleteTarget.post_count === 1 ? "" : "s"} (
                  {deleteTarget.published_count} live). Force deleting will
                  remove the media files and associated un-published references.
                </span>
              </div>
            )}

            <div className="flex justify-end gap-2">
              <ActionButton
                tone="outline"
                compact
                onClick={() => setDeleteTarget(null)}
              >
                Cancel
              </ActionButton>
              <ActionButton
                compact
                disabled={busyId === deleteTarget.id}
                onClick={handleConfirmDelete}
              >
                {busyId === deleteTarget.id ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Trash2 className="h-3.5 w-3.5" />
                )}
                Delete Forcefully
              </ActionButton>
            </div>
          </Panel>
        </div>
      )}

      {/* Edit Post Modal */}
      {editingPost && (
        <EditPostModal
          post={editingPost}
          onClose={() => setEditingPost(null)}
          onSaved={async () => {
            const savedTitle = editingPost.title;
            setEditingPost(null);
            setFeedback({ kind: "ok", text: `Updated post "${savedTitle}".` });
            await onRefreshPosts();
          }}
        />
      )}
    </div>
  );
}

function DeployVideoModal({
  item,
  accounts,
  onClose,
  onGoAccounts,
  onSuccess,
}: {
  item: MediaLibraryItem;
  accounts: Account[];
  onClose: () => void;
  onGoAccounts: () => void;
  onSuccess: (message: string) => Promise<void> | void;
}) {
  const activeAccounts = accounts.filter((a) => a.status === "active");

  const [title, setTitle] = useState(
    item.original_filename.replace(/\.[^.]+$/, "").replace(/[_-]+/g, " ")
  );
  const [caption, setCaption] = useState("");
  const [hashtags, setHashtags] = useState("#reels #shorts");
  const [deployMode, setDeployMode] = useState<"now" | "schedule">("now");
  const [scheduledAt, setScheduledAt] = useState("");
  const [selectedAccountIds, setSelectedAccountIds] = useState<
    Record<string, boolean>
  >(() => {
    const initial: Record<string, boolean> = {};
    for (const acc of activeAccounts) initial[acc.id] = true;
    return initial;
  });

  const [tiktokPrivacy, setTiktokPrivacy] = useState("SELF_ONLY");
  const [youtubePrivacy, setYoutubePrivacy] = useState("public");
  const [igShareToFeed, setIgShareToFeed] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const chosenAccounts = activeAccounts.filter((a) => selectedAccountIds[a.id]);
  const hasTikTok = chosenAccounts.some((a) => a.platform === "tiktok");
  const hasYouTube = chosenAccounts.some((a) => a.platform === "youtube");
  const hasInstagram = chosenAccounts.some((a) => a.platform === "instagram");

  function toggleAccount(id: string) {
    setSelectedAccountIds((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  async function handleSubmit() {
    setError(null);
    if (!title.trim()) {
      setError("Title is required.");
      return;
    }
    if (chosenAccounts.length === 0) {
      setError("Select at least one connected account.");
      return;
    }
    if (deployMode === "schedule" && !scheduledAt) {
      setError("Pick a schedule date and time, or switch to Deploy Now.");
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

      const isoSchedule =
        deployMode === "schedule" && scheduledAt
          ? new Date(scheduledAt).toISOString()
          : new Date().toISOString();

      await createPost({
        media_asset_id: item.id,
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: isoSchedule,
        targets,
      });

      await onSuccess(
        deployMode === "schedule"
          ? `Scheduled "${title.trim()}" to ${chosenAccounts.length} account(s).`
          : `Deployed "${title.trim()}" to ${chosenAccounts.length} account(s).`
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to deploy video");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4"
      onClick={onClose}
    >
      <Panel
        className="max-h-[90vh] w-full max-w-xl space-y-4 overflow-y-auto p-5"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-2 border-b border-border pb-3">
          <div className="min-w-0">
            <h2 className="text-sm font-semibold">Deploy Video</h2>
            <p className="truncate font-mono text-[11px] text-muted-foreground">
              {item.original_filename}
              {item.width && item.height
                ? ` • ${item.width}×${item.height}`
                : ""}
              {item.duration_sec ? ` • ${formatDuration(item.duration_sec)}` : ""}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-3">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
              Title
            </label>
            <FieldInput
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Video title for YouTube Shorts & internal reference"
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
              Caption
            </label>
            <FieldTextarea
              value={caption}
              onChange={(e) => setCaption(e.target.value)}
              placeholder="Caption for Instagram Reels, TikTok, and YouTube description..."
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
              Hashtags
            </label>
            <FieldInput
              value={hashtags}
              onChange={(e) => setHashtags(e.target.value)}
            />
          </div>

          {/* Deploy Now vs Schedule */}
          <div className="space-y-2">
            <label className="block text-xs font-medium text-muted-foreground">
              Deployment Timing
            </label>
            <div className="grid grid-cols-2 gap-2">
              <button
                type="button"
                onClick={() => setDeployMode("now")}
                className={`flex items-center justify-center gap-2 rounded-md border px-3 py-2 font-mono text-xs transition-colors ${
                  deployMode === "now"
                    ? "border-foreground bg-muted text-foreground"
                    : "border-border bg-background text-muted-foreground hover:text-foreground"
                }`}
              >
                <Rocket className="h-3.5 w-3.5" />
                Deploy Now
              </button>
              <button
                type="button"
                onClick={() => setDeployMode("schedule")}
                className={`flex items-center justify-center gap-2 rounded-md border px-3 py-2 font-mono text-xs transition-colors ${
                  deployMode === "schedule"
                    ? "border-foreground bg-muted text-foreground"
                    : "border-border bg-background text-muted-foreground hover:text-foreground"
                }`}
              >
                <Calendar className="h-3.5 w-3.5" />
                Schedule
              </button>
            </div>

            {deployMode === "schedule" && (
              <FieldInput
                type="datetime-local"
                value={scheduledAt}
                onChange={(e) => setScheduledAt(e.target.value)}
              />
            )}
          </div>

          {/* Connected Accounts */}
          <div className="space-y-2 border-t border-border pt-3">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-muted-foreground">
                Target Accounts
              </span>
              <span className="font-mono text-[11px] text-muted-foreground">
                {chosenAccounts.length} / {activeAccounts.length} selected
              </span>
            </div>

            {activeAccounts.length === 0 ? (
              <div className="flex items-center justify-between gap-2 rounded-md border border-dashed border-border bg-background p-3">
                <span className="text-xs text-muted-foreground">
                  No active connected accounts found.
                </span>
                <ActionButton tone="outline" compact onClick={onGoAccounts}>
                  Connect Account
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
                      className={`rounded-md border px-2.5 py-1.5 font-mono text-xs transition-colors ${
                        on
                          ? "border-foreground bg-muted text-foreground"
                          : "border-border bg-background text-muted-foreground"
                      }`}
                    >
                      {on ? "[x] " : "[ ] "}
                      <span className="uppercase">{acc.platform}</span> ·{" "}
                      {acc.display_name}
                    </button>
                  );
                })}
              </div>
            )}

            {/* Platform Options */}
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
                      <option value="SELF_ONLY">SELF_ONLY</option>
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
        </div>

        {error && (
          <div className="flex items-center gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <div className="flex justify-end gap-2 border-t border-border pt-3">
          <ActionButton tone="outline" compact onClick={onClose}>
            Cancel
          </ActionButton>
          <ActionButton
            compact
            disabled={submitting || !title.trim() || chosenAccounts.length === 0}
            onClick={handleSubmit}
          >
            {submitting ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Send className="h-3.5 w-3.5" />
            )}
            {submitting
              ? "Submitting..."
              : deployMode === "schedule"
                ? "Schedule Post"
                : "Deploy Now"}
          </ActionButton>
        </div>
      </Panel>
    </div>
  );
}

function EditPostModal({
  post,
  onClose,
  onSaved,
}: {
  post: Post;
  onClose: () => void;
  onSaved: () => Promise<void> | void;
}) {
  const [title, setTitle] = useState(post.title);
  const [caption, setCaption] = useState(post.caption);
  const [hashtags, setHashtags] = useState(post.hashtags);
  const [scheduledAt, setScheduledAt] = useState(() =>
    toDatetimeLocalValue(post.scheduled_at)
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSave() {
    setError(null);
    if (!title.trim()) {
      setError("Title cannot be empty.");
      return;
    }
    setSaving(true);
    try {
      await updatePost(post.id, {
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: scheduledAt
          ? new Date(scheduledAt).toISOString()
          : undefined,
      });
      await onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to update post");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-4"
      onClick={onClose}
    >
      <Panel
        className="w-full max-w-lg space-y-4 p-5"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-2 border-b border-border pb-3">
          <div>
            <h2 className="text-sm font-semibold">Edit Post</h2>
            <p className="font-mono text-[11px] text-muted-foreground">
              {post.media.original_filename}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded p-1 text-muted-foreground hover:bg-muted hover:text-foreground"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="space-y-3">
          <div>
            <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
              Title
            </label>
            <FieldInput
              value={title}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>

          <div>
            <label className="mb-1.5 block text-xs font-medium text-muted-foreground">
              Caption
            </label>
            <FieldTextarea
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
                Scheduled At
              </label>
              <FieldInput
                type="datetime-local"
                value={scheduledAt}
                onChange={(e) => setScheduledAt(e.target.value)}
              />
            </div>
          </div>
        </div>

        {error && (
          <div className="flex items-center gap-2 rounded-md border border-border bg-background px-3 py-2 text-xs text-foreground">
            <AlertCircle className="h-4 w-4 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        <div className="flex justify-end gap-2 border-t border-border pt-3">
          <ActionButton tone="outline" compact onClick={onClose}>
            Cancel
          </ActionButton>
          <ActionButton
            compact
            disabled={saving || !title.trim()}
            onClick={handleSave}
          >
            {saving && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            Save Changes
          </ActionButton>
        </div>
      </Panel>
    </div>
  );
}
