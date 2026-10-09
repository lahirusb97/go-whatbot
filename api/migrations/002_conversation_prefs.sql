CREATE TABLE IF NOT EXISTS conversation_prefs (
    conversation_id BIGINT PRIMARY KEY REFERENCES conversations(id),
    language        TEXT NOT NULL DEFAULT '',
    lang_asked_at   BIGINT NOT NULL DEFAULT 0
);
