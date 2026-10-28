-- Support can switch the AI auto-reply off for one chat (to talk to the customer themselves) and back on.
ALTER TABLE conversation_prefs ADD COLUMN IF NOT EXISTS ai_paused BOOLEAN NOT NULL DEFAULT FALSE;
