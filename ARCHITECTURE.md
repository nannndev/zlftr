# zlftr (Zen Lifter) — System Architecture

> **zlftr** *(dibaca: "zil-ter")* adalah sistem automasi publikasi video pendek (*short-form*) self-hosted untuk **Instagram Reels**, **TikTok**, dan **YouTube Shorts**. Dirancang dengan filosofi **Zen Lifter**: upload sekali, sistem yang mengangkat beban transcoding, staging, penjadwalan, retry, hingga bersih-bersih storage secara otomatis.

## 1. Prinsip Desain & Tech Stack

Sistem ini dioptimalkan agar berjalan stabil di **1 VPS murah (1–2 vCPU, 1–2 GB RAM)** dengan biaya operasional mendekati nol dan kompleksitas deployment seminimal mungkin.

| Komponen | Pilihan Teknologi | Alasan Arsitektural | 
| ----- | ----- | ----- | 
| **Backend & Worker** | Go (`net/http` / `chi`) | Single binary, konsumsi RAM rendah (\~30–60 MB), goroutine stabil untuk polling asinkron, dan tersedia SDK resmi Google untuk YouTube Data API v3. | 
| **Frontend Dashboard** | React / Vue + Tailwind (Monochrome) | Di-build menjadi aset statis (`web/dist/`) lalu di-embed ke binary Go via `//go:embed`, tanpa butuh runtime Node.js di server produksi. | 
| **Database & Queue** | SQLite 3 (WAL Mode) | Nol dependensi eksternal (tanpa PostgreSQL/Redis). Satu file `.db` menampung akun, token terenkripsi, jadwal, dan tabel job queue yang persisten. | 
| **Staging Storage** | Cloudflare R2 (S3-Compatible) | Opsional. Semua platform sekarang menerima file langsung dari server, jadi R2 tidak dibutuhkan untuk menerbitkan. | 
| **Media Pre-processor** | FFmpeg + FFprobe (CLI via `os/exec`) | Validasi aspek rasio 9:16, durasi, serta normalisasi codec ke H.264 + AAC agar tidak ditolak API platform. | 
| **Live Progress** | Server-Sent Events (SSE) | Lebih ringan dari WebSocket untuk mendorong status transcoding dan publikasi real-time ke dashboard. | 

## 2. Diagram Arsitektur Sistem

```
flowchart TB
    UI["Web Dashboard (React/Vue via embed.FS)"] -->|"REST API + SSE"| API["Go HTTP Server (zlftr)"]
    API --> DB[("SQLite WAL (Data & Job Queue)")]
    API -->|"Simpan Video Mentah"| TMP["Local Temp Disk (/tmp/zlftr)"]

    subgraph Workers["Background Workers (Goroutines)"]
        TW["Transcode Worker (Semaphore = 1)"]
        SW["Staging & Cleanup Worker"]
        PW["Publish Worker (Fan-out)"]
        TR["OAuth Token Refresher (Cron)"]
    end

    DB <--> TW
    TMP --> TW
    TW -->|"FFmpeg (9:16, H.264/AAC)"| TMP
    TMP --> SW
    SW -->|"Upload & Auto-Delete"| R2["Cloudflare R2 (Public Staging URL)"]

    DB <--> PW
    PW -->|"2-Step Container + Polling"| IG["Instagram Graph API"]
    PW -->|"FILE_UPLOAD + Polling"| TT["TikTok Content Posting API"]
    PW -->|"Resumable Stream Upload"| YT["YouTube Data API v3"]

    TMP -.->|"Kirim file"| IG
    TMP -.->|"Kirim file"| TT
    TMP -.->|"Kirim file"| YT

    DB <--> TR
    TR -->|"Refresh Token Sebelum Expired"| IG
    TR -->|"Refresh Token Sebelum Expired"| TT
    TR -->|"Refresh Token Sebelum Expired"| YT

```

## 3. Struktur Monorepo

