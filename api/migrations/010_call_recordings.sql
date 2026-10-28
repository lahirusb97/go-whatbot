-- Phone calls support recorded and uploaded from the mobile app, kept per chat (customer number).
-- recorded_at is when the call was recorded (the phone's file time); created_at is when it was uploaded.
CREATE TABLE IF NOT EXISTS call_recordings (
    id              BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    ext             TEXT NOT NULL,
    size            BIGINT NOT NULL,
    duration_sec    INTEGER NOT NULL DEFAULT 0,
    recorded_at     BIGINT NOT NULL,
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS call_recordings_conversation_idx ON call_recordings (conversation_id, recorded_at DESC);
