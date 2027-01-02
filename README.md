# zlftr (Zen Lifter)

> **zlftr** *(dibaca: "zil-ter")* — self-hosted short-form video publisher untuk **Instagram Reels**, **TikTok**, dan **YouTube Shorts**. Upload sekali, biarkan daemon Go + FFmpeg + Cloudflare R2 yang menangani transcoding, staging, penjadwalan, retry, sampai bersih-bersih storage.

## Stack Utama
- **Backend**: Go (`chi`), SQLite 3 (WAL mode), FFmpeg CLI, Cloudflare R2 (S3-compatible)
- **Frontend**: React + TypeScript + Vite + Tailwind CSS + **shadcn/ui** (tema monokrom metalik, gelap dan terang), di-embed ke binary Go lewat `//go:embed`
- **Deployment**: 1 binary executable atau 1 container Docker ringan untuk VPS 1–2 GB RAM

## Quick Start (Lokal)

1. Salin konfigurasi environment:
```bash
cp .env.example .env
# Generate master key 32-byte base64 untuk enkripsi token OAuth:
openssl rand -base64 32
```

2. Install dependensi frontend & jalankan development server:
```bash
make web-install
make dev
```
- Frontend dev server: `http://localhost:5173` (proxy otomatis `/api` ke `:8080`)
- Backend Go API: `http://localhost:8080`

3. Menambah komponen **shadcn/ui** baru kapan saja:
```bash
cd web && npx shadcn@latest add dialog calendar dropdown-menu
```

4. Build single binary produksi (UI ter-embed otomatis):
```bash
make build
./bin/zlftr
```

## MCP untuk AI Agent

`zlftr mcp` membuka semua fungsi zlftr (akun, unggah video, jadwal, retry, log, analytics) sebagai 19 tool MCP lewat stdio. Daemon zlftr harus sudah berjalan; tool memanggil REST API di `ZLFTR_BASE_URL`.

Claude Code:
```bash
claude mcp add zlftr -e ZLFTR_BASE_URL=http://localhost:8080 -e ZLFTR_API_TOKEN=token-anda -- /path/ke/bin/zlftr mcp
```

Client lain (Claude Desktop, Cursor, dan sejenisnya):
```json
{
  "mcpServers": {
    "zlftr": {
      "command": "/path/ke/bin/zlftr",
      "args": ["mcp"],
      "env": { "ZLFTR_BASE_URL": "http://localhost:8080", "ZLFTR_API_TOKEN": "token-anda" }
    }
  }
}
```

- `upload_video` membaca file dari komputer tempat `zlftr mcp` dijalankan, jadi daemon boleh berada di VPS.
- `create_post` wajib memilih `scheduled_at` (waktu yang akan datang, dengan offset zona waktu) atau `publish_now`.
- `ZLFTR_API_TOKEN` harus sama dengan yang di `.env` daemon. Skrip lain memakai header `Authorization: Bearer <token>`.

Daftar lengkap tool, parameter, contoh, dan arti status: [docs/mcp.md](./docs/mcp.md).

## Login dan Akses

- **Tanpa `ZLFTR_PASSWORD`**, zlftr hanya melayani komputer tempat ia berjalan (`localhost`). Perangkat lain, reverse proxy, dan container Docker ditolak.
- **Untuk VPS atau Docker**, isi `ZLFTR_PASSWORD` (minimal 10 karakter) dan `ZLFTR_API_TOKEN` (`openssl rand -hex 32`), set `ZLFTR_BASE_URL` ke alamat `https://`, lalu mulai ulang.
- Sesi berlaku 30 hari sejak kunjungan terakhir. Mengganti password mengeluarkan semua perangkat.

## Push ke GitHub
```bash
git init
git add .
git commit -m "chore: initial zlftr monorepo scaffold"
gh repo create zlftr --private --source=. --remote=origin --push
```

Lihat detail lengkap arsitektur, skema SQLite, dan alur API platform di [ARCHITECTURE.md](./ARCHITECTURE.md).
# zlftr
