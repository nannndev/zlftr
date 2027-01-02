import { useEffect, useState } from "react";
import { PlatformIcon } from "@/components/PlatformIcon";
import { ActionButton, Notice, Panel, Skeleton, StatusPill } from "@/components/ui/primitives";
import { Account, Channel, fetchChannel } from "@/lib/api";
import { cn } from "@/lib/utils";

const PRIVACY: Record<string, string> = { private: "Pribadi", unlisted: "Tidak publik" };
const SHORT_LIST = 5;

const compact = (n: number) =>
  n.toLocaleString("id-ID", { notation: "compact", maximumFractionDigits: 1 });

/** Angka channel dan video terbarunya, langsung dari platformnya. */
export function ChannelPanel({ account }: { account: Account }) {
  const [channel, setChannel] = useState<Channel | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [attempt, setAttempt] = useState(0);
  const [all, setAll] = useState(false);

  useEffect(() => {
    let stale = false;
    setError(null);
    fetchChannel(account.id).then(
      (c) => !stale && setChannel(c),
      (err) => !stale && setError(err instanceof Error ? err.message : "Channel tidak bisa dimuat.")
    );
    return () => {
      stale = true;
    };
  }, [account.id, attempt]);

  const videos = channel?.videos ?? [];
  const youtube = account.platform === "youtube";
  const total = channel?.views ?? channel?.likes;
  return (
    <Panel className="overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-x-8 gap-y-4 p-4">
        <h3 className="flex min-w-0 items-center gap-2.5 font-medium">
          <PlatformIcon platform={account.platform} />
          <span className="truncate">{account.display_name}</span>
        </h3>
        {channel ? (
          <dl className="flex flex-wrap gap-x-8 gap-y-3">
            {[
              [youtube ? "Subscriber" : "Pengikut", channel.subscribers === undefined ? "Disembunyikan" : compact(channel.subscribers)],
              ...(total === undefined
                ? []
                : [[youtube ? "Total tayangan" : "Total suka", compact(total)]]),
              [account.platform === "instagram" ? "Postingan" : "Video publik", compact(channel.video_count)],
            ].map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="score mt-1 text-2xl">{value}</dd>
              </div>
            ))}
          </dl>
        ) : (
          !error && <Skeleton className="h-10 w-56" />
        )}
      </div>

      {error && (
        <div className="space-y-3 px-4 pb-4">
          <Notice message={{ kind: "err", text: error }} />
          <ActionButton tone="outline" compact onClick={() => setAttempt((n) => n + 1)}>
            Muat lagi
          </ActionButton>
        </div>
      )}
      {!channel && !error && (
        <div className="space-y-3 border-t border-border p-4">
          <Skeleton className="h-14" />
          <Skeleton className="h-14" />
        </div>
      )}
      {channel && videos.length === 0 && (
        <p className="border-t border-border p-4 text-sm text-muted-foreground">
          {youtube ? "Belum ada video di channel ini." : "Belum ada video publik di akun ini."}
        </p>
      )}
      {videos.length > 0 && (
        <ul className="divide-y divide-border border-t border-border">
          {(all ? videos : videos.slice(0, SHORT_LIST)).map((v) => (
            <li key={v.id}>
              <a
                href={v.url}
                target="_blank"
                rel="noreferrer"
                className="flex items-center gap-4 px-4 py-3 -outline-offset-2 hover:bg-muted/50"
              >
                <img
                  src={v.thumbnail}
                  alt=""
                  loading="lazy"
                  className={cn(
                    "shrink-0 rounded bg-muted object-cover",
                    youtube ? "aspect-video w-24" : "aspect-[3/4] w-12"
                  )}
                />
                <span className="min-w-0 flex-1">
                  <span className="line-clamp-2 break-words text-sm font-medium">{v.title}</span>
                  <span className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-muted-foreground">
                    {new Date(v.published_at).toLocaleDateString("id-ID", { dateStyle: "medium" })}
                    {PRIVACY[v.privacy] && <StatusPill muted label={PRIVACY[v.privacy]} />}
                    <span>{compact(v.likes)} suka</span>
                    <span>{compact(v.comments)} komentar</span>
                  </span>
                </span>
                {v.views !== undefined && (
                  <span className="shrink-0 text-right">
                    <span className="score block text-2xl">{compact(v.views)}</span>
                    <span className="text-xs text-muted-foreground">tayangan</span>
                  </span>
                )}
              </a>
            </li>
          ))}
        </ul>
      )}
      {videos.length > SHORT_LIST && (
        <div className="border-t border-border p-2">
          <ActionButton tone="ghost" compact className="w-full" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? "Tampilkan lebih sedikit" : `Tampilkan ${videos.length} video terbaru`}
          </ActionButton>
        </div>
      )}
    </Panel>
  );
}
