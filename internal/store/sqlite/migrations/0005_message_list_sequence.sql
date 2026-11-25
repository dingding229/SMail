ALTER TABLE messages ADD COLUMN list_sequence INTEGER NOT NULL DEFAULT 0;
UPDATE messages SET list_sequence=rowid;
CREATE TABLE message_list_counter (id INTEGER PRIMARY KEY CHECK(id=1), value INTEGER NOT NULL);
INSERT INTO message_list_counter VALUES (1, COALESCE((SELECT max(rowid) FROM messages),0));
CREATE TRIGGER message_list_sequence_insert AFTER INSERT ON messages BEGIN
    UPDATE message_list_counter SET value=value+1 WHERE id=1;
    UPDATE messages SET list_sequence=(SELECT value FROM message_list_counter WHERE id=1) WHERE id=new.id;
END;
CREATE INDEX messages_thread ON messages(account_id,json_extract(data,'$.ThreadID'),date DESC,id DESC);
