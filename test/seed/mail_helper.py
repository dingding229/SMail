#!/usr/bin/env python3
"""T-12 测试邮件工具；仅操作专属唯一标记，避免触碰样例。"""
import email
from email import policy
from email.parser import BytesParser
from pathlib import Path
import imaplib
import re
import os
import smtplib
import ssl
import sys
import uuid
from email.message import EmailMessage
from email.utils import formatdate

CTX = ssl._create_unverified_context()  # 仅测试邮局
HOST = os.environ.get("SMAIL_MAIL_HOST", "127.0.0.1")
MARKER = re.compile(r"^smail-t12-[0-9a-f]{32}$")

def connect(readonly=True, folder="INBOX"):
    client = imaplib.IMAP4_SSL(HOST, 993, ssl_context=CTX, timeout=10)
    client.login("alice@test.local", "testpass")
    status, _ = client.select('"' + folder + '"', readonly=readonly)
    if status != "OK":
        raise RuntimeError("无法打开目标文件夹")
    return client

def find(client, marker):
    if not MARKER.fullmatch(marker):
        raise ValueError("标记格式不正确")
    status, data = client.uid("search", None, "HEADER", "X-SMail-Test-Marker", '"' + marker + '"')
    if status != "OK":
        raise RuntimeError("搜索失败")
    found = []
    for uid in data[0].split():
        status, parts = client.uid("fetch", uid, "(BODY.PEEK[HEADER.FIELDS (X-SMAIL-TEST-MARKER)] FLAGS)")
        if status != "OK" or not parts or not isinstance(parts[0], tuple):
            raise RuntimeError("读取标记失败")
        header = email.message_from_bytes(parts[0][1])
        if header.get("X-SMail-Test-Marker") == marker:
            found.append((uid, parts[0][0]))
    return found

def main():
    if len(sys.argv) == 2 and sys.argv[1] in ("send", "send-xss", "send-otp-zh", "send-otp-en", "send-otp-g", "send-order", "send-long", "send-tall-html"):
        marker = "smail-t12-" + uuid.uuid4().hex
        if sys.argv[1] == "send-xss":
            msg = BytesParser(policy=policy.SMTP).parsebytes((Path(__file__).parent / "xss.eml").read_bytes())
            msg.replace_header("Subject", "SMail XSS " + marker)
        else:
            msg = EmailMessage()
            msg["From"] = "bob@test.local"; msg["To"] = "alice@test.local"
            msg["Subject"] = "SMail T-12 " + marker
        msg["X-SMail-Test-Marker"] = marker
        msg["Message-ID"] = "<" + marker + "@test.local>"
        if sys.argv[1] != "send-xss":
            msg["Date"] = formatdate(localtime=False)
            bodies = {"send": "测试消息 " + marker, "send-long": ("测试长正文\n" * 400), "send-otp-zh": "您的登录验证码为 482913，6 分钟内有效。", "send-otp-en": "G-123456 is your Google verification code", "send-otp-g": "G-482913 is your Google verification code", "send-order": "您有一笔订单，订单号 795618。"}
            if sys.argv[1] == "send-tall-html":
                rows = "".join('<p style="margin:0;height:40px">第 %d 行 TALL-LINE</p>' % i for i in range(60))
                html = ('<html><head><style>html,body{height:100%!important;margin:0}</style></head><body>'
                        '<div style="height:100%;overflow:hidden"><table width="100%" height="100%"><tr><td>'
                        + rows + '<p id="tall-end">TALL-END</p></td></tr></table></div></body></html>')
                msg.set_content("纯文本备选 " + marker)
                msg.add_alternative(html, subtype="html")
            else:
                msg.set_content(bodies[sys.argv[1]])
        with smtplib.SMTP_SSL(HOST, 465, context=CTX, timeout=10) as smtp:
            smtp.login("bob@test.local", "testpass")
            smtp.send_message(msg)
        with connect() as client:
            import time
            for _ in range(50):
                if find(client, marker):
                    print(marker); return
                time.sleep(.1)
        raise RuntimeError("已提交 SMTP，但未确认投递；标记：" + marker)
    if len(sys.argv) not in (3, 4, 5):
        raise ValueError("用法：send | clean 标记 [文件夹] | assert 标记 文件夹 seen|unseen")
    action, marker = sys.argv[1:3]
    folder = sys.argv[3] if len(sys.argv) > 3 else "INBOX"
    if action == "assert" and len(sys.argv) == 5:
        expected = sys.argv[4]
        if expected not in ("seen", "unseen", "answered", "unanswered"): raise ValueError("状态必须为 seen、unseen、answered 或 unanswered")
        with connect(True, folder) as client:
            found = find(client, marker)
            if len(found) != 1: raise RuntimeError("标记邮件数量不是 1")
            seen = re.search(rb"(?:^|[ (])\\Seen(?:[ )]|$)", found[0][1], re.I) is not None
            answered = re.search(rb"(?:^|[ (])\\Answered(?:[ )]|$)", found[0][1], re.I) is not None
            if expected in ("seen", "unseen") and seen != (expected == "seen"): raise RuntimeError("Seen 状态与预期不符")
            if expected in ("answered", "unanswered") and answered != (expected == "answered"): raise RuntimeError("Answered 状态与预期不符")
            print(f"OK marker={marker} folder={folder} {expected}")
    elif action == "clean" and len(sys.argv) in (3,4):
        with connect(False, folder) as client:
            status, caps = client.capability()
            if status != "OK" or b"UIDPLUS" not in b" ".join(caps).upper().split():
                raise RuntimeError("需要 UIDPLUS，拒绝全局 EXPUNGE")
            found = find(client, marker)
            if not found: print("标记邮件已不存在"); return
            uids = b",".join(uid for uid, _ in found).decode()
            status, _ = client.uid("store", uids, "+FLAGS.SILENT", "(\\Deleted)")
            if status != "OK": raise RuntimeError("设置删除标记失败")
            status, _ = client.uid("expunge", uids)
            if status != "OK": raise RuntimeError("定向 UID EXPUNGE 失败")
            print(f"已清理 {len(found)} 封标记邮件")
    else:
        raise ValueError("命令或参数不正确")

if __name__ == "__main__":
    try: main()
    except (ValueError, RuntimeError, OSError, imaplib.IMAP4.error, smtplib.SMTPException) as e:
        sys.exit("操作失败：" + str(e))
