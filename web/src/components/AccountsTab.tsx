import { useState } from "react";
import {
  ActionButton,
  ConfirmDialog,
  Notice,
  NoticeMessage,
  PageHeader,
  Panel,
  Skeleton,
} from "@/components/ui/primitives";
import { PlatformIcon } from "@/components/PlatformIcon";
import {
  Account,
  PLATFORM_LABEL,
  PlatformName,
  deleteAccount,
  parseSQLiteDate,
  refreshAccount,
} from "@/lib/api";
import { cn } from "@/lib/utils";

interface AccountsTabProps {
  loading: boolean;
  accounts: Account[];
  configured: Record<string, boolean>;
  onRefresh: () => void;
}

const PLATFORMS: { key: PlatformName; note: string; env: [string, string] }[] = [
  {
    key: "instagram",
    note: "Perlu akun Business atau Creator yang terhubung ke Halaman Facebook, dan R2 yang sudah diatur.",
    env: ["META_APP_ID", "META_APP_SECRET"],
  },
  {
    key: "tiktok",
    note: "Sebelum aplikasi lolos audit TikTok, video hanya bisa tayang untuk diri sendiri. Perlu R2 yang sudah diatur.",
    env: ["TIKTOK_CLIENT_KEY", "TIKTOK_CLIENT_SECRET"],
  },
  {
    key: "youtube",
    note: "Ubah OAuth consent screen ke Production supaya login tidak habis setiap 7 hari.",
    env: ["YOUTUBE_CLIENT_ID", "YOUTUBE_CLIENT_SECRET"],
  },
];

export function AccountsTab({ loading, accounts, configured, onRefresh }: AccountsTabProps) {
  const [busyId, setBusyId] = useState<string | null>(null);
  const [notice, setNotice] = useState<NoticeMessage | null>(null);
  const [removing, setRemoving] = useState<Account | null>(null);

  async function handleRefreshToken(acc: Account) {
    setBusyId(acc.id);
    setNotice(null);
    try {
      await refreshAccount(acc.id);
      setNotice({ kind: "ok", text: `Login ${acc.display_name} diperpanjang.` });
      onRefresh();
    } catch (err) {
      setNotice({
        kind: "err",
        text: err instanceof Error ? err.message : "Login tidak bisa diperpanjang.",
      });
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div>
      <PageHeader title="Akun" />
      {notice && <Notice className="mb-6" message={notice} onClose={() => setNotice(null)} />}

      <div className="space-y-4">
        {PLATFORMS.map((p) => {
          const ready = !!configured[p.key];
          const connected = accounts.filter((a) => a.platform === p.key);
          return (
            <Panel key={p.key} className="p-5">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="min-w-0 flex-1 basis-64">
                  <h2 className="flex items-center gap-2.5 text-lg">
                    <PlatformIcon platform={p.key} className="h-6 w-6" />
                    {PLATFORM_LABEL[p.key]}
                  </h2>
                  <p className="mt-1 max-w-prose text-sm leading-relaxed text-muted-foreground">
                    {p.note}
                  </p>
                </div>
                {ready && (
                  <a
                    href={`/api/oauth/${p.key}/start`}
                    className="inline-flex h-9 items-center rounded-md border border-border px-3 text-[13px] font-medium hover:bg-muted"
                  >
                    {connected.length > 0 ? "Tambah akun" : "Hubungkan"}
                  </a>
                )}
              </div>

              {loading && <Skeleton className="mt-4 h-10" />}
              {!loading && !ready && (
                <p className="mt-4 break-words rounded-md bg-muted px-3.5 py-2.5 text-sm">
                  Untuk menghubungkan, isi{" "}
                  <code className="font-mono text-[13px]">{p.env[0]}</code> dan{" "}
                  <code className="font-mono text-[13px]">{p.env[1]}</code> di file .env, lalu mulai
                  ulang zlftr.
                </p>
              )}

              {connected.length > 0 && (
                <ul className="mt-4 divide-y divide-border border-t border-border">
                  {connected.map((acc) => (
                    <li
                      key={acc.id}
                      className="flex flex-wrap items-center justify-between gap-3 py-3 last:pb-0"
                    >
                      <div className="min-w-0 text-sm">
                        <p className="truncate font-medium">{acc.display_name}</p>
                        <p
                          className={cn(
                            "text-[13px]",
                            acc.status === "active" ? "text-muted-foreground" : "text-nolift"
                          )}
                        >
                          {acc.status !== "active"
                            ? "Login sudah habis, hubungkan lagi"
                            : acc.token_expires_at
                              ? `Login berlaku sampai ${parseSQLiteDate(
                                  acc.token_expires_at
                                ).toLocaleDateString("id-ID", { dateStyle: "long" })}`
                              : "Aktif"}
                        </p>
                      </div>
                      <div className="flex gap-1">
                        {ready && (
                          <ActionButton
                            tone="ghost"
                            compact
                            disabled={busyId === acc.id}
                            onClick={() => handleRefreshToken(acc)}
                          >
                            Perpanjang login
                          </ActionButton>
                        )}
                        <ActionButton tone="ghost" compact onClick={() => setRemoving(acc)}>
                          Putuskan
                        </ActionButton>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </Panel>
          );
        })}
      </div>

      {removing && (
        <ConfirmDialog
          title={`Putuskan ${removing.display_name}?`}
          body="Jadwal, log, dan data performa akun ini ikut terhapus dari zlftr. Video yang sudah tayang tetap ada di platformnya."
          action="Putuskan akun"
          onClose={() => setRemoving(null)}
          onConfirm={async () => {
            await deleteAccount(removing.id);
            setNotice({ kind: "ok", text: `${removing.display_name} diputuskan.` });
            onRefresh();
          }}
        />
      )}
    </div>
  );
}
