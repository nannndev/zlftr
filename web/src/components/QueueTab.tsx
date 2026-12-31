import { useState } from "react";
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  Clock,
  ExternalLink,
  List,
  RefreshCw,
  Terminal,
  Trash2,
} from "lucide-react";
import { ActionButton, Panel, StatusPill } from "@/components/ui/primitives";
import {
  JobLog,
  Post,
  deletePost,
  fetchJobLogs,
  parseSQLiteDate,
  retryJob,
} from "@/lib/api";

interface QueueTabProps {
  posts: Post[];
  onRefresh: () => void;
}

export function QueueTab({ posts, onRefresh }: QueueTabProps) {
  const [view, setView] = useState<"list" | "calendar">("list");
  const [expandedJobId, setExpandedJobId] = useState<string | null>(null);
  const [jobLogs, setJobLogs] = useState<Record<string, JobLog[]>>({});
  const [busyId, setBusyId] = useState<string | null>(null);

  const now = new Date();
  const [calYear, setCalYear] = useState(now.getFullYear());
  const [calMonth, setCalMonth] = useState(now.getMonth());

  async function toggleLogs(jobId: string) {
    if (expandedJobId === jobId) {
      setExpandedJobId(null);
      return;
    }
    setExpandedJobId(jobId);
    try {
      const res = await fetchJobLogs(jobId);
      setJobLogs((prev) => ({ ...prev, [jobId]: res.logs }));
    } catch {
      setJobLogs((prev) => ({ ...prev, [jobId]: [] }));
    }
  }

  async function handleRetry(jobId: string) {
    setBusyId(jobId);
    try {
      await retryJob(jobId);
      onRefresh();
    } finally {
      setBusyId(null);
    }
  }

  async function handleDeletePost(postId: string) {
    setBusyId(postId);
    try {
      await deletePost(postId);
      onRefresh();
    } finally {
      setBusyId(null);
    }
  }

  function prevMonth() {
    if (calMonth === 0) {
      setCalMonth(11);
      setCalYear((y) => y - 1);
    } else {
      setCalMonth((m) => m - 1);
    }
  }

  function nextMonth() {
    if (calMonth === 11) {
      setCalMonth(0);
      setCalYear((y) => y + 1);
    } else {
      setCalMonth((m) => m + 1);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold">Publish Queue & Schedule</h2>
          <p className="text-xs text-muted-foreground">
            Status fan-out per platform secara real-time — retry terisolasi per kanal.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="inline-flex rounded-md border border-border bg-card p-0.5">
            <button
              type="button"
              onClick={() => setView("list")}
              className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-mono text-xs ${
                view === "list"
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <List className="h-3.5 w-3.5" />
              Queue
            </button>
            <button
              type="button"
              onClick={() => setView("calendar")}
              className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-mono text-xs ${
                view === "calendar"
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              <CalendarDays className="h-3.5 w-3.5" />
              Calendar
            </button>
          </div>
          <StatusPill label={`${posts.length} POSTS`} muted />
        </div>
      </div>

      {view === "list" ? (
        <Panel className="divide-y divide-border">
          {posts.length === 0 ? (
            <div className="p-10 text-center">
              <p className="text-sm font-medium">Antrean masih kosong</p>
              <p className="mt-1 text-xs text-muted-foreground">
                Upload video di tab Composer untuk memulai publikasi fan-out.
              </p>
            </div>
          ) : (
            posts.map((post) => (
              <div key={post.id} className="space-y-3 p-4">
                <div className="flex flex-col justify-between gap-2 sm:flex-row sm:items-start">
                  <div className="space-y-1">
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
                    <div className="flex flex-wrap items-center gap-3 font-mono text-[11px] text-muted-foreground">
                      <span className="inline-flex items-center gap-1">
                        <Clock className="h-3 w-3" />
                        {parseSQLiteDate(post.scheduled_at).toLocaleString("id-ID")}
                      </span>
                      <span>{post.media.original_filename}</span>
                      {post.media.width ? (
                        <span>
                          {post.media.width}×{post.media.height}
                        </span>
                      ) : null}
                    </div>
                  </div>
                  <ActionButton
                    tone="ghost"
                    compact
                    disabled={busyId === post.id}
                    onClick={() => handleDeletePost(post.id)}
                    title="Hapus post"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </ActionButton>
                </div>

                {/* Per-platform jobs */}
                <div className="space-y-2">
                  {post.jobs.map((job) => (
                    <div
                      key={job.id}
                      className="rounded-md border border-border bg-background p-2.5"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <StatusPill
                            label={`${job.platform}: ${job.status}`}
                            muted={job.status !== "published"}
                          />
                          <span className="font-mono text-xs text-muted-foreground">
                            {job.account_name}
                          </span>
                          {job.attempt_count > 0 && (
                            <span className="font-mono text-[11px] text-muted-foreground">
                              try {job.attempt_count}/{job.max_attempts}
                            </span>
                          )}
                        </div>

                        <div className="flex items-center gap-1.5">
                          {job.platform_permalink && (
                            <a
                              href={job.platform_permalink}
                              target="_blank"
                              rel="noreferrer"
                              className="inline-flex h-7 items-center gap-1 rounded-md border border-border px-2 font-mono text-[11px] text-foreground hover:bg-muted"
                            >
                              <ExternalLink className="h-3 w-3" />
                              Buka
                            </a>
                          )}
                          <ActionButton
                            tone="ghost"
                            compact
                            onClick={() => toggleLogs(job.id)}
                          >
                            <Terminal className="h-3 w-3" />
                            Log
                          </ActionButton>
                          {(job.status === "failed" || job.last_error) && (
                            <ActionButton
                              tone="outline"
                              compact
                              disabled={busyId === job.id}
                              onClick={() => handleRetry(job.id)}
                            >
                              <RefreshCw className="h-3 w-3" />
                              Retry
                            </ActionButton>
                          )}
                        </div>
                      </div>

                      {job.last_error && (
                        <div className="mt-2 font-mono text-[11px] text-muted-foreground">
                          Last error: {job.last_error}
                        </div>
                      )}

                      {expandedJobId === job.id && (
                        <div className="mt-2.5 space-y-1 border-t border-border pt-2 font-mono text-[11px]">
                          {(jobLogs[job.id] || []).length === 0 ? (
                            <div className="text-muted-foreground">
                              Belum ada log eksekusi untuk job ini.
                            </div>
                          ) : (
                            (jobLogs[job.id] || []).map((lg) => (
                              <div
                                key={lg.id}
                                className="flex items-start gap-2 text-muted-foreground"
                              >
                                <span className="shrink-0 opacity-60">
                                  {parseSQLiteDate(lg.created_at).toLocaleTimeString("id-ID")}
                                </span>
                                <span className="shrink-0 uppercase text-foreground">
                                  [{lg.level}]
                                </span>
                                <span className="break-all">{lg.message}</span>
                              </div>
                            ))
                          )}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            ))
          )}
        </Panel>
      ) : (
        <CalendarGrid
          year={calYear}
          month={calMonth}
          posts={posts}
          onPrev={prevMonth}
          onNext={nextMonth}
        />
      )}
    </div>
  );
}

function CalendarGrid({
  year,
  month,
  posts,
  onPrev,
  onNext,
}: {
  year: number;
  month: number;
  posts: Post[];
  onPrev: () => void;
  onNext: () => void;
}) {
  const firstDay = new Date(year, month, 1);
  const startWeekday = firstDay.getDay();
  const daysInMonth = new Date(year, month + 1, 0).getDate();

  const byDay: Record<number, Post[]> = {};
  for (const p of posts) {
    const d = parseSQLiteDate(p.scheduled_at);
    if (d.getFullYear() === year && d.getMonth() === month) {
      const day = d.getDate();
      byDay[day] = byDay[day] || [];
      byDay[day].push(p);
    }
  }

  const monthLabel = firstDay.toLocaleDateString("id-ID", {
    month: "long",
    year: "numeric",
  });

  const cells: (number | null)[] = [];
  for (let i = 0; i < startWeekday; i++) cells.push(null);
  for (let d = 1; d <= daysInMonth; d++) cells.push(d);

  return (
    <Panel className="p-4">
      <div className="mb-4 flex items-center justify-between">
        <span className="font-mono text-sm font-semibold capitalize">
          {monthLabel}
        </span>
        <div className="flex items-center gap-1">
          <ActionButton tone="outline" compact onClick={onPrev}>
            <ChevronLeft className="h-3.5 w-3.5" />
          </ActionButton>
          <ActionButton tone="outline" compact onClick={onNext}>
            <ChevronRight className="h-3.5 w-3.5" />
          </ActionButton>
        </div>
      </div>

      <div className="grid grid-cols-7 gap-1 text-center font-mono text-[10px] uppercase text-muted-foreground">
        {["Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"].map((d) => (
          <div key={d} className="py-1">
            {d}
          </div>
        ))}
      </div>

      <div className="mt-1 grid grid-cols-7 gap-1">
        {cells.map((day, idx) => (
          <div
            key={idx}
            className={`min-h-[84px] rounded-md border p-1.5 ${
              day
                ? "border-border bg-background"
                : "border-transparent bg-transparent"
            }`}
          >
            {day && (
              <>
                <div className="font-mono text-[11px] text-muted-foreground">
                  {day}
                </div>
                <div className="mt-1 space-y-1">
                  {(byDay[day] || []).map((p) => (
                    <div
                      key={p.id}
                      title={`${p.title} (${p.status})`}
                      className="truncate rounded border border-border bg-card px-1.5 py-0.5 font-mono text-[10px] text-foreground"
                    >
                      {p.title}
                    </div>
                  ))}
                </div>
              </>
            )}
          </div>
        ))}
      </div>
    </Panel>
  );
}
