# zlftr (Zen Lifter)

> **zlftr** *(dibaca: "zil-ter")* — self-hosted short-form video publisher untuk **Instagram Reels**, **TikTok**, dan **YouTube Shorts**. Upload sekali, biarkan daemon Go + FFmpeg + Cloudflare R2 yang menangani transcoding, staging, penjadwalan, retry, sampai bersih-bersih storage.

## Stack Utama
- **Backend**: Go (`chi`), SQLite 3 (WAL mode), FFmpeg CLI, Cloudflare R2 (S3-compatible)
- **Frontend**: React + TypeScript + Vite + Tailwind CSS + **shadcn/ui** (tema Monochrome GitHub Dark), di-embed ke binary Go lewat `//go:embed`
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

## Push ke GitHub
```bash
git init
git add .
git commit -m "chore: initial zlftr monorepo scaffold"
gh repo create zlftr --private --source=. --remote=origin --push
```

Lihat detail lengkap arsitektur, skema SQLite, dan alur API platform di [ARCHITECTURE.md](./ARCHITECTURE.md).
# zlftr
