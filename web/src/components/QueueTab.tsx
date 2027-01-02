import { useState } from "react";
import { ChevronDown, ChevronLeft, ChevronRight, ExternalLink } from "lucide-react";
import {
  ActionButton,
  ConfirmDialog,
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
import { Lights } from "@/components/Lights";
import {
  Account,
  JOB_STATUS_LABEL,
  JobLog,
  MEDIA_STATUS_LABEL,
  PLATFORM_LABEL,
  PlatformName,
  Post,
  PublishJob,
  deletePost,
  deployPost,
  fetchJobLogs,
  parseSQLiteDate,
  retryJob,
  toDatetimeLocalValue,
  updatePost,
} from "@/lib/api";
import { cn } from "@/lib/utils";

interface QueueTabProps {
  loading: boolean;
  posts: Post[];
  accounts: Account[];
  onRefresh: () => void;
  onCompose: () => void;
}

const needsAttention = (p: Post) => p.status === "failed" || p.status === "partial";

export function QueueTab({ loading, posts: allPosts, accounts, onRefresh, onCompose }: QueueTabProps) {
  const [platform, setPlatform] = useState<PlatformName | "all">("all");
  const [accountId, setAccountId] = useState("");
  const [view, setView] = useState<"list" | "calendar">("list");
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const [editing, setEditing] = useState<Post | null>(null);
  const [publishing, setPublishing] = useState<Post | null>(null);
  const [deleting, setDeleting] = useState<Post | null>(null);

  const channels = accounts.filter((a) => a.platform === platform);
  const account = channels.find((a) => a.id === accountId);
  const posts = allPosts.filter(
    (p) =>
      platform === "all" ||
      p.jobs.some((j) => (account ? j.account_id === account.id : j.platform === platform))
  );

  // API mengurutkan jadwal terjauh dulu; untuk yang akan tayang, yang terdekat lebih berguna.
  const groups = [
    { title: "Perlu perhatian", posts: posts.filter(needsAttention) },
    {
      title: "Akan tayang",
      posts: posts.filter((p) => !needsAttention(p) && p.status !== "published").reverse(),
    },
    { title: "Sudah tayang", posts: posts.filter((p) => p.status === "published") },
  ].filter((g) => g.posts.length > 0);

  return (
    <div>
      <PageHeader title="Antrean">
        <Segmented
          label="Tampilan antrean"
          value={view}
          onChange={setView}
          options={[
            { value: "list", label: "Daftar" },
            { value: "calendar", label: "Kalender" },
          ]}
        />
      </PageHeader>

      <div className="mb-6 flex flex-wrap items-center gap-3">
        <Segmented
          label="Platform"
          value={platform}
          onChange={setPlatform}
          options={[
            { value: "all", label: "Semua" },
            ...(Object.keys(PLATFORM_LABEL) as PlatformName[]).map((value) => ({
              value,
              label: PLATFORM_LABEL[value],
            })),
          ]}
        />
        {channels.length > 1 && (
          <FieldSelect
            aria-label={`Akun ${PLATFORM_LABEL[channels[0].platform]}`}
            className="w-auto max-w-full"
            value={account?.id ?? ""}
            onChange={(e) => setAccountId(e.target.value)}
          >
            <option value="">Semua akun</option>
            {channels.map((a) => (
              <option key={a.id} value={a.id}>
                {a.display_name}
              </option>
            ))}
          </FieldSelect>
        )}
      </div>

      {notice && <Notice className="mb-6" message={notice} onClose={() => setNotice(null)} />}

      {loading ? (
        <Panel className="divide-y divide-border">
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex items-center gap-5 p-4">
              <Skeleton className="h-12 w-20" />
              <div className="min-w-0 flex-1 space-y-2">
                <Skeleton className="h-5 w-3/5" />
                <Skeleton className="h-4 w-2/5" />
              </div>
              <Skeleton className="h-6 w-20 rounded-full" />
            </div>
          ))}
        </Panel>
      ) : view === "calendar" ? (
        <CalendarGrid posts={posts} />
      ) : posts.length === 0 ? (
        <Panel className="flex flex-col items-center gap-4 px-6 py-16 text-center">
          <p className="text-muted-foreground">
            {platform === "all"
              ? "Belum ada post di antrean."
              : `Belum ada post untuk ${account?.display_name ?? PLATFORM_LABEL[platform]}.`}
          </p>
          <ActionButton onClick={onCompose}>Buat post</ActionButton>
        </Panel>
      ) : (
        <div className="space-y-8">
          {groups.map((g) => (
            <section key={g.title} aria-label={g.title}>
              <h2 className="mb-3 text-sm text-muted-foreground">
                {g.title} <span className="tabular-nums">({g.posts.length})</span>
              </h2>
              <Panel className="divide-y divide-border overflow-hidden">
                {g.posts.map((post) => (
                  <PostRow
                    key={post.id}
                    post={post}
                    onRefresh={onRefresh}
                    onNotice={setNotice}
                    onEdit={() => setEditing(post)}
                    onPublish={() => setPublishing(post)}
                    onDelete={() => setDeleting(post)}
                  />
                ))}
              </Panel>
            </section>
          ))}
        </div>
      )}

      {editing && (
        <EditPostDialog
          post={editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            setNotice({ kind: "ok", text: "Perubahan disimpan." });
            onRefresh();
          }}
        />
      )}
      {publishing && (
        <ConfirmDialog
          title={`Tayangkan "${publishing.title}" sekarang?`}
          body="Video dikirim ke semua akun yang belum tayang. Ini tidak bisa dibatalkan dari zlftr."
          action="Tayangkan sekarang"
          tone="solid"
          onClose={() => setPublishing(null)}
          onConfirm={async () => {
            await deployPost(publishing.id);
            setNotice({ kind: "ok", text: `"${publishing.title}" sedang dikirim.` });
            onRefresh();
          }}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title={`Hapus "${deleting.title}"?`}
          body="Jadwal, log, dan data performanya ikut terhapus. Video yang sudah tayang tetap ada di platformnya."
          action="Hapus post"
          onClose={() => setDeleting(null)}
          onConfirm={async () => {
            await deletePost(deleting.id);
            setNotice({ kind: "ok", text: `"${deleting.title}" dihapus.` });
            onRefresh();
          }}
        />
      )}
    </div>
  );
}

