export type PlatformName = "instagram" | "tiktok" | "youtube";

export const PLATFORM_LABEL: Record<PlatformName, string> = {
  instagram: "Instagram",
  tiktok: "TikTok",
  youtube: "YouTube",
};

export const MEDIA_STATUS_LABEL: Record<MediaAsset["status"], string> = {
  uploaded: "Menunggu diproses",
  transcoding: "Sedang diproses",
  staging: "Menyiapkan tautan",
  ready: "Siap",
  failed: "Gagal diproses",
  cleaned: "File sudah dihapus",
};

export const JOB_STATUS_LABEL: Record<PublishJob["status"], string> = {
  pending: "Menunggu",
  processing: "Mengirim",
  polling: "Diproses platform",
  published: "Tayang",
  failed: "Gagal",
};

export interface HealthInfo {
  service: string;
  status: string;
  time: string;
  ffmpeg_available: boolean;
  r2_configured: boolean;
  master_key_set: boolean;
  providers: Record<string, boolean>;
}

export interface MediaAsset {
  id: string;
  original_filename: string;
  status: "uploaded" | "transcoding" | "staging" | "ready" | "failed" | "cleaned";
  width?: number;
  height?: number;
  duration_sec?: number;
  file_size_bytes?: number;
  r2_public_url?: string;
  error_message?: string;
  created_at?: string;
  cleaned_at?: string;
}

export interface MediaLibraryItem extends MediaAsset {
  post_count: number;
  published_count: number;
}

export interface Account {
  id: string;
  platform: PlatformName;
  external_account_id: string;
  display_name: string;
  status: "active" | "expired" | "revoked";
  token_expires_at: string;
  scopes: string;
  updated_at: string;
}

export interface PublishJob {
  id: string;
  post_id: string;
  account_id: string;
  account_name: string;
  platform: PlatformName;
  status: "pending" | "processing" | "polling" | "published" | "failed";
  attempt_count: number;
  max_attempts: number;
  next_run_at: string;
  platform_post_id?: string;
  platform_permalink?: string;
  last_error?: string;
  platform_options_json: string;
  updated_at: string;
}

export interface Post {
  id: string;
  title: string;
  caption: string;
  hashtags: string;
  scheduled_at: string;
  status: "draft" | "scheduled" | "processing" | "partial" | "published" | "failed";
  created_at: string;
  media: MediaAsset;
  jobs: PublishJob[];
}

export interface JobLog {
  id: number;
  level: "info" | "warn" | "error";
  message: string;
  created_at: string;
}

async function handleJSON<T>(res: Response): Promise<T> {
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `HTTP ${res.status}`);
  }
  return data as T;
}

export async function fetchHealth(): Promise<HealthInfo> {
  return handleJSON<HealthInfo>(await fetch("/api/health"));
}

export async function fetchAccounts(): Promise<{
  accounts: Account[];
  configured: Record<string, boolean>;
}> {
  return handleJSON(await fetch("/api/accounts"));
}

export async function deleteAccount(id: string): Promise<void> {
  await handleJSON(await fetch(`/api/accounts/${id}`, { method: "DELETE" }));
}

export async function refreshAccount(id: string): Promise<{ status: string; token_expires_at: string }> {
  return handleJSON(await fetch(`/api/accounts/${id}/refresh`, { method: "POST" }));
}

export async function fetchPosts(): Promise<{ posts: Post[] }> {
  return handleJSON(await fetch("/api/posts"));
}

export async function createPost(payload: {
  media_asset_id: string;
  title: string;
  caption: string;
  hashtags: string;
  scheduled_at: string;
  targets: { account_id: string; options?: Record<string, unknown> }[];
}): Promise<{ id: string; status: string; job_ids: string[] }> {
  return handleJSON(
    await fetch("/api/posts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    })
  );
}

export async function deletePost(id: string): Promise<void> {
  await handleJSON(await fetch(`/api/posts/${id}`, { method: "DELETE" }));
}

export async function updatePost(
  id: string,
  payload: {
    title?: string;
    caption?: string;
    hashtags?: string;
    scheduled_at?: string;
  }
): Promise<{ id: string; status: string }> {
  return handleJSON(
    await fetch(`/api/posts/${id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    })
  );
}

export async function deployPost(
  id: string,
  payload?: {
    targets?: { account_id: string; options?: Record<string, unknown> }[];
  }
): Promise<{ id: string; status: string }> {
  return handleJSON(
    await fetch(`/api/posts/${id}/deploy`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload ?? {}),
    })
  );
}

export async function retryJob(id: string): Promise<void> {
  await handleJSON(await fetch(`/api/jobs/${id}/retry`, { method: "POST" }));
}

export async function fetchJobLogs(id: string): Promise<{ logs: JobLog[] }> {
  return handleJSON(await fetch(`/api/jobs/${id}/logs`));
}

export async function fetchMediaLibrary(params?: {
  status?: string;
  q?: string;
}): Promise<{ media: MediaLibraryItem[] }> {
  const qs = new URLSearchParams();
  if (params?.status) qs.set("status", params.status);
  if (params?.q) qs.set("q", params.q);
  const query = qs.toString();
  return handleJSON(await fetch(`/api/media${query ? `?${query}` : ""}`));
}

export async function fetchMedia(id: string): Promise<MediaAsset> {
  return handleJSON(await fetch(`/api/media/${id}`));
}

export async function deleteMedia(
  id: string,
  force = true
): Promise<{ id: string; deleted: boolean }> {
  return handleJSON(
    await fetch(`/api/media/${id}${force ? "?force=true" : ""}`, {
      method: "DELETE",
    })
  );
}

export async function retranscodeMedia(
  id: string
): Promise<{ id: string; status: string }> {
  return handleJSON(
    await fetch(`/api/media/${id}/retranscode`, { method: "POST" })
  );
}

export function uploadMediaWithProgress(
  file: File,
  onProgress: (percent: number) => void
): Promise<MediaAsset> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/media/upload");
    xhr.upload.onprogress = (evt) => {
      if (evt.lengthComputable) {
        onProgress(Math.round((evt.loaded / evt.total) * 100));
      }
    };
    xhr.onload = () => {
      try {
        const data = JSON.parse(xhr.responseText || "{}");
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data as MediaAsset);
        } else {
          reject(new Error(data.error || `Upload gagal (HTTP ${xhr.status})`));
        }
      } catch {
        reject(new Error(`Upload gagal (HTTP ${xhr.status})`));
      }
    };
    xhr.onerror = () => reject(new Error("Koneksi ke server gagal saat upload"));
    const form = new FormData();
    form.append("video", file);
    xhr.send(form);
  });
}

export function formatDuration(sec?: number): string {
  if (!sec || sec <= 0) return "--:--";
  const m = Math.floor(sec / 60);
  const s = Math.round(sec % 60);
  return `${m}:${s.toString().padStart(2, "0")}`;
}

export function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function parseSQLiteDate(raw: string): Date {
  if (!raw) return new Date();
  if (raw.includes("T")) return new Date(raw);
  return new Date(raw.replace(" ", "T") + "Z");
}

export function titleFromFilename(name: string): string {
  return name.replace(/\.[^.]+$/, "").replace(/[_-]+/g, " ");
}

export function toDatetimeLocalValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
