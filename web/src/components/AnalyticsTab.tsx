import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Activity,
  AlertCircle,
  ArrowUpRight,
  BarChart3,
  CheckCircle2,
  Eye,
  Heart,
  MessageSquare,
  RefreshCw,
  TrendingUp,
  Video,
  X,
} from "lucide-react";
import { ActionButton, Panel, StatusPill } from "@/components/ui/primitives";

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

const PLATFORM_TABS: { key: AnalyticsPlatform; label: string }[] = [
  { key: "all", label: "All Platforms" },
  { key: "instagram", label: "Instagram" },
  { key: "tiktok", label: "TikTok" },
  { key: "youtube", label: "YouTube" },
];

const DATE_RANGES: { value: DateRangeDays; label: string }[] = [
  { value: 7, label: "7D" },
  { value: 30, label: "30D" },
  { value: 90, label: "90D" },
];

const CHART_METRICS: { key: ChartMetric; label: string }[] = [
  { key: "views", label: "Views" },
  { key: "likes", label: "Likes" },
  { key: "published", label: "Published" },
];

const PLATFORM_META: Record<
  CanonicalPlatform,
  { title: string; shortLabel: string; tag: string }
> = {
  instagram: { title: "Instagram Reels", shortLabel: "Instagram", tag: "IG" },
  tiktok: { title: "TikTok", shortLabel: "TikTok", tag: "TT" },
  youtube: { title: "YouTube Shorts", shortLabel: "YouTube", tag: "YT" },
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
    throw new Error(raw.error || `Failed to load analytics (HTTP ${res.status})`);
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
    throw new Error(raw.error || `Metrics sync failed (HTTP ${res.status})`);
  }
  return {
    synced: typeof raw.synced === "number" ? raw.synced : 0,
    errors: typeof raw.errors === "number" ? raw.errors : 0,
  };
}

function formatCompact(value: number): string {
  if (!Number.isFinite(value)) return "0";
  const abs = Math.abs(value);
  if (abs >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(1)}B`;
  if (abs >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}M`;
  if (abs >= 10_000) return `${(value / 1_000).toFixed(1)}K`;
  if (abs >= 1_000) return `${(value / 1_000).toFixed(2)}K`;
  return Math.round(value).toLocaleString("en-US");
}

function formatFull(value: number): string {
  if (!Number.isFinite(value)) return "0";
  return Math.round(value).toLocaleString("en-US");
}

function formatPercent(value: number, decimals = 2): string {
  if (!Number.isFinite(value)) return "0.0%";
  return `${value.toFixed(decimals)}%`;
}

