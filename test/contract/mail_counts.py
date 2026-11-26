#!/usr/bin/env python3
"""只读统计隔离邮局，或定向删除带指定测试主题标记的邮件。"""
import imaplib, os, re, ssl, sys
host = os.environ['SMAIL_T54_MAIL_HOST']
marker = sys.argv[1] if len(sys.argv) > 1 else None
if marker and not re.fullmatch(r't55-[0-9a-f]{16}', marker):
    raise ValueError('拒绝不安全的标记')
for user in ('alice', 'bob'):
    with imaplib.IMAP4_SSL(host, 993, ssl_context=ssl._create_unverified_context()) as c:
        c.login(user + '@test.local', 'testpass')
        for folder in ('INBOX', 'Sent', 'Drafts'):
            status, _ = c.select(folder, readonly=not marker)
            if status != 'OK':
                raise RuntimeError(f'{user}/{folder} 无法打开')
            if marker:
                status, data = c.uid('search', None, 'HEADER', 'SUBJECT', '"' + marker + '"')
                ids = data[0].split()
                if ids:
                    if b'UIDPLUS' not in b' '.join(c.capability()[1]).upper().split(): raise RuntimeError('需要 UIDPLUS')
                    uids = b','.join(ids).decode()
                    if c.uid('store', uids, '+FLAGS.SILENT', '(\\Deleted)')[0] != 'OK' or c.uid('expunge', uids)[0] != 'OK': raise RuntimeError('定向清理失败')
            else:
                status, data = c.uid('search', None, 'ALL')
                count = len(data[0].split())
                print(f'{user} {folder}={count}')
                if count != (12 if folder == 'INBOX' else 0): raise RuntimeError('邮件数量与预期不符')