Satu repositori menampung kode backend Go, frontend SPA, migrasi SQLite, serta konfigurasi build dan deployment.

```
zlftr/
├── cmd/
│   └── zlftr/
│       └── main.go                 # Entry point, CLI flags, graceful shutdown
├── internal/
│   ├── api/
│   │   ├── router.go               # Routing REST API, SSE, & static embed handler
│   │   ├── handler_media.go        # Upload video & validasi awal
│   │   ├── handler_posts.go        # Buat jadwal, list post, retry job
│   │   ├── handler_accounts.go     # OAuth flow & status koneksi akun
│   │   └── sse.go                  # Event broker untuk progress real-time
│   ├── config/
│   │   └── config.go               # Loader variabel environment & default
│   ├── crypto/
│   │   └── cipher.go               # Enkripsi AES-256-GCM untuk OAuth token
│   ├── db/
│   │   ├── sqlite.go               # Koneksi SQLite WAL + busy_timeout
│   │   └── migrations/
│   │       └── 001_init.sql        # Skema tabel awal
│   ├── mcpserver/
│   │   └── server.go               # Tool MCP (stdio, `zlftr mcp`) di atas REST API
│   ├── media/
│   │   └── ffmpeg.go               # Wrapper ffprobe & ffmpeg (H.264/AAC 9:16)
│   ├── storage/
│   │   └── r2.go                   # Client S3-compatible untuk Cloudflare R2
│   ├── platform/
│   │   ├── provider.go             # Interface PublishProvider & TokenRefresher
│   │   ├── instagram/              # Instagram Graph API (Container + Polling)
│   │   ├── tiktok/                 # TikTok Content Posting API (Pull URL)
│   │   └── youtube/                # YouTube Data API v3 (Resumable Upload)
│   └── worker/
│       ├── scheduler.go            # Polling SQLite queue + exponential backoff
│       ├── transcoder.go           # Queue transcoding (max 1 concurrent)
│       ├── publisher.go            # Eksekusi fan-out ke tiap platform
│       ├── refresher.go            # Cron auto-refresh token OAuth
│       └── cleaner.go              # Hapus file lokal & object R2 pasca tayang
├── web/
│   ├── src/                        # UI Dashboard (Upload, Preview 9:16, Kalender)
│   ├── dist/                       # Output build statis (di-embed ke Go)
│   ├── embed.go                    # //go:embed all:dist
│   └── package.json
├── deploy/
│   ├── Dockerfile                  # Multi-stage: Node build -> Go build -> Alpine + FFmpeg
│   └── docker-compose.yml
├── Makefile                        # make dev, make build, make docker
├── .env.example
├── go.mod
├── ARCHITECTURE.md
└── README.md

```

## 4. Skema Database SQLite (WAL Mode)

Saat inisialisasi koneksi SQLite, aktifkan pragma berikut untuk mencegah `SQLITE_BUSY` sekaligus menjaga performa baca-tulis konkuren:

```
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
PRAGMA busy_timeout = 5000;
PRAGMA foreign_keys = ON;

```

### DDL Tabel Utama (`001_init.sql`)

