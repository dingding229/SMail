-- 联系人按账户保存来源，删除账户时由外键级联清理。
CREATE TABLE contacts (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    address_key TEXT NOT NULL,
    address TEXT NOT NULL,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    name_at INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    hits INTEGER NOT NULL,
    weight INTEGER NOT NULL,
    PRIMARY KEY (account_id, address_key)
) WITHOUT ROWID;
CREATE INDEX contacts_address ON contacts(address_key);

-- 一至三个字符的索引键支持短查询和任意位置的字面子串匹配。
CREATE TABLE contact_grams (
    gram TEXT NOT NULL,
    account_id TEXT NOT NULL,
    address_key TEXT NOT NULL,
    PRIMARY KEY (gram, account_id, address_key),
    FOREIGN KEY (account_id, address_key) REFERENCES contacts(account_id, address_key) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX contact_grams_owner ON contact_grams(account_id, address_key);

-- SMTP 成功与 Sent 同步可能看到同一封邮件；每个来源只计一次。
CREATE TABLE contact_observations (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    message_key TEXT NOT NULL,
    address_key TEXT NOT NULL,
    weight INTEGER NOT NULL,
    PRIMARY KEY (account_id, message_key, address_key)
) WITHOUT ROWID;
