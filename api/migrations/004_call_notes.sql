-- Support staff's phone follow-ups: each call is logged as answered / not answered, and a chat
-- carries one free-text note about the client.
CREATE TABLE IF NOT EXISTS call_logs (
    id              BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id),
    outcome         TEXT NOT NULL CHECK (outcome IN ('answered', 'not_answered')),
    note            TEXT NOT NULL DEFAULT '',
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS call_logs_conversation_idx ON call_logs (conversation_id, created_at DESC);
ALTER TABLE conversation_prefs ADD COLUMN IF NOT EXISTS note TEXT NOT NULL DEFAULT '';
