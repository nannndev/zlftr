import { useEffect, useState } from "react";
import { Upload } from "lucide-react";
import {
  ActionButton,
  Field,
  FieldInput,
  FieldSelect,
  FieldTextarea,
  Notice,
  PageHeader,
  Segmented,
  Skeleton,
} from "@/components/ui/primitives";
import { PlatformIcon } from "@/components/PlatformIcon";
import {
  Account,
  MEDIA_STATUS_LABEL,
  MediaAsset,
  PLATFORM_LABEL,
  PlatformName,
  createPost,
  fetchMedia,
  formatBytes,
  formatDuration,
  titleFromFilename,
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

interface ComposerTabProps {
  loading: boolean;
  accounts: Account[];
  activeMedia: MediaAsset | null;
  onMediaChange: (asset: MediaAsset | null) => void;
  onPostCreated: () => void;
  onGoAccounts: () => void;
}

export function ComposerTab({
  loading,
  accounts,
  activeMedia,
  onMediaChange,
  onPostCreated,
  onGoAccounts,
}: ComposerTabProps) {
  const [dragging, setDragging] = useState(false);
  const [uploadProgress, setUploadProgress] = useState<number>(0);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);

  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [hashtags, setHashtags] = useState("#reels #shorts");
  const [timing, setTiming] = useState<"now" | "later">("now");
  const [scheduledAt, setScheduledAt] = useState("");
  const [selectedAccountIds, setSelectedAccountIds] = useState<Record<string, boolean>>({});
  const [audience, setAudience] = useState<Record<string, string>>({});

  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);

  const activeAccounts = accounts.filter((a) => a.status === "active");

  // Judul awal dari nama file, tanpa menimpa yang sudah diketik
  const mediaId = activeMedia?.id;
  const mediaName = activeMedia?.original_filename;
  useEffect(() => {
    if (mediaName) setTitle((prev) => prev || titleFromFilename(mediaName));
  }, [mediaId, mediaName]);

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
    if (!file || uploading) return;
    setUploadError(null);
    setUploading(true);
    setUploadProgress(0);
    try {
      const asset = await uploadMediaWithProgress(file, setUploadProgress);
      onMediaChange(asset);
    } catch (err) {
      setUploadError(err instanceof Error ? err.message : "Upload gagal");
    } finally {
      setUploading(false);
    }
  }

  function toggleAccount(id: string) {
    setSelectedAccountIds((prev) => ({ ...prev, [id]: !prev[id] }));
  }

  const chosenAccounts = activeAccounts.filter((a) => selectedAccountIds[a.id]);

  const missing = uploading
    ? "Tunggu sampai video selesai diunggah."
    : !activeMedia
      ? "Pilih video dulu."
      : activeMedia.status === "failed" || activeMedia.status === "cleaned"
        ? "Video ini tidak bisa dipakai. Pilih video lain."
        : !title.trim()
          ? "Isi judul dulu."
          : chosenAccounts.length === 0
            ? "Pilih minimal satu akun."
            : timing === "later" && !scheduledAt
              ? "Pilih tanggal dan jam tayang."
              : null;

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!activeMedia || missing) return;
    setSubmitError(null);
    if (timing === "later" && new Date(scheduledAt) <= new Date()) {
      setSubmitError("Jadwal sudah lewat. Pilih waktu yang akan datang.");
      return;
    }

    setSubmitting(true);
    try {
      const targets = chosenAccounts.map((acc) => {
        const { option, choices } = AUDIENCE[acc.platform];
        const value = audience[acc.id] ?? choices[0].value;
        const options = { [option]: option === "share_to_feed" ? value === "feed" : value };
        return { account_id: acc.id, options };
      });

      const isoSchedule = (
        timing === "later" ? new Date(scheduledAt) : new Date()
      ).toISOString();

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
      setTiming("now");
      // Mulai kosong lagi supaya post berikutnya tidak ikut terkirim ke akun yang salah
      setSelectedAccountIds({});
      setAudience({});
      onMediaChange(null);
      onPostCreated();
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : "Post tidak tersimpan, coba lagi.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form onSubmit={handleSubmit}>
      <PageHeader title="Buat post" />
      <div className="grid gap-8 lg:grid-cols-[minmax(0,300px)_minmax(0,1fr)]">
        {/* Bingkai 9:16 adalah tempat menjatuhkan video sekaligus pratinjaunya */}
        <div className="mx-auto w-full max-w-[240px] lg:max-w-none">
          <div
            data-tour="video"
            onDragOver={(e) => {
              e.preventDefault();
              setDragging(true);
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDragging(false);
              handleVideoPick(e.dataTransfer.files[0]);
            }}
            className={cn(
              "relative aspect-[9/16] overflow-hidden rounded-xl border-2 bg-card transition-colors",
              dragging ? "border-foreground" : "border-border",
              !activeMedia && "border-dashed"
            )}
          >
            {uploading ? (
              <div className="flex h-full flex-col items-center justify-center gap-4 px-8">
                <span className="score text-6xl">{uploadProgress}%</span>
                <progress
                  value={uploadProgress}
                  max={100}
                  aria-label="Progres unggah"
                  className="h-1.5 w-full accent-foreground"
                />
                <span className="text-sm text-muted-foreground">Mengunggah video</span>
              </div>
            ) : activeMedia ? (
              <video
                key={activeMedia.id}
                src={`/api/media/${activeMedia.id}/stream`}
                controls
                playsInline
                className="h-full w-full object-contain"
              />
            ) : (
              <label className="flex h-full cursor-pointer flex-col items-center justify-center gap-3 px-6 text-center focus-within:bg-muted hover:bg-muted">
                <Upload className="h-7 w-7" />
                <span className="font-semibold">Pilih atau jatuhkan video</span>
                <span className="text-[13px] leading-relaxed text-muted-foreground">
                  MP4, MOV, M4V, WebM, atau MKV. Ukuran disesuaikan ke 9:16 otomatis.
                </span>
                <VideoInput onPick={handleVideoPick} />
              </label>
            )}
          </div>

          {activeMedia && !uploading && (
            <div className="mt-3 space-y-2 text-[13px]">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="truncate font-medium">{activeMedia.original_filename}</p>
                  <p className="text-muted-foreground">
                    {[
                      MEDIA_STATUS_LABEL[activeMedia.status],
                      activeMedia.duration_sec && formatDuration(activeMedia.duration_sec),
                      activeMedia.file_size_bytes && formatBytes(activeMedia.file_size_bytes),
                    ]
                      .filter(Boolean)
                      .join(", ")}
                  </p>
                </div>
                <label className="relative shrink-0 cursor-pointer rounded font-medium underline underline-offset-4 focus-within:outline focus-within:outline-2 focus-within:outline-ring">
                  Ganti
                  <VideoInput onPick={handleVideoPick} />
                </label>
              </div>
              {activeMedia.error_message && (
                <Notice message={{ kind: "err", text: activeMedia.error_message }} />
              )}
            </div>
          )}
          {uploadError && <Notice className="mt-3" message={{ kind: "err", text: uploadError }} />}
        </div>

        <div className="min-w-0 space-y-6">
          <div className="space-y-4">
            <Field label="Judul">
              <FieldInput
                placeholder="Dipakai sebagai judul di YouTube"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            </Field>
            <Field label="Caption">
              <FieldTextarea value={caption} onChange={(e) => setCaption(e.target.value)} />
            </Field>
            <Field label="Hashtag">
              <FieldInput value={hashtags} onChange={(e) => setHashtags(e.target.value)} />
            </Field>
          </div>

          <fieldset data-tour="targets" className="min-w-0">
            <legend className="mb-2 text-[13px] font-medium text-muted-foreground">Tayang di</legend>
            {loading ? (
              <Skeleton className="h-32" />
            ) : activeAccounts.length === 0 ? (
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-border p-4">
                <p className="text-sm text-muted-foreground">Belum ada akun yang terhubung.</p>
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
                        <PlatformIcon platform={acc.platform} className="h-6 w-6" />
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
                          value={audience[acc.id] ?? AUDIENCE[acc.platform].choices[0].value}
                          onChange={(e) =>
                            setAudience((prev) => ({ ...prev, [acc.id]: e.target.value }))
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

          <div data-tour="timing" className="flex flex-wrap items-center gap-3">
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

          {submitError && <Notice message={{ kind: "err", text: submitError }} />}

          <div className="flex flex-wrap items-center gap-4 border-t border-border pt-6">
            <ActionButton type="submit" disabled={submitting || !!missing}>
              {timing === "later" ? "Jadwalkan" : "Tayangkan sekarang"}
            </ActionButton>
            <p className="text-sm text-muted-foreground">
              {missing ?? `Dikirim ke ${chosenAccounts.length} akun.`}
            </p>
          </div>
        </div>
      </div>
    </form>
  );
}

function VideoInput({ onPick }: { onPick: (file: File | undefined) => void }) {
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