```
CREATE TABLE accounts (
    id                      TEXT PRIMARY KEY,
    platform                TEXT NOT NULL CHECK (platform IN ('instagram', 'tiktok', 'youtube')),
    external_account_id     TEXT NOT NULL,
    display_name            TEXT NOT NULL,
    access_token_enc        BLOB NOT NULL,
    refresh_token_enc       BLOB,
    token_expires_at        DATETIME,
    scopes                  TEXT,
    status                  TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'revoked')),
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(platform, external_account_id)
);

CREATE TABLE media_assets (
    id                      TEXT PRIMARY KEY,
    original_filename       TEXT NOT NULL,
    local_raw_path          TEXT,
    local_ready_path        TEXT,
    r2_object_key           TEXT,
    r2_public_url           TEXT,
    file_size_bytes         INTEGER,
    duration_sec            REAL,
    width                   INTEGER,
    height                  INTEGER,
    status                  TEXT NOT NULL DEFAULT 'uploaded'
                            CHECK (status IN ('uploaded', 'transcoding', 'staging', 'ready', 'failed', 'cleaned')),
    error_message           TEXT,
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    cleaned_at              DATETIME
);

CREATE TABLE posts (
    id                      TEXT PRIMARY KEY,
    media_asset_id          TEXT NOT NULL REFERENCES media_assets(id) ON DELETE RESTRICT,
    title                   TEXT NOT NULL,
    caption                 TEXT NOT NULL DEFAULT '',
    hashtags                TEXT NOT NULL DEFAULT '',
    scheduled_at            DATETIME NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'scheduled'
                            CHECK (status IN ('draft', 'scheduled', 'processing', 'partial', 'published', 'failed')),
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE publish_jobs (
    id                      TEXT PRIMARY KEY,
    post_id                 TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    account_id              TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    platform                TEXT NOT NULL CHECK (platform IN ('instagram', 'tiktok', 'youtube')),
    platform_options_json   TEXT NOT NULL DEFAULT '{}',
    status                  TEXT NOT NULL DEFAULT 'pending'
                            CHECK (status IN ('pending', 'processing', 'polling', 'published', 'failed')),
    attempt_count           INTEGER NOT NULL DEFAULT 0,
    max_attempts            INTEGER NOT NULL DEFAULT 4,
    next_run_at             DATETIME NOT NULL,
    locked_at               DATETIME,
    platform_container_id   TEXT,
    platform_post_id        TEXT,
    platform_permalink      TEXT,
    last_error              TEXT,
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(post_id, account_id)
);

CREATE TABLE job_logs (
    id                      INTEGER PRIMARY KEY AUTOINCREMENT,
    publish_job_id          TEXT NOT NULL REFERENCES publish_jobs(id) ON DELETE CASCADE,
    level                   TEXT NOT NULL CHECK (level IN ('info', 'warn', 'error')),
    message                 TEXT NOT NULL,
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_publish_jobs_queue ON publish_jobs(status, next_run_at);
CREATE INDEX idx_accounts_expiry ON accounts(status, token_expires_at);

```

## 5. Alur Pipeline & State Machine Publikasi

```
flowchart LR
    A["1. Upload Video (UI)"] --> B["2. FFprobe Cek Spec"]
    B -->|"Sudah 9:16 H.264/AAC"| D["4. Upload ke Cloudflare R2"]
    B -->|"Perlu Normalisasi"| C["3. FFmpeg Re-encode (Max 1 Job)"]
    C --> D
    D --> E["5. Fan-out Publish Jobs (SQLite)"]
    E --> F1["Instagram: Create Container -> Poll -> Publish"]
    E --> F2["TikTok: FILE_UPLOAD -> Poll Status"]
    E --> F3["YouTube: Resumable Stream Upload"]
    F1 --> G{"Semua Job Selesai?"}
    F2 --> G
    F3 --> G
    G -->|"Ya"| H["6. Auto-Delete Local Temp & R2 Object"]
    G -->|"Ada Gagal"| I["Retry Backoff / Manual Retry"]

```

### Detail Adaptor per Platform

| Platform | Mekanisme Upload | Penanganan Khusus & Guardrail | 
| ----- | ----- | ----- | 
| **Instagram Reels** | `POST /{ig-user-id}/media` (`media_type=REELS`, `upload_type=resumable`) → `POST` file ke `uri` di `rupload.facebook.com` → polling `GET /{creation_id}?fields=status_code` → `POST /{ig-user-id}/media_publish` | Wajib akun Professional (Business/Creator). Simpan `creation_id` ke `platform_container_id` agar retry tidak membuat container ganda. | 
| **TikTok** | `POST /v2/post/publish/video/init/` dengan `source_info.source = "FILE_UPLOAD"`, `PUT` file per potongan → polling `/v2/post/publish/status/fetch/` | Sebelum aplikasi lolos audit TikTok, default privacy diatur ke `SELF_ONLY` via `platform_options_json` agar upload tidak ditolak API. | 
| **YouTube Shorts** | Resumable upload langsung dari `local_ready_path` menggunakan Google Go SDK (`youtube/v3`) | Pastikan OAuth Consent Screen sudah berstatus **Production** (bukan Testing) agar refresh token tidak mati setiap 7 hari. Pantau estimasi kuota (default 10.000 unit/hari). | 

