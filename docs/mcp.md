# MCP zlftr

`zlftr mcp` membuka zlftr untuk AI agent lewat [Model Context Protocol](https://modelcontextprotocol.io) (stdio). Agent bisa mengunggah video, menjadwalkan post, memantau hasilnya, dan membaca performa. Ada 19 tool.

- [Memasang](#memasang)
- [Mencoba](#mencoba)
- [Alur kerja](#alur-kerja)
- [Kalau ada yang sedang memakai](#kalau-ada-yang-sedang-memakai)
- [Daftar tool](#daftar-tool)
- [Referensi](#referensi): [akun](#akun), [video](#video), [post](#post), [performa](#performa)
- [Opsi per platform](#opsi-per-platform)
- [Arti status](#arti-status)
- [Pesan error](#pesan-error)
- [Keamanan](#keamanan)

## Memasang

Server zlftr harus sudah berjalan, karena setiap tool memanggil REST API-nya.

**Claude Code**

```bash
claude mcp add zlftr -e ZLFTR_BASE_URL=http://localhost:8080 -- /path/ke/bin/zlftr mcp
```

**Claude Desktop, Cursor, dan client lain**

```json
{
  "mcpServers": {
    "zlftr": {
      "command": "/path/ke/bin/zlftr",
      "args": ["mcp"],
      "env": { "ZLFTR_BASE_URL": "http://localhost:8080" }
    }
  }
}
```

| Variabel | Kapan diisi |
| --- | --- |
| `ZLFTR_BASE_URL` | Alamat server zlftr. Bawaan: `http://localhost:8080`. |
| `ZLFTR_API_TOKEN` | Wajib kalau server memakai password atau token. Nilainya harus sama dengan di `.env` server, minimal 32 karakter. |

`zlftr mcp` boleh berjalan di laptop sementara servernya di VPS. File video dibaca dari komputer tempat `zlftr mcp` berjalan.

## Mencoba

Mulai dari perintah yang hanya membaca:

> Cek status zlftr dan tampilkan akun yang terhubung.

> Video mana yang performanya paling bagus dalam 30 hari terakhir?

Lalu kirim satu video dengan visibilitas pribadi:

> Unggah `/Users/saya/Videos/seduh.mp4`, lalu jadwalkan ke YouTube besok jam 7 malam WIB sebagai video pribadi. Judulnya "Seduh V60". Tunjukkan dulu rinciannya sebelum membuat post.

## Alur kerja

```
get_status → list_accounts → upload_video → create_post → list_posts
```

1. `upload_video` mengembalikan `id` video. Konversi ke 9:16 H.264 berjalan otomatis.
2. `create_post` boleh langsung dipanggil. Pengiriman menunggu sampai video berstatus `ready`.
3. Setiap akun tujuan punya satu **job**. Pantau lewat `list_posts` dengan `post_id`.
4. Kalau satu job gagal, baca `get_job_logs`, lalu `retry_job`. Akun lain tidak ikut dikirim ulang.

## Kalau ada yang sedang memakai

Selama agent bekerja, dashboard menampilkan namanya dan apa yang sedang dikerjakan di pojok kanan bawah. Tandanya hilang 2 menit setelah tool terakhir.

Agent lain melihat hal yang sama di `other_agents` pada hasil `get_status`, tanpa dirinya sendiri. Ini hanya tanda, bukan kunci: dua agent tetap bisa mengubah post yang sama, dan perubahan terakhir yang dipakai.

## Daftar tool

| Tool | Fungsi | Sifat |
| --- | --- | --- |
| [`get_status`](#get_status) | Kondisi server dan platform yang siap dipakai | Membaca |
| [`list_accounts`](#list_accounts) | Akun yang terhubung | Membaca |
| [`connect_account`](#connect_account) | Membuat link login untuk akun baru | Mengubah |
| [`refresh_account`](#refresh_account) | Memperpanjang login akun | Mengubah |
| [`disconnect_account`](#disconnect_account) | Memutuskan akun | **Menghapus** |
| [`upload_video`](#upload_video) | Mengunggah video dari komputer | Mengubah |
| [`list_videos`](#list_videos) | Daftar video | Membaca |
| [`get_video`](#get_video) | Rincian satu video | Membaca |
| [`retranscode_video`](#retranscode_video) | Memproses ulang video yang gagal | Mengubah |
| [`delete_video`](#delete_video) | Menghapus video | **Menghapus** |
| [`list_posts`](#list_posts) | Post beserta hasil di setiap akun | Membaca |
| [`create_post`](#create_post) | Menjadwalkan atau menerbitkan | **Menerbitkan** |
| [`update_post`](#update_post) | Mengubah teks atau jadwal | **Menerbitkan** |
| [`publish_post_now`](#publish_post_now) | Menerbitkan post sekarang | **Menerbitkan** |
| [`delete_post`](#delete_post) | Menghapus post | **Menghapus** |
| [`retry_job`](#retry_job) | Mencoba lagi satu job yang gagal | **Menerbitkan** |
| [`get_job_logs`](#get_job_logs) | Log satu job | Membaca |
| [`get_analytics`](#get_analytics) | Angka performa | Membaca |
| [`sync_analytics`](#sync_analytics) | Mengambil angka terbaru dari platform | Mengubah |

Sifat ini juga dikirim ke client sebagai anotasi MCP. Tool membaca memakai `readOnlyHint`, sedangkan yang menerbitkan dan menghapus memakai `destructiveHint`, jadi client bisa meminta persetujuan lebih dulu.

## Referensi

Tanda * berarti wajib. Parameter yang tidak dikenal ditolak.

### `get_status`

Waktu server, ketersediaan FFmpeg, platform yang kredensialnya sudah diisi, dan agent lain yang sedang memakai zlftr. Tanpa parameter.

```json
{
  "status": "ok",
  "service": "zlftr",
  "time": "2027-01-02T13:50:10Z",
  "ffmpeg_available": true,
  "master_key_set": true,
  "providers": { "instagram": true, "tiktok": true, "youtube": true },
  "r2_configured": false,
  "other_agents": [
    { "name": "Cursor", "tool": "create_post", "busy": false, "last_seen": "2027-01-02T13:49:52Z" }
  ]
}
```

`providers` hanya menandai kredensial sudah diisi, bukan akun sudah terhubung. `r2_configured: false` tidak menghalangi penerbitan.

## Akun

### `list_accounts`

Semua akun yang terhubung. Tanpa parameter. Pakai `id` sebagai `account_id` di `create_post`.

```json
{
  "accounts": [
    {
      "id": "a3",
      "platform": "youtube",
      "display_name": "Ruang Kopi",
      "external_account_id": "3",
      "status": "active",
      "scopes": "",
      "token_expires_at": "2027-01-11 10:54:28",
      "updated_at": "2027-01-02T10:54:28Z"
    }
  ]
}
```

`token_expires_at` yang sudah dekat itu wajar. zlftr memperpanjang login secara otomatis.

### `connect_account`

Membuat link login yang berlaku 10 menit. Link harus dibuka oleh pengguna di browser, karena agent tidak bisa login sendiri.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `platform` * | string | `instagram`, `tiktok`, atau `youtube` |

Hasil: `{ "url": "https://..." }`

### `refresh_account`

Memperpanjang login satu akun sekarang juga.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID akun |

Hasil: `id`, `status`, dan `token_expires_at` yang baru. Kalau gagal, hubungkan ulang akunnya lewat `connect_account`.

### `disconnect_account`

Memutuskan akun. Job, log, dan angka performa akun itu **ikut terhapus**. Video yang sudah tayang tetap ada di platform.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID akun |

## Video

### `upload_video`

Mengunggah satu file dan langsung memulai konversi.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `path` * | string | Path absolut. Format `.mp4`, `.mov`, `.m4v`, `.webm`, atau `.mkv`. |

```json
{
  "id": "654f2cb5-9c03-4824-a262-4ddc8c2d1a2a",
  "original_filename": "v.mp4",
  "file_size_bytes": 904128,
  "status": "uploaded"
}
```

Batas ukuran bawaan 512 MB.

### `list_videos`

Video di pustaka, yang terbaru lebih dulu.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `status` | string | Lihat [status video](#arti-status) |
| `query` | string | Teks di nama file |

Hasil: `{ "media": [...] }`. Isinya sama seperti `get_video`, ditambah `post_count` dan `published_count`.

### `get_video`

Status konversi, ukuran, durasi, dan error satu video.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID video |

```json
{
  "id": "654f2cb5-9c03-4824-a262-4ddc8c2d1a2a",
  "original_filename": "v.mp4",
  "status": "ready",
  "width": 1080,
  "height": 1920,
  "duration_sec": 12,
  "file_size_bytes": 904128,
  "error_message": "",
  "r2_public_url": "",
  "created_at": "2027-01-02T13:50:40Z",
  "cleaned_at": ""
}
```

### `retranscode_video`

Mengulang konversi. Hanya untuk video berstatus `failed` atau `uploaded`.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID video |

### `delete_video`

Menghapus video dan filenya secara permanen. Yang sudah tayang tetap ada di platform.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID video |
| `force` | boolean | `true` ikut menghapus **semua post** yang memakai video ini. Tanpa ini, video yang masih dipakai ditolak. |

## Post

### `list_posts`

100 post terbaru beserta job di setiap akun.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `post_id` | string | Hanya post ini |
| `status` | string | Lihat [status post](#arti-status) |

```json
{
  "posts": [
    {
      "id": "1ec49a58-0475-4402-9404-d216254b8e32",
      "title": "Seduh V60",
      "caption": "Resep 1:15",
      "hashtags": "#kopi #v60",
      "status": "scheduled",
      "scheduled_at": "2027-02-01T12:00:00Z",
      "created_at": "2027-01-02T13:50:41Z",
      "media": { "id": "654f2cb5-...", "status": "ready", "duration_sec": 12 },
      "jobs": [
        {
          "id": "88a5917d-b735-4c0f-bfd2-f9a9a292ae2b",
          "account_id": "a3",
          "account_name": "Ruang Kopi",
          "platform": "youtube",
          "status": "pending",
          "attempt_count": 0,
          "max_attempts": 4,
          "next_run_at": "2027-02-01T12:00:00Z",
          "platform_options_json": "{\"privacy_status\":\"private\"}"
        }
      ]
    }
  ]
}
```

Job yang sudah tayang punya `platform_permalink`. Job yang bermasalah punya `last_error`.

### `create_post`

Menjadwalkan atau menerbitkan satu video ke satu akun atau lebih. **Yang sudah tayang tidak bisa ditarik lewat zlftr.**

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `video_id` * | string | Dari `upload_video` atau `list_videos` |
| `title` * | string | Judul di YouTube dan nama post di zlftr |
| `caption` | string | Teks post |
| `hashtags` | string | Dipisah spasi, misalnya `#kopi #v60` |
| `targets` * | array | Minimal satu. Berisi `account_id` * dan `options`, lihat [opsi per platform](#opsi-per-platform). |
| `scheduled_at` | string | Waktu yang akan datang, format RFC 3339 dengan zona waktu |
| `publish_now` | boolean | `true` untuk terbit begitu video siap |

Isi **salah satu** dari `scheduled_at` atau `publish_now`.

```json
{
  "video_id": "654f2cb5-9c03-4824-a262-4ddc8c2d1a2a",
  "title": "Seduh V60",
  "caption": "Resep 1:15",
  "hashtags": "#kopi #v60",
  "scheduled_at": "2027-02-01T19:00:00+07:00",
  "targets": [
    { "account_id": "a3", "options": { "privacy_status": "private" } }
  ]
}
```

Hasil:

```json
{
  "id": "1ec49a58-0475-4402-9404-d216254b8e32",
  "job_ids": ["88a5917d-b735-4c0f-bfd2-f9a9a292ae2b"],
  "scheduled_at": "2027-02-01 12:00:00",
  "status": "scheduled"
}
```

### `update_post`

Mengubah teks atau jadwal. Parameter yang tidak diisi tetap seperti semula. Akun yang sudah tayang memakai teks lama.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID post |
| `title`, `caption`, `hashtags` | string | Teks baru. `title` tidak boleh kosong. |
| `scheduled_at` | string | Waktu baru yang akan datang |

### `publish_post_now`

Menerbitkan **semua** job yang masih menunggu atau gagal di post ini, sekarang juga. Akun yang sudah tayang dilewati.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID post |
| `targets` | array | Akun tambahan, atau opsi baru untuk akun yang belum tayang |

Opsi di `targets` **mengganti seluruh** opsi lama akun itu. Kalau akun YouTube yang tadinya `private` disebut tanpa `options`, videonya tayang publik. Biarkan `targets` kosong kalau tidak ada yang diubah.

### `delete_post`

Menghapus post dan membatalkan job yang belum terkirim. Yang sudah tayang tetap ada di platform.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID post |

### `retry_job`

Mencoba lagi satu job yang gagal, atau yang sedang menunggu percobaan berikutnya setelah error. Job yang terjadwal dan yang sudah tayang ditolak.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID **job** dari `list_posts`, bukan ID post |

zlftr sudah mencoba sampai 4 kali dengan jeda yang makin panjang sebelum menandai job `failed`. Baca `get_job_logs` dulu supaya penyebabnya diperbaiki sebelum dicoba lagi.

### `get_job_logs`

100 baris log terakhir satu job, yang terbaru lebih dulu.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `id` * | string | ID job |

```json
{
  "logs": [
    { "id": 2, "level": "error", "message": "spam_risk_too_many_posts: batas unggah harian tercapai", "created_at": "2027-01-02T10:54:28Z" },
    { "id": 1, "level": "info", "message": "Memulai publikasi ke tiktok", "created_at": "2027-01-02T10:54:28Z" }
  ]
}
```

## Performa

### `get_analytics`

Total, rincian per platform dan per hari, serta video teratas. Hanya menghitung video yang **dikirim lewat zlftr**, bukan seluruh isi akun.

| Parameter | Tipe | Keterangan |
| --- | --- | --- |
| `platform` | string | `instagram`, `tiktok`, atau `youtube`. Kosongkan untuk semua. |
| `days` | integer | 1 sampai 365, bawaan 30 |

Hasil: `summary`, `by_platform`, `daily`, dan `top_videos`. `engagement_rate` dalam persen: (suka + komentar + dibagikan + disimpan) / tayangan.

### `sync_analytics`

Mengambil angka terbaru dari semua platform. Tanpa parameter. Jalankan sebelum `get_analytics` kalau butuh angka paling baru.

Hasil: `{ "synced": 4, "errors": 0 }`

## Opsi per platform

Diisi di `targets[].options`.

| Platform | Opsi | Nilai |
| --- | --- | --- |
| YouTube | `privacy_status` | `public` (bawaan), `unlisted`, atau `private` |
| YouTube | `category_id` | Nomor kategori, bawaan `22` |
| TikTok | `privacy_level` | `SELF_ONLY` (bawaan), `MUTUAL_FOLLOW_FRIENDS`, atau `PUBLIC_TO_EVERYONE` |
| TikTok | `disable_duet`, `disable_comment`, `disable_stitch` | `true` atau `false` |
| Instagram | `share_to_feed` | `true` (bawaan) atau `false` |

Bawaan YouTube adalah **publik**. Isi `private` untuk uji coba. Aplikasi TikTok yang belum lolos audit hanya bisa memakai `SELF_ONLY`.

## Arti status

**Video**

| Status | Arti |
| --- | --- |
| `uploaded` | Diterima, menunggu konversi |
| `transcoding` | Sedang dikonversi |
| `staging` | Sedang disalin ke R2, hanya kalau R2 diatur |
| `ready` | Siap dikirim |
| `failed` | Konversi gagal, lihat `error_message` |
| `cleaned` | File sudah dihapus, unggah lagi kalau mau dipakai |

File dihapus setelah semua job tayang, atau 7 hari setelah sebuah job gagal.

**Post**

| Status | Arti |
| --- | --- |
| `draft` | Belum dijadwalkan |
| `scheduled` | Menunggu waktunya |
| `processing` | Sedang dikirim |
| `partial` | Tayang di sebagian akun, gagal di sisanya |
| `published` | Tayang di semua akun |
| `failed` | Gagal di semua akun |

**Job**: `pending` (menunggu), `processing` (sedang dikirim), `polling` (menunggu platform memproses), `published`, atau `failed`.

**Akun**: `active`, `expired` (perlu login ulang), atau `revoked`.

## Pesan error

| Pesan | Yang perlu dilakukan |
| --- | --- |
| `zlftr is not reachable at ...` | Jalankan server zlftr, atau perbaiki `ZLFTR_BASE_URL` |
| `zlftr refused the API token` | Samakan `ZLFTR_API_TOKEN` dengan yang di server |
| `set either scheduled_at or publish_now` | Isi salah satu, jangan dua-duanya |
| `scheduled_at ... is in the past` | Pakai waktu yang akan datang, cek juga tahunnya |
| `path must be absolute` | Pakai path lengkap, misalnya `/Users/saya/video.mp4` |
| `kredensial OAuth untuk ... belum diisi di .env` | Isi kredensial platform itu, lalu mulai ulang server |
| `media masih digunakan oleh post` | Hapus post-nya dulu, atau pakai `force` kalau memang mau menghapus semuanya |
| `hanya job yang gagal yang bisa dicoba lagi` | Cek status job di `list_posts` |

## Keamanan

- Agent yang terhubung bisa **menerbitkan dan menghapus**. Biarkan client meminta persetujuan untuk tool yang menerbitkan dan menghapus.
- Petunjuk bawaan server meminta agent mengonfirmasi judul, caption, akun, dan waktu sebelum menerbitkan. Itu hanya petunjuk, bukan penghalang.
- Token login platform tidak pernah dikirim ke agent.
- Semua waktu dari zlftr memakai UTC. Kirim waktu dengan zona, misalnya `2027-01-15T19:00:00+07:00` untuk WIB.
