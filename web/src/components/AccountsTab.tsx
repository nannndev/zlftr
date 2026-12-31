import { useState } from "react";
import { CheckCircle2, KeyRound, RefreshCw, Trash2 } from "lucide-react";
import { ActionButton, Panel, StatusPill } from "@/components/ui/primitives";
import {
  Account,
  PlatformName,
  deleteAccount,
  parseSQLiteDate,
  refreshAccount,
} from "@/lib/api";

interface AccountsTabProps {
  accounts: Account[];
  configured: Record<string, boolean>;
  onRefresh: () => void;
}

const PLATFORMS: {
  key: PlatformName;
  name: string;
  api: string;
  note: string;
  envHint: string;
}[] = [
  {
    key: "instagram",
    name: "Instagram Reels",
    api: "Instagram Graph API v21",
    note: "Wajib akun Business / Creator terhubung ke Facebook Page. Token long-lived di-refresh otomatis.",
    envHint: "META_APP_ID & META_APP_SECRET",
  },
  {
    key: "tiktok",
    name: "TikTok",
    api: "Content Posting API v2",
    note: "Menggunakan PULL_FROM_URL dari Cloudflare R2. Default SELF_ONLY sebelum app lolos audit publik.",
    envHint: "TIKTOK_CLIENT_KEY & TIKTOK_CLIENT_SECRET",
  },
  {
    key: "youtube",
    name: "YouTube Shorts",
    api: "YouTube Data API v3",
    note: "Resumable upload langsung dari disk lokal. Set OAuth Consent Screen ke Production agar refresh token awet.",
    envHint: "YOUTUBE_CLIENT_ID & YOUTUBE_CLIENT_SECRET",
  },
];

export function AccountsTab({
  accounts,
  configured,
  onRefresh,
}: AccountsTabProps) {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<string | null>(null);

  async function handleRefreshToken(id: string) {
    setBusyId(id);
    setFeedback(null);
    try {
      await refreshAccount(id);
      setFeedback("Token OAuth berhasil diperbarui.");
      onRefresh();
    } catch (err) {
      setFeedback(err instanceof Error ? err.message : "Refresh token gagal");
    } finally {
      setBusyId(null);
    }
  }

  async function handleDisconnect(id: string) {
    setBusyId(id);
    setFeedback(null);
    try {
      await deleteAccount(id);
      onRefresh();
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-4">
      {feedback && (
        <div className="rounded-md border border-border bg-card px-3 py-2 font-mono text-xs text-foreground">
          {feedback}
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        {PLATFORMS.map((p) => {
          const isCfg = !!configured[p.key];
          const connected = accounts.filter((a) => a.platform === p.key);

          return (
            <Panel key={p.key} className="flex flex-col justify-between p-4">
              <div className="space-y-3">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold">{p.name}</h3>
                    <div className="font-mono text-[11px] text-muted-foreground">
                      {p.api}
                    </div>
                  </div>
                  <StatusPill
                    label={isCfg ? "OAUTH READY" : "ENV KOSONG"}
                    muted={!isCfg}
                  />
                </div>

                <p className="text-xs leading-relaxed text-muted-foreground">
                  {p.note}
                </p>

                {!isCfg && (
                  <div className="flex items-center gap-1.5 rounded-md border border-dashed border-border bg-background px-2.5 py-1.5 font-mono text-[10px] text-muted-foreground">
                    <KeyRound className="h-3 w-3 shrink-0" />
                    <span>Isi {p.envHint} di .env</span>
                  </div>
                )}

                {/* Connected Accounts List */}
                {connected.length > 0 && (
                  <div className="space-y-2 border-t border-border pt-3">
                    {connected.map((acc) => (
                      <div
                        key={acc.id}
                        className="rounded-md border border-border bg-background p-2.5"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <div className="flex items-center gap-1.5 truncate">
                            <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-foreground" />
                            <span className="truncate text-xs font-medium">
                              {acc.display_name}
                            </span>
                          </div>
                          <StatusPill
                            label={acc.status}
                            muted={acc.status !== "active"}
                          />
                        </div>
                        {acc.token_expires_at && (
                          <div className="mt-1 font-mono text-[10px] text-muted-foreground">
                            Exp:{" "}
                            {parseSQLiteDate(acc.token_expires_at).toLocaleDateString("id-ID")}
                          </div>
                        )}
                        <div className="mt-2 flex items-center gap-1.5">
                          <ActionButton
                            tone="outline"
                            compact
                            className="flex-1"
                            disabled={busyId === acc.id || !isCfg}
                            onClick={() => handleRefreshToken(acc.id)}
                          >
                            <RefreshCw className="h-3 w-3" />
                            Refresh
                          </ActionButton>
                          <ActionButton
                            tone="ghost"
                            compact
                            disabled={busyId === acc.id}
                            onClick={() => handleDisconnect(acc.id)}
                            title="Putuskan akun"
                          >
                            <Trash2 className="h-3 w-3" />
                          </ActionButton>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <a
                href={isCfg ? `/api/oauth/${p.key}/start` : undefined}
                onClick={(e) => {
                  if (!isCfg) e.preventDefault();
                }}
                className="mt-4 block"
              >
                <ActionButton
                  tone="outline"
                  compact
                  disabled={!isCfg}
                  className="w-full"
                >
                  {connected.length > 0 ? "Tambah / Hubungkan Ulang" : "Hubungkan OAuth"}
                </ActionButton>
              </a>
            </Panel>
          );
        })}
      </div>
    </div>
  );
}
