ALTER TABLE messages ADD COLUMN otp_confidence REAL;
CREATE INDEX messages_otp_backfill ON messages(received_at DESC,id DESC) WHERE folder_role IN ('inbox','spam');
