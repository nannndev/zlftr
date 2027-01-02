import { useCallback, useEffect, useMemo, useState } from "react";
import { ArrowUpRight, RefreshCw } from "lucide-react";
import { ChannelPanel } from "@/components/ChannelPanel";
import { PlatformIcon } from "@/components/PlatformIcon";
import { Account } from "@/lib/api";
import {
  ActionButton,
  Notice,
  NoticeMessage,
  PageHeader,
  Panel,
  Segmented,
  Skeleton,
} from "@/components/ui/primitives";

type AnalyticsPlatform = "all" | "instagram" | "tiktok" | "youtube";
type CanonicalPlatform = "instagram" | "tiktok" | "youtube";
type DateRangeDays = 7 | 30 | 90;
type ChartMetric = "views" | "likes" | "published";

interface AnalyticsSummary {
  total_views: number;
  total_likes: number;
  total_comments: number;
  total_shares: number;
  total_saves: number;
  engagement_rate: number;
  total_posts: number;
  published_jobs: number;
  failed_jobs: number;
  pending_jobs: number;
  success_rate: number;
}

interface PlatformBreakdown {
  platform: CanonicalPlatform;
  views: number;
  likes: number;
  comments: number;
  shares: number;
  saves: number;
  engagement_rate: number;
  published: number;
  failed: number;
  pending: number;
}

interface DailyMetricPoint {
  date: string;
  views: number;
  likes: number;
  comments: number;
  shares: number;
  published: number;
}

interface TopVideoItem {
  job_id: string;
  post_id: string;
  title: string;
  platform: string;
  account_name: string;
  permalink: string;
  views: number;
  likes: number;
  comments: number;
  shares: number;
  engagement_rate: number;
  published_at: string;
}

interface AnalyticsOverviewResponse {
  platform: string;
  days: number;
  summary: AnalyticsSummary;
  by_platform: PlatformBreakdown[];
  daily: DailyMetricPoint[];
  top_videos: TopVideoItem[];
}

interface SyncMetricsResponse {
  synced: number;
  errors: number;
}

const EMPTY_SUMMARY: AnalyticsSummary = {
  total_views: 0,
  total_likes: 0,
  total_comments: 0,
  total_shares: 0,
  total_saves: 0,
  engagement_rate: 0,
  total_posts: 0,
  published_jobs: 0,
  failed_jobs: 0,
  pending_jobs: 0,
  success_rate: 0,
};

const PLATFORM_TABS: { value: AnalyticsPlatform; label: string }[] = [
  { value: "all", label: "Semua" },
  { value: "instagram", label: "Instagram" },
  { value: "tiktok", label: "TikTok" },
  { value: "youtube", label: "YouTube" },
];

const DATE_RANGES: { value: DateRangeDays; label: string }[] = [
  { value: 7, label: "7 hari" },
  { value: 30, label: "30 hari" },
  { value: 90, label: "90 hari" },
];

const CHART_METRICS: { value: ChartMetric; label: string }[] = [
  { value: "views", label: "Tayangan" },
  { value: "likes", label: "Suka" },
  { value: "published", label: "Post tayang" },
];

const PLATFORM_META: Record<
  CanonicalPlatform,
  { title: string; shortLabel: string }
> = {
  instagram: { title: "Instagram Reels", shortLabel: "Instagram" },
  tiktok: { title: "TikTok", shortLabel: "TikTok" },
  youtube: { title: "YouTube Shorts", shortLabel: "YouTube" },
};

const CANONICAL_PLATFORMS: CanonicalPlatform[] = ["instagram", "tiktok", "youtube"];

async function fetchAnalyticsOverview(
  platform: AnalyticsPlatform,
  days: DateRangeDays,
  signal?: AbortSignal
): Promise<AnalyticsOverviewResponse> {
  const params = new URLSearchParams({
    platform,
    days: String(days),
  });
  const res = await fetch(`/api/analytics/overview?${params.toString()}`, {
    signal,
  });
  const raw = (await res.json().catch(() => ({}))) as Partial<AnalyticsOverviewResponse> & {
    error?: string;
  };
  if (!res.ok) {
    throw new Error(raw.error || `Data performa tidak bisa dimuat (HTTP ${res.status})`);
  }
  return {
    platform: raw.platform ?? platform,
    days: raw.days ?? days,
    summary: { ...EMPTY_SUMMARY, ...(raw.summary ?? {}) },
    by_platform: Array.isArray(raw.by_platform) ? raw.by_platform : [],
    daily: Array.isArray(raw.daily) ? raw.daily : [],
    top_videos: Array.isArray(raw.top_videos) ? raw.top_videos : [],
  };
}