function formatShortDate(raw: string): string {
  if (!raw) return "--";
  const normalized = raw.includes("T") ? raw : `${raw}T00:00:00Z`;
  const d = new Date(normalized);
  if (Number.isNaN(d.getTime())) return raw;
  return d.toLocaleDateString("en-US", {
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
  return d.toLocaleDateString("en-US", {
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

export function AnalyticsTab() {
  const [platform, setPlatform] = useState<AnalyticsPlatform>("all");
  const [days, setDays] = useState<DateRangeDays>(30);
  const [chartMetric, setChartMetric] = useState<ChartMetric>("views");
  const [hoveredBar, setHoveredBar] = useState<number | null>(null);

  const [data, setData] = useState<AnalyticsOverviewResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  const [syncing, setSyncing] = useState<boolean>(false);
  const [syncFeedback, setSyncFeedback] = useState<{
    kind: "ok" | "err";
    text: string;
  } | null>(null);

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
          err instanceof Error ? err.message : "Failed to load analytics overview"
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
          ? `Synced ${res.synced} video${res.synced === 1 ? "" : "s"} (${res.errors} error${res.errors === 1 ? "" : "s"})`
          : `Synced ${res.synced} video${res.synced === 1 ? "" : "s"} successfully`;
      setSyncFeedback({
        kind: res.errors > 0 && res.synced === 0 ? "err" : "ok",
        text: summaryText,
      });
      await loadOverview();
    } catch (err) {
      setSyncFeedback({
        kind: "err",
        text: err instanceof Error ? err.message : "Metrics sync failed",
      });
    } finally {
      setSyncing(false);
    }
  }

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

  const commentsAndShares = summary.total_comments + summary.total_shares;
  const completedJobs = summary.published_jobs + summary.failed_jobs;
  const clampedSuccessRate = Math.max(0, Math.min(100, summary.success_rate));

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
      {/* Header & Controls */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h2 className="text-sm font-semibold">Analytics & Performance</h2>
            <StatusPill
              label={platform === "all" ? `ALL · ${days}D` : `${platform} · ${days}D`}
              muted
            />
          </div>
          <p className="mt-0.5 text-xs text-muted-foreground">
            Cross-platform reach, engagement, and publish reliability across Reels, TikTok, and Shorts.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Date Range Selector */}
          <div
            className="inline-flex rounded-md border border-border bg-card p-0.5"
            role="group"
            aria-label="Date range"
          >
            {DATE_RANGES.map((range) => (
              <button
                key={range.value}
                type="button"
                onClick={() => setDays(range.value)}
                className={`rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                  days === range.value
                    ? "bg-muted font-medium text-foreground"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {range.label}
              </button>
            ))}
          </div>

          {/* Sync Metrics Button */}
          <ActionButton
            type="button"
            tone="outline"
            compact
            disabled={syncing}
            onClick={handleSync}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${syncing ? "animate-spin" : ""}`} />
            {syncing ? "Syncing..." : "Sync Metrics"}
          </ActionButton>
        </div>
      </div>

      {/* Platform Filter Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div
          className="inline-flex flex-wrap rounded-md border border-border bg-card p-0.5"
          role="tablist"
          aria-label="Platform filter"
        >
          {PLATFORM_TABS.map((tab) => (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={platform === tab.key}
              onClick={() => {
                setPlatform(tab.key);
                setHoveredBar(null);
              }}
              className={`rounded px-3 py-1.5 text-xs transition-colors ${
                platform === tab.key
                  ? "bg-muted font-medium text-foreground"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>

        {platform !== "all" && (
          <button
            type="button"
            onClick={() => setPlatform("all")}
            className="font-mono text-[11px] text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
          >
            Back to all platforms
          </button>
        )}
      </div>

      {/* Sync Feedback Banner */}
      {syncFeedback && (
        <div className="flex items-center justify-between gap-2 rounded-md border border-border bg-card px-3.5 py-2 text-xs">
          <div className="flex items-center gap-2">
            {syncFeedback.kind === "ok" ? (
              <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-foreground" />
            ) : (
              <AlertCircle className="h-3.5 w-3.5 shrink-0 text-foreground" />
            )}
            <span className="font-mono text-[11px]">{syncFeedback.text}</span>
          </div>
          <button
            type="button"
            onClick={() => setSyncFeedback(null)}
            className="text-muted-foreground hover:text-foreground"
            aria-label="Dismiss sync status"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {/* Load Error Banner */}
      {error && (
        <Panel className="flex flex-wrap items-center justify-between gap-3 p-3.5">
          <div className="flex items-center gap-2 text-xs">
            <AlertCircle className="h-4 w-4 shrink-0 text-foreground" />
            <span className="text-muted-foreground">{error}</span>
          </div>
          <ActionButton
            type="button"
            tone="outline"
            compact
            onClick={() => loadOverview()}
          >
            Retry
          </ActionButton>
        </Panel>
      )}

      {/* KPI Summary Grid */}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {loading && !data ? (
          Array.from({ length: 6 }).map((_, idx) => (
            <Panel key={idx} className="space-y-3 p-4">
              <div className="h-3 w-24 animate-pulse rounded bg-muted" />
              <div className="h-7 w-28 animate-pulse rounded bg-muted" />
              <div className="h-3 w-36 animate-pulse rounded bg-muted" />
            </Panel>
          ))
        ) : (
          <>
            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Total Views</span>
                <Eye className="h-3.5 w-3.5" />
              </div>
              <div
                className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight"
                title={formatFull(summary.total_views)}
              >
                {formatCompact(summary.total_views)}
              </div>
              <div className="mt-1.5 flex items-center justify-between font-mono text-[11px] text-muted-foreground">
                <span>{formatFull(summary.total_views)} exact</span>
                {summary.total_saves > 0 && (
                  <span>{formatCompact(summary.total_saves)} saves</span>
                )}
              </div>
            </Panel>

            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Total Likes</span>
                <Heart className="h-3.5 w-3.5" />
              </div>
              <div
                className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight"
                title={formatFull(summary.total_likes)}
              >
                {formatCompact(summary.total_likes)}
              </div>
              <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">
                {summary.total_views > 0
                  ? `${formatPercent((summary.total_likes / summary.total_views) * 100)} like ratio`
                  : `${formatFull(summary.total_likes)} likes in ${days}D`}
              </div>
            </Panel>

            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Comments & Shares</span>
                <MessageSquare className="h-3.5 w-3.5" />
              </div>
              <div
                className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight"
                title={formatFull(commentsAndShares)}
              >
                {formatCompact(commentsAndShares)}
              </div>
              <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">
                {formatCompact(summary.total_comments)} comments ·{" "}
                {formatCompact(summary.total_shares)} shares
              </div>
            </Panel>

            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Engagement Rate</span>
                <TrendingUp className="h-3.5 w-3.5" />
              </div>
              <div className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight">
                {formatPercent(summary.engagement_rate, 2)}
              </div>
              <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">
                interactions / total views
              </div>
            </Panel>

            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Published Jobs</span>
                <CheckCircle2 className="h-3.5 w-3.5" />
              </div>
              <div className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight">
                {formatFull(summary.published_jobs)}
              </div>
              <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">
                {formatFull(summary.total_posts)} posts ·{" "}
                {formatFull(summary.pending_jobs)} pending ·{" "}
                {formatFull(summary.failed_jobs)} failed
              </div>
            </Panel>

            <Panel className="p-4">
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>Publish Success Rate</span>
                <Activity className="h-3.5 w-3.5" />
              </div>
              <div className="mt-2 font-mono text-2xl font-semibold tabular-nums tracking-tight">
                {formatPercent(summary.success_rate, 1)}
              </div>
              <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-muted">
                <div
                  className="h-full rounded-full bg-foreground transition-all duration-300"
                  style={{ width: `${clampedSuccessRate}%` }}
                />
              </div>
              <div className="mt-1.5 font-mono text-[11px] text-muted-foreground">
                {formatFull(summary.published_jobs)} / {formatFull(completedJobs)} completed
              </div>
            </Panel>
          </>
        )}
      </div>

      {/* Daily Performance Bar Chart */}
      <Panel className="p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <BarChart3 className="h-4 w-4 text-muted-foreground" />
              <h3 className="text-sm font-medium">Daily Performance</h3>
            </div>
            <p className="mt-0.5 font-mono text-[11px] text-muted-foreground">
              {activePoint ? (
                <span>
                  {formatShortDate(activePoint.date)} —{" "}
                  <span className="text-foreground">
                    {formatFull(activePoint.views)} views
                  </span>{" "}
                  · {formatFull(activePoint.likes)} likes ·{" "}
                  {formatFull(activePoint.comments)} comments ·{" "}
                  {formatFull(activePoint.shares)} shares ·{" "}
                  {formatFull(activePoint.published)} published
                </span>
              ) : (
                <span>
                  Period total:{" "}
                  <span className="text-foreground">
                    {formatFull(chartStats.totalVal)} {chartMetric}
                  </span>{" "}
                  · Peak day: {formatFull(chartStats.maxVal)}
                </span>
              )}
            </p>
          </div>

          <div
            className="inline-flex rounded-md border border-border bg-background p-0.5"
            role="group"
            aria-label="Chart metric"
          >
            {CHART_METRICS.map((m) => (
              <button
                key={m.key}
                type="button"
                onClick={() => setChartMetric(m.key)}
                className={`rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                  chartMetric === m.key
                    ? "bg-muted font-medium text-foreground"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {m.label}
              </button>
            ))}
          </div>
        </div>

        <div className="mt-4">
          {loading && !data ? (
            <div className="h-48 w-full animate-pulse rounded-md bg-muted/60" />
          ) : daily.length === 0 ? (
            <div className="flex h-44 flex-col items-center justify-center rounded-md border border-dashed border-border bg-background/50 text-center">
              <p className="text-xs font-medium">No daily activity in this window</p>
              <p className="mt-1 text-[11px] text-muted-foreground">
                Publish videos or sync metrics to populate the {days}-day trend.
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
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Platform Breakdown
            </h3>
            <span className="font-mono text-[11px] text-muted-foreground">
              Click a platform to drill down
            </span>
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            {platformCards.map((item) => {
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
                      <span className="inline-flex h-6 w-6 items-center justify-center rounded border border-border bg-background font-mono text-[10px] font-semibold text-foreground">
                        {meta.tag}
                      </span>
                      <span className="text-sm font-medium">{meta.title}</span>
                    </div>
                    <ArrowUpRight className="h-3.5 w-3.5 text-muted-foreground transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-foreground" />
                  </div>

                  <div className="mt-4 grid grid-cols-2 gap-3">
                    <div>
                      <div className="font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                        Views
                      </div>
                      <div className="mt-0.5 font-mono text-lg font-semibold tabular-nums">
                        {formatCompact(item.views)}
                      </div>
                    </div>
                    <div>
                      <div className="font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                        Engagement
                      </div>
                      <div className="mt-0.5 font-mono text-lg font-semibold tabular-nums">
                        {formatPercent(item.engagement_rate, 2)}
                      </div>
                    </div>
                  </div>

                  {/* Relative Share Bar */}
                  <div className="mt-3.5">
                    <div className="mb-1 flex items-center justify-between font-mono text-[10px] text-muted-foreground">
                      <span>
                        {totalPlatformViews > 0 ? "VIEW SHARE" : "PUBLISH SHARE"}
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
                  <div className="mt-3.5 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-2.5 font-mono text-[11px] text-muted-foreground">
                    <span>
                      <span className="text-foreground">{item.published}</span> pub
                      {" · "}
                      <span>{item.failed}</span> fail
                      {item.pending > 0 ? ` · ${item.pending} pend` : ""}
                    </span>
                    <span>{formatCompact(item.likes)} likes</span>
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
          <div className="flex items-center gap-2">
            <Video className="h-4 w-4 text-muted-foreground" />
            <h3 className="text-sm font-medium">Top Performing Videos</h3>
          </div>
          <StatusPill label={`${topVideos.length} VIDEOS`} muted />
        </div>

        {loading && !data ? (
          <div className="space-y-2.5 p-4">
            {Array.from({ length: 4 }).map((_, idx) => (
              <div key={idx} className="h-9 animate-pulse rounded bg-muted/60" />
            ))}
          </div>
        ) : topVideos.length === 0 ? (
          <div className="flex flex-col items-center justify-center px-6 py-12 text-center">
            <p className="text-sm font-medium">No published video metrics yet</p>
            <p className="mt-1 max-w-md text-xs text-muted-foreground">
              Once jobs finish publishing to Instagram, TikTok, or YouTube, click{" "}
              <span className="font-mono text-foreground">Sync Metrics</span> to
              pull live views, likes, comments, and shares.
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
              {syncing ? "Syncing..." : "Sync Metrics Now"}
            </ActionButton>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr className="border-b border-border bg-background/60 font-mono text-[10px] uppercase tracking-wider text-muted-foreground">
                  <th className="w-10 px-4 py-2.5 font-medium">#</th>
                  <th className="min-w-[200px] px-3 py-2.5 font-medium">Video</th>
                  <th className="px-3 py-2.5 font-medium">Platform</th>
                  <th className="px-3 py-2.5 font-medium">Account</th>
                  <th className="px-3 py-2.5 text-right font-medium">Views</th>
                  <th className="px-3 py-2.5 text-right font-medium">Likes</th>
                  <th className="px-3 py-2.5 text-right font-medium">Comments</th>
                  <th className="px-3 py-2.5 text-right font-medium">Shares</th>
                  <th className="px-3 py-2.5 text-right font-medium">Eng. %</th>
                  <th className="w-12 px-4 py-2.5 text-right font-medium">Link</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {topVideos.map((video, index) => (
                  <tr
                    key={video.job_id || `${video.post_id}-${index}`}
                    className="transition-colors hover:bg-muted/40"
                  >
                    <td className="px-4 py-3 font-mono text-[11px] tabular-nums text-muted-foreground">
                      {String(index + 1).padStart(2, "0")}
                    </td>
                    <td className="px-3 py-3">
                      <div className="max-w-[260px] truncate font-medium text-foreground" title={video.title}>
                        {video.title || "Untitled video"}
                      </div>
                      <div className="mt-0.5 font-mono text-[10px] text-muted-foreground">
                        {formatPublishedAt(video.published_at)}
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <StatusPill label={platformDisplayName(video.platform)} muted />
                    </td>
                    <td className="px-3 py-3 font-mono text-[11px] text-muted-foreground">
                      <span className="block max-w-[140px] truncate" title={video.account_name}>
                        {video.account_name || "--"}
                      </span>
                    </td>
                    <td
                      className="px-3 py-3 text-right font-mono tabular-nums text-foreground"
                      title={formatFull(video.views)}
                    >
                      {formatCompact(video.views)}
                    </td>
                    <td
                      className="px-3 py-3 text-right font-mono tabular-nums text-muted-foreground"
                      title={formatFull(video.likes)}
                    >
                      {formatCompact(video.likes)}
                    </td>
                    <td
                      className="px-3 py-3 text-right font-mono tabular-nums text-muted-foreground"
                      title={formatFull(video.comments)}
                    >
                      {formatCompact(video.comments)}
                    </td>
                    <td
                      className="px-3 py-3 text-right font-mono tabular-nums text-muted-foreground"
                      title={formatFull(video.shares)}
                    >
                      {formatCompact(video.shares)}
                    </td>
                    <td className="px-3 py-3 text-right font-mono tabular-nums text-foreground">
                      {formatPercent(video.engagement_rate, 2)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {video.permalink ? (
                        <a
                          href={video.permalink}
                          target="_blank"
                          rel="noreferrer"
                          title="Open published video"
                          className="inline-flex h-7 w-7 items-center justify-center rounded-md border border-border bg-background text-muted-foreground transition-colors hover:border-foreground/40 hover:bg-muted hover:text-foreground"
                        >
                          <ArrowUpRight className="h-3.5 w-3.5" />
                        </a>
                      ) : (
                        <span className="font-mono text-[11px] text-muted-foreground/50">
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
          <div className="border-b border-border pb-1 font-mono text-[11px] font-semibold text-foreground">
            {formatShortDate(hoveredPoint.date)}
          </div>
          <div className="mt-1.5 space-y-0.5 font-mono text-[10px]">
            <div className="flex justify-between">
              <span className="text-muted-foreground">Views</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.views)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Likes</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.likes)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Comments</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.comments)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Shares</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.shares)}
              </span>
            </div>
            <div className="flex justify-between">
              <span className="text-muted-foreground">Published</span>
              <span className="tabular-nums text-foreground">
                {formatFull(hoveredPoint.published)}
              </span>
            </div>
          </div>
        </div>
      )}

      <div className="grid grid-cols-[44px_1fr] gap-2">
        {/* Y-Axis Labels */}
        <div className="flex h-44 flex-col justify-between py-0.5 text-right font-mono text-[10px] tabular-nums text-muted-foreground">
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
                  aria-label={`${formatShortDate(pt.date)}: ${formatFull(value)} ${metric}`}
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
                    className={`relative w-full max-w-[28px] rounded-t-[2px] transition-all duration-150 ${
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
          <div className="mt-2 flex items-center justify-between font-mono text-[10px] text-muted-foreground">
            {points.map((pt, idx) => {
              const show =
                idx === 0 ||
                idx === points.length - 1 ||
                (idx % labelStep === 0 && points.length - 1 - idx >= Math.ceil(labelStep / 2));
              return (
                <span
                  key={pt.date}
                  className={`flex-1 truncate text-center ${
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
