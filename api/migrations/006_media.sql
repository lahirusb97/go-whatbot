-- File name (inside MEDIA_DIR) of a saved image or voice note; NULL until downloaded from Meta.
ALTER TABLE messages ADD COLUMN IF NOT EXISTS media_path TEXT;
