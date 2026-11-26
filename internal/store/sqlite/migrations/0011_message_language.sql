CREATE TABLE message_language_cache (
 message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 operation TEXT NOT NULL, engine TEXT NOT NULL, target TEXT NOT NULL, body_hash TEXT NOT NULL,
 result BLOB NOT NULL CHECK(length(result) <= 524288),
 saved_at INTEGER NOT NULL,
 PRIMARY KEY(message_id, operation, engine, target, body_hash)
);
CREATE INDEX message_language_cache_age ON message_language_cache(saved_at DESC);
CREATE TABLE translation_usage (day TEXT PRIMARY KEY, characters INTEGER NOT NULL);
