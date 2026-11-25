CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL CHECK(json_valid(value)));
CREATE TABLE auth_state (
    id INTEGER PRIMARY KEY CHECK(id = 1), revision INTEGER NOT NULL CHECK(revision > 0),
    password_hash TEXT NOT NULL, totp BLOB, pending_totp BLOB, pending_owner BLOB,
    pending_until INTEGER NOT NULL DEFAULT 0, last_totp_step INTEGER NOT NULL DEFAULT -1,
    CHECK(pending_owner IS NULL OR length(pending_owner)=32)
);
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY NOT NULL CHECK(length(token_hash)=32),
    created_at INTEGER NOT NULL, expires_at INTEGER NOT NULL CHECK(expires_at > created_at)
);
CREATE INDEX sessions_expiry ON sessions(expires_at);
CREATE TABLE accounts (
    id TEXT PRIMARY KEY NOT NULL, data TEXT NOT NULL CHECK(json_valid(data)), sealed_credentials BLOB
);
CREATE TABLE folders (
    id TEXT PRIMARY KEY NOT NULL, account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    path TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('inbox','sent','drafts','trash','spam','archive','starred','all','other')),
    data TEXT NOT NULL CHECK(json_valid(data)), UNIQUE(account_id, path), UNIQUE(account_id, id)
);
CREATE INDEX folders_role ON folders(role, id);
CREATE TABLE messages (
    id TEXT PRIMARY KEY NOT NULL, account_id TEXT NOT NULL, folder_id TEXT NOT NULL,
    uidvalidity INTEGER NOT NULL CHECK(uidvalidity BETWEEN 1 AND 4294967295),
    uid INTEGER NOT NULL CHECK(uid BETWEEN 1 AND 4294967295),
    date INTEGER NOT NULL, seen INTEGER NOT NULL CHECK(seen IN (0,1)), starred INTEGER NOT NULL CHECK(starred IN (0,1)),
    has_attachments INTEGER NOT NULL CHECK(has_attachments IN (0,1)),
    subject TEXT NOT NULL, sender TEXT NOT NULL, body TEXT NOT NULL,
    data TEXT NOT NULL CHECK(json_valid(data)),
    UNIQUE (account_id, folder_id, uidvalidity, uid),
    FOREIGN KEY (account_id, folder_id) REFERENCES folders(account_id, id) ON DELETE CASCADE
);
CREATE INDEX messages_date ON messages(date DESC, id DESC);
CREATE INDEX messages_account_date ON messages(account_id, date DESC, id DESC);
CREATE INDEX messages_folder_date ON messages(folder_id, date DESC, id DESC);
CREATE TABLE attachments (
    id TEXT NOT NULL, message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    data TEXT NOT NULL CHECK(json_valid(data)), PRIMARY KEY (message_id, id)
);
CREATE TABLE push_subscriptions (endpoint TEXT PRIMARY KEY NOT NULL, data TEXT NOT NULL CHECK(json_valid(data)));
CREATE TABLE uploads (id TEXT PRIMARY KEY NOT NULL, expires_at INTEGER NOT NULL, data TEXT NOT NULL CHECK(json_valid(data)));
CREATE INDEX uploads_expiry ON uploads(expires_at);
