ALTER TABLE messages ADD COLUMN received_at INTEGER NOT NULL DEFAULT 0;
UPDATE messages SET received_at=date;
ALTER TABLE messages ADD COLUMN snippet_ready INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN otp_code TEXT;
ALTER TABLE messages ADD COLUMN otp_expires_at INTEGER;
CREATE INDEX messages_preview_recent ON messages(folder_id, received_at DESC, id DESC) WHERE snippet_ready=0;
CREATE INDEX messages_otp_active ON messages(otp_expires_at,received_at DESC,id DESC) WHERE folder_role='inbox' AND otp_code IS NOT NULL;