### Strategi Auto-Cleanup Storage

1. **Hapus proaktif oleh `cleaner.go`**: Begitu seluruh `publish_jobs` yang merujuk pada `media_asset_id` mencapai status `published` (atau sudah `failed` lebih dari 7 hari, supaya job gagal masih bisa dicoba lagi), worker menghapus file di `/tmp/zlftr` dan memanggil `DeleteObject` ke Cloudflare R2, lalu menandai `media_assets.status = 'cleaned'`.

2. **Jaring pengaman (Safety Net)**: Pasang **Cloudflare R2 Object Lifecycle Rule** dengan aturan *expire object after 30 days* pada prefix `staging/` (harus lebih lama dari jadwal terjauh dan dari masa simpan 7 hari di atas) agar tidak ada file yatim (*orphan*) apabila server sempat mati mendadak.

## 6. Kontrak REST API & Event Stream

| Method | Endpoint | Fungsi | 
| ----- | ----- | ----- | 
| `POST` | `/api/media/upload` | Menerima file video multipart, menyimpan ke temp lokal, dan memicu antrean validasi/transcoding. | 
| `GET` | `/api/media/:id` | Mengambil metadata video (resolusi, durasi, status transcoding/staging). | 
| `POST` | `/api/posts` | Membuat jadwal publikasi baru sekaligus men-generate baris `publish_jobs` untuk akun tujuan. | 
| `GET` | `/api/posts` | Daftar post beserta status per platform (untuk tampilan antrean & kalender). | 
| `POST` | `/api/jobs/:id/retry` | Mengulang job yang gagal secara manual tanpa mengulang platform yang sudah sukses. | 
| `GET` | `/api/events` | Stream SSE untuk update progress transcoding, polling IG/TikTok, dan status publish secara real-time. | 
| `GET` | `/api/accounts` | Menampilkan daftar akun IG, TikTok, dan YouTube yang terhubung beserta masa aktif token. | 
| `GET` | `/api/accounts/:id/channel` | Angka akun dan video terbaru langsung dari platform (YouTube dan TikTok). |
| `GET` | `/api/oauth/:platform/start` | Memulai alur OAuth 2.0 (menghasilkan state CSRF + redirect URL). | 
| `GET` | `/api/oauth/:platform/callback` | Menukar authorization code menjadi token, mengenkripsi dengan AES-256-GCM, lalu menyimpan ke SQLite. | 

## 7. Keamanan, Concurrency & Stabilitas VPS 1–2 GB RAM

* **Enkripsi Token At-Rest**: `access_token` dan `refresh_token` tidak pernah disimpan plaintext di SQLite. Semua token dienkripsi dengan **AES-256-GCM** menggunakan 32-byte `ZLFTR_MASTER_KEY` dari environment variable.

* **Login & Token API** (`internal/api/auth.go`): Semua endpoint `/api` butuh cookie sesi (dari `POST /api/login`) atau `Authorization: Bearer <ZLFTR_API_TOKEN>`, kecuali `/api/session`, `/api/login`, `/api/logout`, dan callback OAuth yang dijaga `state` sekali pakai. Sesi berupa HMAC tanpa tabel. Kalau password dan token kosong, hanya permintaan dari `localhost` yang dilayani. Permintaan tulis dari situs lain ditolak oleh `http.CrossOriginProtection`.

