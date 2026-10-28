-- Follow-ups support sets on a chat ("call me next Monday", "needs the software today 12 pm").
-- due_at is a unix time; done_at stays NULL until the reminder is ticked off.
CREATE TABLE IF NOT EXISTS reminders (
    id              BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    due_at          BIGINT NOT NULL,
    note            TEXT NOT NULL DEFAULT '',
    done_at         BIGINT,
    created_by      TEXT NOT NULL DEFAULT '',
    created_at      BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS reminders_due_idx ON reminders (due_at);
CREATE INDEX IF NOT EXISTS reminders_conversation_idx ON reminders (conversation_id);
