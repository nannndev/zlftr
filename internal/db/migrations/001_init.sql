CREATE TABLE IF NOT EXISTS accounts (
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

CREATE TABLE IF NOT EXISTS media_assets (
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

CREATE TABLE IF NOT EXISTS posts (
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

CREATE TABLE IF NOT EXISTS publish_jobs (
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

CREATE TABLE IF NOT EXISTS job_logs (
    id                      INTEGER PRIMARY KEY AUTOINCREMENT,
    publish_job_id          TEXT NOT NULL REFERENCES publish_jobs(id) ON DELETE CASCADE,
    level                   TEXT NOT NULL CHECK (level IN ('info', 'warn', 'error')),
    message                 TEXT NOT NULL,
    created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_publish_jobs_queue ON publish_jobs(status, next_run_at);
CREATE INDEX IF NOT EXISTS idx_accounts_expiry ON accounts(status, token_expires_at);