async function triggerAnalyticsSync(): Promise<SyncMetricsResponse> {
  const res = await fetch("/api/analytics/sync", { method: "POST" });
  const raw = (await res.json().catch(() => ({}))) as Partial<SyncMetricsResponse> & {
    error?: string;
  };
  if (!res.ok) {
    throw new Error(raw.error || `Data tidak bisa diperbarui (HTTP ${res.status})`);
  }
  return {
    synced: typeof raw.synced === "number" ? raw.synced : 0,
    errors: typeof raw.errors === "number" ? raw.errors : 0,
  };
}

function formatCompact(value: number): string {
  if (!Number.isFinite(value)) return "0";
  return value.toLocaleString("id-ID", { notation: "compact", maximumFractionDigits: 1 });
}

function formatFull(value: number): string {
  if (!Number.isFinite(value)) return "0";
  return Math.round(value).toLocaleString("id-ID");
}

function formatPercent(value: number): string {
  if (!Number.isFinite(value)) return "0%";
  return `${value.toLocaleString("id-ID", { maximumFractionDigits: 1 })}%`;
}

function formatShortDate(raw: string): string {
  if (!raw) return "--";
  const normalized = raw.includes("T") ? raw : `${raw}T00:00:00Z`;
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleDateString("id-ID", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

function formatPublishedAt(raw: string): string {
  if (!raw) return "--";
  const normalized = raw.includes("T") ? raw : `${raw.replace(" ", "T")}Z`;
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleDateString("id-ID", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

function platformDisplayName(platform: string): string {
  if (platform === "instagram" || platform === "tiktok" || platform === "youtube") {
    return PLATFORM_META[platform].shortLabel;
  }
  return platform;
}

export function AnalyticsTab({ accounts }: { accounts: Account[] }) {
  const [platform, setPlatform] = useState<AnalyticsPlatform>("all");
  const [days, setDays] = useState<DateRangeDays>(30);
  const [chartMetric, setChartMetric] = useState<ChartMetric>("views");
  const [hoveredBar, setHoveredBar] = useState<number | null>(null);

  const [data, setData] = useState<AnalyticsOverviewResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const [syncing, setSyncing] = useState<boolean>(false);
  const [syncFeedback, setSyncFeedback] = useState<NoticeMessage | null>(null);

  const loadOverview = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      setError(null);
      try {
        const res = await fetchAnalyticsOverview(platform, days, signal);
        if (!signal?.aborted) {
          setData(res);
        }
      } catch (err) {
        if (signal?.aborted) return;
        setError(
          err instanceof Error ? err.message : "Data performa tidak bisa dimuat"
        );
      } finally {
        if (!signal?.aborted) {
          setLoading(false);
        }
      }
    },
    [platform, days]
  );

  useEffect(() => {
    const controller = new AbortController();
    loadOverview(controller.signal);
    return () => controller.abort();
  }, [loadOverview]);

  async function handleSync() {
    setSyncing(true);
    setSyncFeedback(null);
    try {
      const res = await triggerAnalyticsSync();
      const summaryText =
        res.errors > 0
          ? `${res.synced} video diperbarui, ${res.errors} gagal.`
          : `${res.synced} video diperbarui.`;
      setSyncFeedback({
        kind: res.errors > 0 ? "err" : "ok",
        text: summaryText,
      });
      await loadOverview();
    } catch (err) {
      setSyncFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Data tidak bisa diperbarui",
      });
    } finally {
      setSyncing(false);
    }
  }

  // Baru YouTube yang izinnya cukup untuk membaca isi channel
  const channels = accounts.filter(
    (acc) => acc.platform === "youtube" && (platform === "all" || platform === "youtube")
  );
  const summary = data?.summary ?? EMPTY_SUMMARY;
  const daily = data?.daily ?? [];
  const topVideos = data?.top_videos ?? [];

  const platformCards = useMemo<PlatformBreakdown[]>(() => {
    const byKey = new Map<CanonicalPlatform, PlatformBreakdown>();
    for (const item of data?.by_platform ?? []) {
      byKey.set(item.platform, item);
    }
    return CANONICAL_PLATFORMS.map(
      (p) =>
        byKey.get(p) ?? {
          platform: p,
          views: 0,
          likes: 0,
          comments: 0,
          shares: 0,
          saves: 0,
          engagement_rate: 0,
          published: 0,
          failed: 0,
          pending: 0,
        }
    );
  }, [data]);

  const totalPlatformViews = useMemo(
    () => platformCards.reduce((acc, item) => acc + item.views, 0),
    [platformCards]
  );

  const totalPlatformPublished = useMemo(
    () => platformCards.reduce((acc, item) => acc + item.published, 0),
    [platformCards]
  );

  const completedJobs = summary.published_jobs + summary.failed_jobs;

  const chartStats = useMemo(() => {
    const values = daily.map((pt) => pt[chartMetric]);
    const maxVal = values.reduce((m, v) => (v > m ? v : m), 0);
    const totalVal = values.reduce((sum, v) => sum + v, 0);
    return { maxVal, totalVal };
  }, [daily, chartMetric]);

  const activePoint =
    hoveredBar !== null && daily[hoveredBar] ? daily[hoveredBar] : null;

  return (
    <div className="space-y-4">
      <PageHeader title="Performa">
        <Segmented label="Rentang waktu" value={days} onChange={setDays} options={DATE_RANGES} />
        <ActionButton tone="outline" compact disabled={syncing} onClick={handleSync}>
          <RefreshCw className={`h-4 w-4 ${syncing ? "animate-spin" : ""}`} />
          {syncing ? "Mengambil data" : "Perbarui data"}
        </ActionButton>
      </PageHeader>

      <Segmented
        label="Platform"
        value={platform}
        onChange={(p) => {
          setPlatform(p);
          setHoveredBar(null);
        }}
        options={PLATFORM_TABS}
      />

      {channels.length > 0 && (
        <section className="space-y-3 pb-4 pt-2">
          <h2 className="text-base">Di channel</h2>
          {channels.map((a) => (
            <ChannelPanel key={a.id} account={a} />
          ))}
        </section>
      )}
      {channels.length > 0 && <h2 className="text-base">Dikirim lewat zlftr</h2>}

      {syncFeedback && <Notice message={syncFeedback} onClose={() => setSyncFeedback(null)} />}

      {/* Load Error Banner */}
      {error && (
        <Panel className="flex flex-wrap items-center justify-between gap-3 p-3.5">
          <p role="alert" className="text-sm">{error}</p>
          <ActionButton
            type="button"
            tone="outline"
            compact
            onClick={() => loadOverview()}
          >
            Coba lagi
          </ActionButton>
        </Panel>
      )}

      <dl className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border lg:grid-cols-4">
        {[
          {
            label: "Tayangan",
            value: formatCompact(summary.total_views),
            note: `${formatCompact(summary.total_saves)} disimpan`,
          },
          {
            label: "Suka",
            value: formatCompact(summary.total_likes),
            note: `${formatCompact(summary.total_comments)} komentar, ${formatCompact(summary.total_shares)} dibagikan`,
          },
          {
            label: "Interaksi",
            value: formatPercent(summary.engagement_rate),
            note: "dari total tayangan",
          },
          {
            label: "Berhasil tayang",
            value: `${formatFull(summary.published_jobs)}/${formatFull(completedJobs)}`,
            note: `${formatFull(summary.failed_jobs)} gagal, ${formatFull(summary.pending_jobs)} menunggu`,
          },
        ].map((k) => (
          <div key={k.label} className="bg-card p-4">
            <dt className="text-[13px] text-muted-foreground">{k.label}</dt>
            {loading && !data ? (
              <dd>
                <Skeleton className="mt-2 h-9 w-24" />
                <Skeleton className="mt-2 h-5 w-32 max-w-full" />
              </dd>
            ) : (
              <>
                <dd className="score mt-2 text-4xl">{k.value}</dd>
                <dd className="mt-2 text-[13px] text-muted-foreground">{k.note}</dd>
              </>
            )}
          </div>
        ))}
      </dl>

      {/* Daily Performance Bar Chart */}
      <Panel className="p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-base">Per hari</h2>
            <p className="mt-0.5 text-xs text-muted-foreground">
              {activePoint
                ? `${formatShortDate(activePoint.date)}: ${formatFull(activePoint.views)} tayangan, ${formatFull(activePoint.likes)} suka, ${formatFull(activePoint.published)} post tayang`
                : data && `Hari tertinggi: ${formatFull(chartStats.maxVal)}`}
            </p>
          </div>

          <Segmented
            label="Metrik grafik"
            value={chartMetric}
            onChange={setChartMetric}
            options={CHART_METRICS}
          />
        </div>

        <div className="mt-4">
          {loading && !data ? (
            <Skeleton className="h-48 w-full" />
          ) : daily.length === 0 ? (
            <div className="flex h-44 flex-col items-center justify-center rounded-md border border-dashed border-border bg-background/50 text-center">
              <p className="text-xs font-medium">Belum ada data di rentang ini</p>
              <p className="mt-1 text-xs text-muted-foreground">
                Tayangkan video atau perbarui data untuk mengisinya.
              </p>
            </div>
          ) : (
            <DailyBarChart
              points={daily}
              metric={chartMetric}
              maxValue={chartStats.maxVal}
              hoveredIndex={hoveredBar}
              onHover={setHoveredBar}
            />
          )}
        </div>
      </Panel>

      {/* Per-Platform Breakdown Cards (only in All Platforms view) */}
      {platform === "all" && (
        <div className="space-y-2.5">
          <h2 className="pt-4 text-base">Per platform</h2>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {loading && !data
              ? CANONICAL_PLATFORMS.map((p) => <Skeleton key={p} className="h-48 rounded-lg" />)
              : platformCards.map((item) => {
              const meta = PLATFORM_META[item.platform];
              const sharePercent =
                totalPlatformViews > 0
                  ? (item.views / totalPlatformViews) * 100
                  : totalPlatformPublished > 0
                    ? (item.published / totalPlatformPublished) * 100
                    : 0;

              return (
                <button
                  key={item.platform}
                  type="button"
                  onClick={() => {
                    setPlatform(item.platform);
                    setHoveredBar(null);
                  }}
                  className="group rounded-lg border border-border bg-card p-4 text-left transition-colors hover:border-foreground/40 focus:outline-none focus:ring-1 focus:ring-ring"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <PlatformIcon platform={item.platform} />
                      <span className="text-sm font-medium">{meta.title}</span>
                    </div>
                    <ArrowUpRight className="h-3.5 w-3.5 text-muted-foreground transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground" />
                  </div>

                  <div className="mt-4 grid grid-cols-2 gap-3">
                    <div>
                      <div className="text-xs text-muted-foreground">
                        Tayangan
                      </div>
                      <div className="mt-0.5 score text-2xl">
                        {formatCompact(item.views)}
                      </div>
                    </div>
                    <div>
                      <div className="text-xs text-muted-foreground">
                        Interaksi
                      </div>
                      <div className="mt-0.5 score text-2xl">
                        {formatPercent(item.engagement_rate)}
                      </div>
                    </div>
                  </div>

                  {/* Relative Share Bar */}
                  <div className="mt-3.5">
                    <div className="mb-1 flex items-center justify-between text-xs text-muted-foreground">
                      <span>
                        {totalPlatformViews > 0 ? "Porsi tayangan" : "Porsi post"}
                      </span>
                      <span className="tabular-nums text-foreground">
                        {sharePercent.toFixed(0)}%
                      </span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
                      <div
                        className="h-full rounded-full bg-foreground/85 transition-all duration-300 group-hover:bg-foreground"
                        style={{
                          width: `${Math.max(sharePercent > 0 ? 3 : 0, Math.min(100, sharePercent))}%`,
                        }}
                      />
                    </div>
                  </div>

                  {/* Job counts footer */}
                  <div className="mt-3.5 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-2.5 text-xs text-muted-foreground">
                    <span>
                      {item.published} tayang, {item.failed} gagal
                      {item.pending > 0 ? `, ${item.pending} menunggu` : ""}
                    </span>
                    <span>{formatCompact(item.likes)} suka</span>
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* Top Performing Videos Table */}
      <Panel className="overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
          <h2 className="text-base">Video teratas</h2>
        </div>

        {loading && !data ? (
          <div className="space-y-2.5 p-4">
            {Array.from({ length: 4 }).map((_, idx) => (
              <Skeleton key={idx} className="h-9" />
            ))}
          </div>
        ) : topVideos.length === 0 ? (
          <div className="flex flex-col items-center justify-center px-6 py-12 text-center">
            <p className="text-sm font-medium">Belum ada data video</p>
            <p className="mt-1 max-w-md text-xs text-muted-foreground">
              Setelah video tayang, perbarui data untuk mengambil angkanya dari platform.
            </p>
            <ActionButton
              type="button"
              tone="outline"
              compact
              className="mt-4"
              disabled={syncing}
              onClick={handleSync}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${syncing ? "animate-spin" : ""}`} />
              {syncing ? "Mengambil data" : "Perbarui data"}
            </ActionButton>
          </div>
        ) : (
          <div className="relative overflow-x-auto">
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-background/60 text-xs text-muted-foreground">
                  <th className="w-10 px-4 py-2.5 font-medium">#</th>
                  <th className="min-w-[200px] px-3 py-2.5 font-medium">Video</th>
                  <th className="px-3 py-2.5 font-medium">Platform</th>
                  <th className="px-3 py-2.5 font-medium">Akun</th>
                  <th className="px-3 py-2.5 text-right font-medium">Tayangan</th>
                  <th className="px-3 py-2.5 text-right font-medium">Suka</th>
                  <th className="px-3 py-2.5 text-right font-medium">Komentar</th>
                  <th className="px-3 py-2.5 text-right font-medium">Dibagikan</th>
                  <th className="px-3 py-2.5 text-right font-medium">Interaksi</th>
                  <th className="w-12 px-4 py-2.5 text-right font-medium"><span className="sr-only">Tautan</span></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {topVideos.map((video, index) => (
                  <tr
                    key={video.job_id || `${video.post_id}-${index}`}
                    className="transition-colors hover:bg-muted/40"
                  >
                    <td className="px-4 py-3 text-xs tabular-nums text-muted-foreground">
                      {index + 1}
                    </td>
                    <td className="px-3 py-3">
                      <div className="max-w-[260px] truncate font-medium text-foreground" title={video.title}>
                        {video.title || "Tanpa judul"}
                      </div>
                      <div className="mt-0.5 text-xs text-muted-foreground">
                        {formatPublishedAt(video.published_at)}
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <span className="flex items-center gap-2">
                        {(video.platform === "instagram" ||
                          video.platform === "tiktok" ||
                          video.platform === "youtube") && (
                          <PlatformIcon platform={video.platform} className="h-4 w-4" />
                        )}
                        {platformDisplayName(video.platform)}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-xs text-muted-foreground">
                      <span className="block max-w-[140px] truncate" title={video.account_name}>
                        {video.account_name || "--"}
                      </span>
                    </td>
                    <td
                      className="px-3 py-3 text-right tabular-nums text-foreground"
                      title={formatFull(video.views)}
                    >
                      {formatCompact(video.views)}
                    </td>
                    <td
                      className="px-3 py-3 text-right tabular-nums text-muted-foreground"
                      title={formatFull(video.likes)}
                    >
                      {formatCompact(video.likes)}
                    </td>
                    <td
                      className="px-3 py-3 text-right tabular-nums text-muted-foreground"
                      title={formatFull(video.comments)}
                    >
                      {formatCompact(video.comments)}
                    </td>
                    <td
                      className="px-3 py-3 text-right tabular-nums text-muted-foreground"
                      title={formatFull(video.shares)}
                    >
                      {formatCompact(video.shares)}
                    </td>
                    <td className="px-3 py-3 text-right tabular-nums text-foreground">
                      {formatPercent(video.engagement_rate)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {video.permalink ? (
                        <a
                          href={video.permalink}
                          target="_blank"
                          rel="noreferrer"
                          aria-label={`Lihat ${video.title}`}
                          className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-border bg-background text-muted-foreground transition-colors hover:border-foreground/40 hover:bg-muted hover:text-foreground"
                        >
                          <ArrowUpRight className="h-3.5 w-3.5" />
                        </a>
                      ) : (
                        <span className="text-xs text-muted-foreground/50">
                          —
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </div>
  );
}

function DailyBarChart({
  points,
  metric,
  maxValue,
  hoveredIndex,
  onHover,
}: {
  points: DailyMetricPoint[];
  metric: ChartMetric;
  maxValue: number;
  hoveredIndex: number | null;
  onHover: (index: number | null) => void;
}) {
  const safeMax = maxValue > 0 ? maxValue : 1;
  const midValue = Math.round(maxValue / 2);

  // Pick evenly spaced X-axis label indices so 7D, 30D, and 90D never crowd
  const labelStep =
    points.length <= 10 ? 1 : points.length <= 35 ? 5 : 14;

  const hoveredPoint =
    hoveredIndex !== null && points[hoveredIndex] ? points[hoveredIndex] : null;
  const tooltipLeftPct =
    hoveredIndex !== null && points.length > 0
      ? ((hoveredIndex + 0.5) / points.length) * 100
      : 50;

  return (
    <div className="relative select-none">
      {/* Floating Hover Tooltip */}
      {hoveredPoint && hoveredIndex !== null && (
        <div
          className="pointer-events-none absolute -top-2 z-10 w-48 -translate-y-full rounded-md border border-border bg-background/95 p-2.5 shadow-lg backdrop-blur"
          style={{
            left: `clamp(0px, calc(${tooltipLeftPct}% - 96px), calc(100% - 192px))`,
          }}
        >
          <div className="border-b border-border pb-1 text-xs font-semibold text-foreground">
            {formatShortDate(hoveredPoint.date)}
          </div>
          <div className="mt-1.5 space-y-0.5 text-xs">
            <div className="flex justify-between">
              <span className="text-muted-foreground">Tayangan</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.views)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Suka</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.likes)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Komentar</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.comments)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Dibagikan</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.shares)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Post tayang</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.published)}
              </span>
            </div>
          </div>
        </div>
      )}

      <div className="grid grid-cols-[44px_1fr] gap-2">
        {/* Y-Axis Labels */}
        <div className="flex h-44 flex-col justify-between py-0.5 text-right text-xs tabular-nums text-muted-foreground">
          <span>{formatCompact(maxValue)}</span>
          <span>{maxValue > 1 ? formatCompact(midValue) : ""}</span>
          <span>0</span>
        </div>

        {/* Plot Area */}
        <div className="relative">
          {/* Horizontal Reference Lines */}
          <div className="pointer-events-none absolute inset-0 flex h-44 flex-col justify-between">
            <div className="border-t border-dashed border-border/70" />
            <div className="border-t border-dashed border-border/50" />
            <div className="border-t border-border" />
          </div>

          {/* Bars */}
          <div
            className="relative flex h-44 items-end gap-[2px] sm:gap-1"
            onMouseLeave={() => onHover(null)}
          >
            {points.map((pt, idx) => {
              const value = pt[metric];
              const ratio = value / safeMax;
              const heightPct =
                value > 0 ? Math.max(3, Math.round(ratio * 100)) : 0;
              const isHovered = hoveredIndex === idx;

              return (
                <button
                  key={pt.date}
                  type="button"
                  onMouseEnter={() => onHover(idx)}
                  onFocus={() => onHover(idx)}
                  onBlur={() => onHover(null)}
                  aria-label={`${formatShortDate(pt.date)}: ${formatFull(value)}`}
                  className="group relative flex h-full flex-1 items-end justify-center focus:outline-none"
                >
                  {/* Subtle hover column highlight */}
                  <span
                    className={`pointer-events-none absolute inset-0 rounded-sm transition-colors ${
                      isHovered ? "bg-muted/40" : "bg-transparent"
                    }`}
                  />
                  {/* Bar */}
                  <span
                    className={`grow-up relative w-full max-w-[28px] rounded-t-[2px] transition-all duration-150 ${
                      value === 0
                        ? "h-[2px] bg-border/60"
                        : isHovered
                          ? "bg-foreground"
                          : "bg-foreground/70 group-hover:bg-foreground"
                    }`}
                    style={value > 0 ? { height: `${heightPct}%` } : undefined}
                  />
                </button>
              );
            })}
          </div>

          {/* X-Axis Labels */}
          <div className="mt-2 flex items-center justify-between text-xs text-muted-foreground">
            {points.map((pt, idx) => {
              const show =
                idx === 0 ||
                idx === points.length - 1 ||
                (idx % labelStep === 0 && points.length - 1 - idx >= Math.ceil(labelStep / 2));
              return (
                <span
                  key={pt.date}
                  className={`flex w-0 flex-1 justify-center whitespace-nowrap ${
                    show ? "opacity-100" : "opacity-0"
                  }`}
                >
                  {show ? formatShortDate(pt.date) : ""}
                </span>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}
