CREATE TABLE telegram_state (id INTEGER PRIMARY KEY CHECK(id=1), data BLOB NOT NULL);
CREATE TABLE telegram_queue (
 message_id TEXT PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
 binding TEXT NOT NULL,
 created_at INTEGER NOT NULL,
 next_at INTEGER NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX telegram_queue_due ON telegram_queue(next_at, created_at);
CREATE TABLE telegram_callbacks (
 ref TEXT PRIMARY KEY,
 message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 binding TEXT NOT NULL,
 expires_at INTEGER NOT NULL,
 UNIQUE(binding,message_id)
);
CREATE INDEX telegram_callbacks_expiry ON telegram_callbacks(expires_at);