function PostRow({
  post,
  onRefresh,
  onNotice,
  onEdit,
  onPublish,
  onDelete,
}: {
  post: Post;
  onRefresh: () => void;
  onNotice: (n: NoticeMessage) => void;
  onEdit: () => void;
  onPublish: () => void;
  onDelete: () => void;
}) {
  const at = parseSQLiteDate(post.scheduled_at);
  const cleaned = post.media.status === "cleaned";
  const unfinished = post.jobs.some((j) => j.status !== "published");
  const canPublish =
    !cleaned &&
    post.media.status !== "failed" &&
    post.jobs.some((j) => j.status === "pending" || j.status === "failed");

  return (
    <details open={needsAttention(post)} className="group">
      <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-5 gap-y-3 px-4 py-4 -outline-offset-2 hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
        <time dateTime={at.toISOString()} className="w-20 shrink-0">
          <span className="score block text-3xl">
            {at.toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" })}
          </span>
          <span className="mt-1 block text-xs text-muted-foreground">{dayLabel(at)}</span>
        </time>
        <span className="min-w-0 flex-1 basis-40">
          <span className="block break-words font-medium leading-snug">{post.title}</span>
          <span className="mt-0.5 block truncate text-[13px] text-muted-foreground">
            {post.media.original_filename}
            {post.media.status !== "ready" && !cleaned
              ? `, ${MEDIA_STATUS_LABEL[post.media.status].toLowerCase()}`
              : ""}
          </span>
        </span>
        <Lights jobs={post.jobs} />
        <ChevronDown
          aria-hidden
          className="ml-auto h-4 w-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
        />
      </summary>

      <div className="border-t border-border bg-background/50 px-4 pb-4">
        {post.media.error_message && (
          <Notice className="mt-4" message={{ kind: "err", text: post.media.error_message }} />
        )}
        <ul className="divide-y divide-border">
          {post.jobs.map((job) => (
            <JobRow
              key={job.id}
              job={job}
              cleaned={cleaned}
              onRefresh={onRefresh}
              onNotice={onNotice}
            />
          ))}
        </ul>
        {cleaned && unfinished && (
          <p className="pb-3 text-[13px] text-muted-foreground">
            File video sudah dihapus dari server. Unggah lagi lewat Buat post untuk mencoba ulang.
          </p>
        )}
        <div className="flex flex-wrap gap-2 border-t border-border pt-4">
          {canPublish && (
            <ActionButton compact onClick={onPublish}>
              Tayangkan sekarang
            </ActionButton>
          )}
          {unfinished && (
            <ActionButton compact tone="outline" onClick={onEdit}>
              Ubah
            </ActionButton>
          )}
          <ActionButton compact tone="ghost" onClick={onDelete}>
            Hapus
          </ActionButton>
        </div>
      </div>
    </details>
  );
}

function JobRow({
  job,
  cleaned,
  onRefresh,
  onNotice,
}: {
  job: PublishJob;
  cleaned: boolean;
  onRefresh: () => void;
  onNotice: (n: NoticeMessage) => void;
}) {
  const [logs, setLogs] = useState<JobLog[] | null>(null);
  const [busy, setBusy] = useState(false);
  const canRetry =
    !cleaned && (job.status === "failed" || (job.status === "pending" && !!job.last_error));

  async function run(action: () => Promise<void>) {
    setBusy(true);
    try {
      await action();
    } catch (err) {
      onNotice({ kind: "err", text: err instanceof Error ? err.message : "Tidak berhasil." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <li className="py-3">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="relative min-w-0 pl-8 text-sm">
          <PlatformIcon platform={job.platform} className="absolute left-0 top-0.5" />
          <span className="font-medium">{PLATFORM_LABEL[job.platform]}</span>{" "}
          <span className="text-muted-foreground">{job.account_name}</span>
          <span
            className={cn(
              "block text-[13px]",
              job.status === "failed" ? "text-nolift" : "text-muted-foreground"
            )}
          >
            {JOB_STATUS_LABEL[job.status]}
            {job.attempt_count > 1 && `, percobaan ${job.attempt_count} dari ${job.max_attempts}`}
          </span>
        </div>
        <div className="flex items-center gap-1">
          {job.platform_permalink && (
            <a
              href={job.platform_permalink}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-9 items-center gap-1.5 rounded-md px-3 text-[13px] font-medium hover:bg-muted"
            >
              Lihat video
              <ExternalLink className="h-3.5 w-3.5" />
            </a>
          )}
          <ActionButton
            tone="ghost"
            compact
            disabled={busy}
            aria-expanded={logs !== null}
            onClick={() =>
              logs ? setLogs(null) : run(async () => setLogs((await fetchJobLogs(job.id)).logs))
            }
          >
            {logs ? "Tutup log" : "Log"}
          </ActionButton>
          {canRetry && (
            <ActionButton
              tone="outline"
              compact
              disabled={busy}
              onClick={() =>
                run(async () => {
                  await retryJob(job.id);
                  onRefresh();
                })
              }
            >
              Coba lagi
            </ActionButton>
          )}
        </div>
      </div>
      {job.last_error && <p className="mt-1.5 break-words text-[13px]">{job.last_error}</p>}
      {logs && (
        <ul className="mt-3 max-h-60 space-y-1 overflow-y-auto rounded-md bg-muted p-3 font-mono text-xs">
          {logs.length === 0 && <li className="text-muted-foreground">Belum ada log.</li>}
          {logs.map((lg) => (
            <li key={lg.id} className="flex gap-3">
              <span className="shrink-0 text-muted-foreground">
                {parseSQLiteDate(lg.created_at).toLocaleTimeString("id-ID")}
              </span>
              <span className={cn("min-w-0 break-words", lg.level === "error" && "text-nolift")}>
                {lg.message}
              </span>
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}

function dayLabel(d: Date): string {
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((start(d) - start(new Date())) / 86_400_000);
  if (diff === 0) return "Hari ini";
  if (diff === 1) return "Besok";
  if (diff === -1) return "Kemarin";
  return d.toLocaleDateString("id-ID", { weekday: "short", day: "numeric", month: "short" });
}

function EditPostDialog({
  post,
  onClose,
  onSaved,
}: {
  post: Post;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [initialTime] = useState(() => toDatetimeLocalValue(parseSQLiteDate(post.scheduled_at)));
  const [title, setTitle] = useState(post.title);
  const [caption, setCaption] = useState(post.caption);
  const [hashtags, setHashtags] = useState(post.hashtags);
  const [scheduledAt, setScheduledAt] = useState(initialTime);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSave(e: React.FormEvent) {
    e.preventDefault();
    const timeChanged = scheduledAt !== initialTime;
    if (timeChanged && new Date(scheduledAt) <= new Date()) {
      setError("Jadwal sudah lewat. Pilih waktu yang akan datang.");
      return;
    }
    setError(null);
    setSaving(true);
    try {
      await updatePost(post.id, {
        title: title.trim(),
        caption,
        hashtags,
        scheduled_at: timeChanged ? new Date(scheduledAt).toISOString() : undefined,
      });
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Perubahan tidak tersimpan.");
      setSaving(false);
    }
  }

  return (
    <Dialog title="Ubah post" onClose={onClose} className="max-w-lg">
      <form onSubmit={handleSave} className="space-y-4">
        <Field label="Judul">
          <FieldInput required value={title} onChange={(e) => setTitle(e.target.value)} />
        </Field>
        <Field label="Caption">
          <FieldTextarea value={caption} onChange={(e) => setCaption(e.target.value)} />
        </Field>
        <Field label="Hashtag">
          <FieldInput value={hashtags} onChange={(e) => setHashtags(e.target.value)} />
        </Field>
        {post.jobs.some((j) => j.status === "pending") && (
          <Field label="Waktu tayang">
            <FieldInput
              type="datetime-local"
              required
              value={scheduledAt}
              onChange={(e) => setScheduledAt(e.target.value)}
            />
          </Field>
        )}
        {error && <Notice message={{ kind: "err", text: error }} />}
        <div className="flex justify-end gap-2 pt-2">
          <ActionButton tone="ghost" compact onClick={onClose}>
            Batal
          </ActionButton>
          <ActionButton type="submit" compact disabled={saving || !title.trim()}>
            Simpan perubahan
          </ActionButton>
        </div>
      </form>
    </Dialog>
  );
}

function CalendarGrid({ posts }: { posts: Post[] }) {
  const today = new Date();
  const [month, setMonth] = useState(new Date(today.getFullYear(), today.getMonth(), 1));
  const shift = (by: number) => setMonth((m) => new Date(m.getFullYear(), m.getMonth() + by, 1));

  // Pekan dimulai hari Senin
  const lead = (month.getDay() + 6) % 7;
  const daysInMonth = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const days = Array.from(
    { length: daysInMonth },
    (_, i) => new Date(month.getFullYear(), month.getMonth(), i + 1)
  );
  const postsOn = (day: Date) =>
    posts
      .filter((p) => parseSQLiteDate(p.scheduled_at).toDateString() === day.toDateString())
      .reverse();

  return (
    <div>
      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-lg">
          {month.toLocaleDateString("id-ID", { month: "long", year: "numeric" })}
        </h2>
        <div className="flex gap-1">
          <ActionButton tone="outline" compact aria-label="Bulan sebelumnya" onClick={() => shift(-1)}>
            <ChevronLeft className="h-4 w-4" />
          </ActionButton>
          <ActionButton tone="outline" compact aria-label="Bulan berikutnya" onClick={() => shift(1)}>
            <ChevronRight className="h-4 w-4" />
          </ActionButton>
        </div>
      </div>

      {/* Di ponsel tujuh kolom terlalu sempit, jadi hanya hari yang berisi post yang tampil */}
      <ol className="md:grid md:grid-cols-7 md:gap-px md:overflow-hidden md:rounded-lg md:border md:border-border md:bg-border">
        {["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"].map((d) => (
          <li
            key={d}
            aria-hidden
            className="hidden bg-card px-2 py-2 text-xs text-muted-foreground md:block"
          >
            {d}
          </li>
        ))}
        {lead > 0 && (
          <li
            aria-hidden
            className="hidden bg-background md:block"
            style={{ gridColumn: `span ${lead}` }}
          />
        )}
        {days.map((day) => {
          const list = postsOn(day);
          const isToday = day.toDateString() === today.toDateString();
          return (
            <li
              key={day.getDate()}
              className={cn(
                "min-w-0 gap-4 border-b border-border bg-background py-3 md:block md:min-h-[104px] md:border-0 md:p-2",
                list.length ? "flex" : "hidden"
              )}
            >
              <span
                className={cn(
                  "score flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-base",
                  isToday ? "bg-foreground text-background" : "text-muted-foreground"
                )}
              >
                {day.getDate()}
              </span>
              <ul className="min-w-0 flex-1 space-y-1 md:mt-1">
                {list.map((p) => (
                  <li
                    key={p.id}
                    title={p.title}
                    className={cn(
                      "truncate rounded px-1.5 py-1 text-xs",
                      needsAttention(p)
                        ? "bg-nolift font-medium text-background"
                        : p.status === "published"
                          ? "bg-foreground font-medium text-background"
                          : "bg-muted"
                    )}
                  >
                    {parseSQLiteDate(p.scheduled_at).toLocaleTimeString("id-ID", {
                      hour: "2-digit",
                      minute: "2-digit",
                    })}{" "}
                    {p.title}
                  </li>
                ))}
              </ul>
            </li>
          );
        })}
      </ol>
      {!days.some((d) => postsOn(d).length > 0) && (
        <p className="py-8 text-center text-sm text-muted-foreground md:hidden">
          Tidak ada post di bulan ini.
        </p>
      )}
    </div>
  );
}
