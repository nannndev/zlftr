CREATE TABLE IF NOT EXISTS media_covers (
    media_asset_id   TEXT PRIMARY KEY REFERENCES media_assets(id) ON DELETE CASCADE,
    local_cover_path TEXT NOT NULL,
    offset_sec       REAL NOT NULL DEFAULT 0,
    mime_type        TEXT NOT NULL DEFAULT 'image/jpeg',
    updated_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS caption_presets (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    caption    TEXT NOT NULL DEFAULT '',
    hashtags   TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
