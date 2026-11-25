#!/usr/bin/env python3
"""通过 SMTP 投递样本，按 Message-ID 和收件账户去重。"""
import imaplib
import smtplib
import ssl
import sys
import time
from email import policy
from email.parser import BytesParser
from pathlib import Path

HOST = '127.0.0.1'
PASSWORD = 'testpass'
USERS = ('alice@test.local', 'bob@test.local')
FIXTURES = Path(__file__).resolve().parent.parent / 'fixtures' / 'eml'
CONTEXT = ssl._create_unverified_context()  # 仅供容器内测试自签证书

def present(client, message_id):
    status, result = client.uid('search', None, 'HEADER', 'Message-ID', f'"{message_id}"')
    if status != 'OK':
        raise RuntimeError(f'IMAP 搜索失败: {status}')
    return bool(result[0].split())

def main():
    fixtures = sorted(p for p in FIXTURES.glob('*.eml') if not p.name.startswith('.'))
    if not fixtures:
        raise RuntimeError('未找到 .eml 样本')
    for user in USERS:
        with imaplib.IMAP4_SSL(HOST, 993, ssl_context=CONTEXT, timeout=10) as imap:
            imap.login(user, PASSWORD)
            imap.select('INBOX')
            with smtplib.SMTP_SSL(HOST, 465, context=CONTEXT, timeout=10) as smtp:
                smtp.login(user, PASSWORD)
                for path in fixtures:
                    raw = path.read_bytes()
                    mid = str(BytesParser(policy=policy.default).parsebytes(raw, headersonly=True)['Message-ID'])
                    if not mid or mid == 'None':
                        raise RuntimeError(f'{path.name} 缺少 Message-ID')
                    if present(imap, mid):
                        print(f'{user}: 跳过 {path.name}')
                        continue
                    smtp.sendmail('sender@test.local', [user], raw)
                    for _ in range(50):
                        time.sleep(.1)
                        if present(imap, mid):
                            break
                    else:
                        raise RuntimeError(f'{user}: 已提交但未确认投递 {path.name}；重试前请检查队列')
                    print(f'{user}: 已投递 {path.name}')

if __name__ == '__main__':
    try:
        main()
    except (OSError, RuntimeError, imaplib.IMAP4.error, smtplib.SMTPException) as exc:
        sys.exit(f'播种失败：{exc}')
