-- Customer memory and AI audit trail. Idempotent: migrations re-run on every start.

-- Who sent a message: 'customer', 'ai' (model reply), 'bot' (scripted menu/trial text), 'agent' (staff).
-- NULL on rows written before this migration; read it together with direction.
ALTER TABLE messages ADD COLUMN IF NOT EXISTS sender       TEXT;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS agent        TEXT;    -- staff email when sender = 'agent'
ALTER TABLE messages ADD COLUMN IF NOT EXISTS delivered_at BIGINT;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS read_at      BIGINT;

-- What we know about a customer, as short structured facts the AI can use to personalise replies.
CREATE TABLE IF NOT EXISTS customer_profiles (
    contact_id BIGINT PRIMARY KEY REFERENCES contacts(id) ON DELETE CASCADE,
    facts      JSONB  NOT NULL DEFAULT '{}',
    updated_at BIGINT NOT NULL
);

-- Rolling memory of past chats: one row per quiet-period "session" of a conversation.
-- to_message_id marks how far we have summarised; an empty summary still advances it.
CREATE TABLE IF NOT EXISTS conversation_summaries (
    id              BIGSERIAL PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    from_message_id BIGINT NOT NULL,
    to_message_id   BIGINT NOT NULL,
    summary         TEXT   NOT NULL DEFAULT '',
    created_at      BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_summaries_conv ON conversation_summaries(conversation_id, to_message_id DESC);

-- One row per model call: cost, speed and what the model decided. Used to debug and tune prompts.
CREATE TABLE IF NOT EXISTS ai_runs (
    id                BIGSERIAL PRIMARY KEY,
    conversation_id   BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    message_id        BIGINT,                       -- the reply we stored, when there was one
    kind              TEXT   NOT NULL DEFAULT 'reply', -- 'reply' | 'memory'
    model             TEXT   NOT NULL DEFAULT '',
    prompt_version    TEXT   NOT NULL DEFAULT '',
    prompt_tokens     INTEGER NOT NULL DEFAULT 0,
    cached_tokens     INTEGER NOT NULL DEFAULT 0,
    completion_tokens INTEGER NOT NULL DEFAULT 0,
    latency_ms        INTEGER NOT NULL DEFAULT 0,
    outcome           TEXT   NOT NULL DEFAULT '',   -- text | register_trial | ask_product | ask_language | error
    error             TEXT,
    created_at        BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ai_runs_conv ON ai_runs(conversation_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_webhook_events_received ON webhook_events(received_at);
