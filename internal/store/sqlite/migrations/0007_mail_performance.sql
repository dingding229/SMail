-- 以写入时的文件夹角色建立统一视图索引；文件夹改名或角色重新识别时同步维护。
ALTER TABLE messages ADD COLUMN folder_role TEXT NOT NULL DEFAULT '';
UPDATE messages SET folder_role = (SELECT role FROM folders WHERE id = messages.folder_id);
CREATE TRIGGER message_folder_role_update AFTER UPDATE OF role ON folders
WHEN old.role <> new.role BEGIN
  UPDATE messages SET folder_role = new.role WHERE folder_id = new.id;
END;
CREATE INDEX messages_role_date ON messages(folder_role,date DESC,id DESC);
CREATE INDEX messages_starred_date ON messages(starred,date DESC,id DESC);
CREATE INDEX messages_folder_seen ON messages(folder_id,seen,date DESC,id DESC);
CREATE INDEX messages_account_thread_date ON messages(account_id,json_extract(data,'$.ThreadID'),date DESC,id DESC);
