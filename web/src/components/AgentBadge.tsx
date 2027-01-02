import { Bot } from "lucide-react";
import { AgentActivity } from "@/lib/api";

const ACTION: Record<string, string> = {
  upload_video: "mengunggah video",
  retranscode_video: "memproses ulang video",
  delete_video: "menghapus video",
  create_post: "membuat post",
  update_post: "mengubah post",
  publish_post_now: "menerbitkan post",
  delete_post: "menghapus post",
  retry_job: "mencoba lagi post yang gagal",
  connect_account: "menyiapkan login akun",
  refresh_account: "memperpanjang login akun",
  disconnect_account: "memutuskan akun",
  sync_analytics: "memperbarui angka performa",
};

/** Tanda bahwa agent MCP sedang memakai zlftr, supaya pengguna tidak mengubah hal yang sama. */
export function AgentBadge({ agents }: { agents: AgentActivity[] }) {
  return (
    <div
      role="status"
      className="pointer-events-none fixed bottom-20 right-4 z-10 max-w-[calc(100vw-2rem)] md:bottom-6 md:right-6"
    >
      {agents.length > 0 && (
        <div className="enter space-y-2 rounded-lg border border-border bg-card px-4 py-3 shadow-lg">
          {agents.map((a, i) => (
            <div key={i} className="flex items-center gap-3">
              <Bot aria-hidden className={a.busy ? "h-5 w-5 shrink-0 motion-safe:animate-pulse" : "h-5 w-5 shrink-0"} />
              <div className="min-w-0">
                <p className="truncate text-sm font-medium">{a.name} sedang memakai zlftr</p>
                <p className="text-[13px] text-muted-foreground">
                  {a.busy ? "Sedang" : "Terakhir"} {ACTION[a.tool] ?? "membaca data"}
                </p>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
