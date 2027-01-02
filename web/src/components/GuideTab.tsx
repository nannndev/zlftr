import { Check, ChevronDown } from "lucide-react";
import { ActionButton, PageHeader, Panel } from "@/components/ui/primitives";
import { Lamp } from "@/components/Lights";
import { Account, HealthInfo, Post } from "@/lib/api";
import { cn } from "@/lib/utils";

interface GuideTabProps {
  health: HealthInfo | null;
  accounts: Account[];
  posts: Post[];
  onTour: () => void;
  onGoAccounts: () => void;
  onCompose: () => void;
}

const code = "break-all rounded bg-muted px-1.5 py-0.5 font-mono text-[13px] text-foreground";

const CHAPTERS: { title: string; body: React.ReactNode }[] = [
  {
    title: "Menghubungkan akun",
    body: (
      <>
        <p>
          Tiap platform butuh kredensial aplikasi dari halaman developernya. Isi di file{" "}
          <code className={code}>.env</code>, mulai ulang zlftr, lalu klik Hubungkan di halaman Akun.
        </p>
        <p>
          Daftarkan alamat ini sebagai redirect URI di aplikasi Anda, dengan{" "}
          <code className={code}>youtube</code> diganti <code className={code}>instagram</code> atau{" "}
          <code className={code}>tiktok</code> sesuai platformnya:
        </p>
        <p>
          <code className={code}>{"{ZLFTR_BASE_URL}"}/api/oauth/youtube/callback</code>
        </p>
        <p>
          YouTube paling mudah untuk memulai. Di TikTok, pilih platform Desktop kalau zlftr dibuka
          lewat localhost, atau Web kalau memakai HTTPS. Instagram butuh
          akun Business atau Creator yang terhubung ke Halaman Facebook.
        </p>
      </>
    ),
  },
  {
    title: "Memakai banyak akun",
    body: (
      <>
        <p>
          Klik Tambah akun untuk setiap channel YouTube atau akun TikTok. Satu login Facebook
          menghubungkan semua akun Instagram yang Anda izinkan.
        </p>
        <p>
          TikTok memakai akun yang sedang login di browser, jadi ganti akun di tiktok.com dulu. Channel
          YouTube baru harus dibuat di YouTube, tidak bisa dari zlftr.
        </p>
      </>
    ),
  },
  {
    title: "Membuat dan menjadwalkan post",
    body: (
      <>
        <p>
          Pilih video, isi judul, centang akun, lalu tentukan waktunya. Anda tidak perlu menunggu video
          selesai diproses. Post akan dikirim begitu videonya siap dan jadwalnya tiba.
        </p>
        <p>
          Judul, caption, dan hashtag sama untuk semua akun dalam satu post. Kalau ingin berbeda, buat
          post terpisah.
        </p>
      </>
    ),
  },
  {
    title: "Membaca lampu status",
    body: (
      <ul className="space-y-3">
        {(
          [
            ["pending", "Kosong: menunggu jadwal."],
            ["processing", "Redup: sedang dikirim atau diproses platform."],
            ["published", "Putih: sudah tayang."],
            ["failed", "Merah: gagal. Buka post untuk melihat sebabnya."],
          ] as const
        ).map(([status, text]) => (
          <li key={text} className="flex items-center gap-3">
            <Lamp status={status} className="h-6 w-6" />
            {text}
          </li>
        ))}
      </ul>
    ),
  },
  {
    title: "Kalau video gagal tayang",
    body: (
      <>
        <p>
          zlftr mencoba sampai 4 kali dengan jeda yang makin panjang. Setelah itu lampunya merah dan
          sebabnya tertulis di Antrean.
        </p>
        <p>
          File video yang gagal disimpan 7 hari. Perbaiki penyebabnya, lalu klik Coba lagi pada akun
          yang gagal. Setelah 7 hari file dihapus dan videonya harus diunggah ulang.
        </p>
        <p>
          Kalau semua akun berhasil tayang, file langsung dihapus dari server.
        </p>
      </>
    ),
  },
  {
    title: "Membuka zlftr dari perangkat lain",
    body: (
      <>
        <p>
          Tanpa password, zlftr hanya bisa dibuka dari komputer tempat servernya berjalan. Isi{" "}
          <code className={code}>ZLFTR_PASSWORD</code> di file .env, minimal 10 karakter, lalu mulai
          ulang zlftr.
        </p>
        <p>
          Pakai alamat HTTPS kalau zlftr ditaruh di internet. Mengganti password mengeluarkan semua
          perangkat yang sedang masuk.
        </p>
      </>
    ),
  },
  {
    title: "Memakai zlftr dari AI agent",
    body: (
      <>
        <p>Agent seperti Claude Code bisa mengunggah, menjadwalkan, dan memantau post lewat MCP:</p>
        <p>
          <code className={code}>
            claude mcp add zlftr -e ZLFTR_BASE_URL={window.location.origin} -e
            ZLFTR_API_TOKEN=token-anda -- /path/ke/zlftr mcp
          </code>
        </p>
        <p>
          Isi token yang sama di <code className={code}>ZLFTR_API_TOKEN</code> pada .env server. Kalau
          server belum memakai password maupun token, bagian token boleh dihapus.
        </p>
      </>
    ),
  },
];

