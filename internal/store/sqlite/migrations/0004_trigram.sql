DROP TRIGGER message_fts_insert;
DROP TRIGGER message_fts_delete;
DROP TRIGGER message_fts_update;
DROP TABLE message_fts;
CREATE VIRTUAL TABLE message_fts USING fts5(subject, sender, body, content='messages', content_rowid='rowid', tokenize='trigram');
INSERT INTO message_fts(message_fts) VALUES('rebuild');
CREATE TRIGGER message_fts_insert AFTER INSERT ON messages BEGIN
    INSERT INTO message_fts(rowid,subject,sender,body) VALUES(new.rowid,new.subject,new.sender,new.body);
END;
CREATE TRIGGER message_fts_delete AFTER DELETE ON messages BEGIN
    INSERT INTO message_fts(message_fts,rowid,subject,sender,body) VALUES('delete',old.rowid,old.subject,old.sender,old.body);
END;
CREATE TRIGGER message_fts_update AFTER UPDATE OF subject,sender,body ON messages BEGIN
    INSERT INTO message_fts(message_fts,rowid,subject,sender,body) VALUES('delete',old.rowid,old.subject,old.sender,old.body);
    INSERT INTO message_fts(rowid,subject,sender,body) VALUES(new.rowid,new.subject,new.sender,new.body);
END;
