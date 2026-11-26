-- 使用收信时间选出每个收件箱最新 50 封，再过滤未缓存、大小与日期。
CREATE INDEX messages_folder_receipt ON messages(folder_id,received_at DESC,id DESC);
