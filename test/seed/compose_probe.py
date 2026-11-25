#!/usr/bin/env python3
"""只读查询隔离邮局中包含指定唯一标记的邮件。"""
import base64
import email
import imaplib
import json
import os
import ssl
import sys
from email import policy
from email.utils import collapse_rfc2231_value
from email.header import decode_header, make_header

user, folder, marker = sys.argv[1:4]
if user not in ("alice", "bob") or folder not in ("INBOX", "Drafts", "Sent") or not marker.startswith(("t55-", "smail-t12-")):
    raise ValueError("只允许隔离测试账户及专用标记")
with imaplib.IMAP4_SSL(os.environ["SMAIL_T54_MAIL_HOST"], 993, ssl_context=ssl._create_unverified_context(), timeout=10) as client:
    client.login(user + "@test.local", "testpass")
    status, _ = client.select(folder, readonly=True)
    if status != "OK": raise RuntimeError("无法打开目标文件夹")
    status, data = client.uid("search", None, "HEADER", "SUBJECT", '"' + marker + '"')
    if status != "OK": raise RuntimeError("搜索失败")
    result = []
    for uid in data[0].split():
        status, parts = client.uid("fetch", uid, "(FLAGS BODY.PEEK[])")
        if status != "OK" or not isinstance(parts[0], tuple): raise RuntimeError("读取失败")
        msg = email.message_from_bytes(parts[0][1], policy=policy.compat32)
        attachments, texts, htmls = [], [], []
        related = []
        for container in msg.walk():
            if container.get_content_type() == "multipart/related":
                related.append([{ "contentType": part.get_content_type(), "contentId": str(part.get("Content-ID", "")),
                    "base64": base64.b64encode(part.get_payload(decode=True) or b"").decode() }
                    for part in container.walk() if not part.is_multipart()])
        for part in msg.walk():
            params = part.get_params(header="content-disposition", failobj=[])
            # 同时存在 ASCII fallback 与 RFC 2231 扩展参数时优先扩展参数。
            extended = next((v for k, v in params if k.lower() == "filename" and isinstance(v, tuple)), None)
            filename = collapse_rfc2231_value(extended) if extended else part.get_filename()
            if filename:
                attachments.append({"filename": filename, "base64": base64.b64encode(part.get_payload(decode=True) or b"").decode()})
            elif part.get_content_type() == "text/plain" and not part.is_multipart():
                texts.append((part.get_payload(decode=True) or b"").decode(part.get_content_charset() or "utf-8", "strict"))
            elif part.get_content_type() == "text/html" and not part.is_multipart():
                htmls.append((part.get_payload(decode=True) or b"").decode(part.get_content_charset() or "utf-8", "strict"))
        result.append({"subject":str(make_header(decode_header(msg.get("Subject", "")))), "messageId":str(msg.get("Message-ID", "")),
            "from":str(msg.get("From", "")), "to":str(msg.get("To", "")), "bcc":str(msg.get("Bcc", "")), "bccPresent": "Bcc" in msg,
            "flags":parts[0][0].decode("ascii", "replace"), "text":"\n".join(texts), "html":"\n".join(htmls), "inReplyTo":str(msg.get("In-Reply-To", "")), "references":str(msg.get("References", "")), "attachments":attachments, "related": related})
    print(json.dumps(result, ensure_ascii=True))
