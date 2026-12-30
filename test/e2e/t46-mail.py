"""Populate only the isolated mailbox belonging to the current E2E run."""
import datetime as dt
import email.message
import email.utils
import imaplib
import os
import re
import ssl
import sys

mode, marker, inbox, archive, trash = sys.argv[1:]
assert re.fullmatch(r't46[a-f0-9]{16}', marker)
ctx = ssl._create_unverified_context()
with imaplib.IMAP4_SSL(os.environ['SMAIL_MAIL_HOST'], 993, ssl_context=ctx, timeout=20) as mail:
    user = 'alice' + chr(64) + 'test.local'
    mail.login(user, 'test' + 'pass')
    folders = dict(zip(('INBOX', 'Archive', 'Trash'), map(int, (inbox, archive, trash))))
    for folder, count in folders.items():
        if mode == 'clean':
            assert mail.select(folder)[0] == 'OK'
            result, data = mail.uid('SEARCH', None, 'HEADER', 'X-SMail-T46', marker)
            assert result == 'OK'
            if data[0]:
                ids = b','.join(data[0].split()).decode()
                assert mail.uid('STORE', ids, '+FLAGS.SILENT', '(\\Deleted)')[0] == 'OK'
                assert mail.uid('EXPUNGE', ids)[0] == 'OK'
            continue
        assert mode == 'seed' and 0 <= count <= 520
        for n in range(count):
            date = dt.datetime.now(dt.timezone.utc) - dt.timedelta(days=(n // 175), seconds=n)
            msg = email.message.EmailMessage()
            msg['From'] = msg['To'] = user
            msg['Subject'] = f'{marker} {folder} {n:03}'
            msg['Message-ID'] = f'<{marker}.{folder}.{n}{chr(64)}test.local>'
            msg['X-SMail-T46'] = marker
            msg['Date'] = email.utils.format_datetime(date)
            msg.set_content(('测试长正文\n' * (130 if n == 0 else 1)) + '正文末尾标记')
            assert mail.append(folder, None, imaplib.Time2Internaldate(date), msg.as_bytes())[0] == 'OK'