export function GuideTab({
  health,
  accounts,
  posts,
  onTour,
  onGoAccounts,
  onCompose,
}: GuideTabProps) {
  const steps = [
    {
      done: !!health?.master_key_set,
      title: "Pasang kunci enkripsi",
      hint: "Isi ZLFTR_MASTER_KEY di .env sebelum menghubungkan akun.",
    },
    {
      done: Object.values(health?.providers ?? {}).some(Boolean),
      title: "Isi kredensial satu platform",
      hint: "Mulai dari YouTube, yang paling mudah.",
    },
    {
      done: accounts.some((a) => a.status === "active"),
      title: "Hubungkan akun pertama",
      hint: "Login lewat halaman Akun.",
      action: { label: "Buka Akun", run: onGoAccounts },
    },
    {
      done: posts.length > 0,
      title: "Buat post pertama",
      hint: "Pilih visibilitas Pribadi kalau hanya ingin mencoba.",
      action: { label: "Buat post", run: onCompose },
    },
  ];

  return (
    <div className="max-w-3xl">
      <PageHeader title="Panduan">
        <ActionButton tone="outline" compact onClick={onTour}>
          Mulai tur
        </ActionButton>
      </PageHeader>

      <h2 className="mb-3 text-base">Persiapan</h2>
      <Panel className="mb-9">
        <ol className="divide-y divide-border">
          {steps.map((s, i) => (
            <li key={s.title} className="flex items-center gap-4 px-4 py-3.5">
              <span
                className={cn(
                  "score flex h-8 w-8 shrink-0 items-center justify-center rounded-full border-2 text-base",
                  s.done
                    ? "border-foreground bg-foreground text-background"
                    : "border-muted-foreground/50 text-muted-foreground"
                )}
              >
                {s.done ? <Check aria-hidden className="h-4 w-4" strokeWidth={3} /> : i + 1}
              </span>
              <div className="min-w-0 flex-1 text-sm">
                <p className="font-medium">
                  {s.title}
                  {s.done && <span className="sr-only"> (selesai)</span>}
                </p>
                {!s.done && <p className="text-[13px] text-muted-foreground">{s.hint}</p>}
              </div>
              {!s.done && s.action && (
                <ActionButton tone="outline" compact onClick={s.action.run}>
                  {s.action.label}
                </ActionButton>
              )}
            </li>
          ))}
        </ol>
      </Panel>

      <h2 className="mb-3 text-base">Buku panduan</h2>
      <Panel className="divide-y divide-border overflow-hidden">
        {CHAPTERS.map((c) => (
          <details key={c.title} className="group">
            <summary className="flex cursor-pointer list-none items-center justify-between gap-4 px-4 py-4 font-medium -outline-offset-2 hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
              {c.title}
              <ChevronDown
                aria-hidden
                className="h-4 w-4 shrink-0 text-muted-foreground transition-transform duration-300 group-open:rotate-180"
              />
            </summary>
            <div className="max-w-prose space-y-3 px-4 pb-5 text-[15px] leading-relaxed text-muted-foreground">
              {c.body}
            </div>
          </details>
        ))}
      </Panel>
    </div>
  );
}