* **Proteksi Resource FFmpeg**: Worker transcoding dibatasi dengan buffered channel semaphore kapasitas `1` (`sem := make(chan struct{}, 1)`) serta flag `-threads 1 -preset veryfast` agar CPU dan RAM VPS tidak melonjak saat re-encode video beresolusi tinggi.

* **SQLite Write Safety**: Gunakan `SetMaxOpenConns(1)` pada koneksi writer SQLite (atau pisahkan pool read-only dan single-writer) supaya tidak ada konflik lock antar goroutine.

* **Idempotency & Crash Recovery**: Saat `zlftr` restart, query recovery otomatis mereset job yang statusnya `processing` namun `locked_at` sudah lebih tua dari 15 menit kembali ke `pending` (atau `polling` jika `platform_container_id` sudah terisi) agar video tidak pernah tayang ganda.

* **OAuth Auto-Refresher**: Goroutine berjalan tiap menit dan memperbarui token yang hampir habis (Instagram 24 jam sebelumnya, YouTube dan TikTok 20 menit sebelumnya). Gangguan jaringan tidak mengubah status akun.

## 8. Konfigurasi Environment (`.env.example`)

| Variabel | Deskripsi | 
| ----- | ----- | 
| `ZLFTR_PORT` | Port HTTP server internal (default `8080`). | 
| `ZLFTR_BASE_URL` | Public HTTPS URL (misal `https://zlftr.domainlu.com`) untuk OAuth callback. | 
| `ZLFTR_DB_PATH` | Lokasi file SQLite (misal `./data/zlftr.db`). | 
| `ZLFTR_TMP_DIR` | Direktori sementara upload & output FFmpeg (misal `/tmp/zlftr`). | 
| `ZLFTR_MASTER_KEY` | Kunci 32-byte base64 untuk enkripsi AES-256-GCM token OAuth. | 
| `ZLFTR_PASSWORD` | Password dashboard, minimal 10 karakter. Kosong berarti hanya bisa dibuka dari `localhost`. |
| `ZLFTR_API_TOKEN` | Token Bearer untuk MCP dan skrip, minimal 32 karakter. |
| `R2_ACCOUNT_ID` | Cloudflare Account ID. | 
| `R2_ACCESS_KEY_ID` | Access Key R2. | 
| `R2_SECRET_ACCESS_KEY` | Secret Key R2. | 
| `R2_BUCKET_NAME` | Nama bucket staging R2. | 
| `R2_PUBLIC_BASE_URL` | Domain publik R2 (`https://pub-xxx.r2.dev` atau custom domain). | 
| `META_APP_ID` / `META_APP_SECRET` | Kredensial Meta App untuk Instagram Graph API. | 
| `TIKTOK_CLIENT_KEY` / `TIKTOK_CLIENT_SECRET` | Kredensial TikTok Developer App. | 
| `YOUTUBE_CLIENT_ID` / `YOUTUBE_CLIENT_SECRET` | Kredensial Google Cloud OAuth untuk YouTube Data API v3. | 

## 9. Roadmap Implementasi Bertahap

1. **Phase 1 — Fondasi Core**: Setup monorepo Go + Vite/React, migrasi SQLite WAL, enkripsi token, wrapper FFmpeg/FFprobe, dan upload/delete Cloudflare R2.

2. **Phase 2 — Pipeline Publish Pertama**: Implementasi OAuth + adaptor **YouTube** dan **Instagram Reels** (karena keduanya langsung bisa publish ke publik tanpa audit panjang), lengkap dengan polling container dan auto-cleanup.

3. **Phase 3 — TikTok & Dashboard UI**: Tambah adaptor **TikTok** (mode `SELF_ONLY` sampai audit lolos), UI preview video 9:16, antrean live via SSE, dan kalender jadwal bertema monokrom metalik (gelap dan terang).

4. **Phase 4 — Hardening & Packaging**: Notifikasi gagal/sukses (Telegram/Webhook), Dockerfile multi-stage + Caddy reverse proxy HTTPS, serta GitHub Actions release build.