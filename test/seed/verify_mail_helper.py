#!/usr/bin/env python3
"""远程验证辅助工具，仅操作新建标记邮件并核对原邮件 UID。"""
import imaplib
import email
from email import policy
import os
import ssl
import subprocess
import sys

HELPER = os.path.join(os.path.dirname(__file__), "mail_helper.py")
CTX = ssl._create_unverified_context()

def invoke(*args):
    p = subprocess.run([sys.executable, HELPER, *args], text=True, capture_output=True)
    if p.returncode:
        raise RuntimeError(p.stderr.strip())
    return p.stdout.strip()

def original_uids(user):
    with imaplib.IMAP4_SSL("127.0.0.1", 993, ssl_context=CTX) as c:
        c.login(user + "@test.local", "testpass")
        c.select("INBOX", readonly=True)
        status, data = c.uid("search", None, "ALL")
        if status != "OK": raise RuntimeError("无法读取邮箱 UID")
        return set(data[0].split())

before = {u: original_uids(u) for u in ("alice", "bob")}
print("原邮件数量：", {u: len(v) for u, v in before.items()}, flush=True)
mode = sys.argv[1] if len(sys.argv) > 1 else "send"
if mode not in ("send", "send-xss"): raise ValueError("模式必须为 send 或 send-xss")
marker = invoke(mode)
print("已发送：", marker, flush=True)
try:
    print(invoke("assert", marker, "INBOX", "unseen"), flush=True)
    with imaplib.IMAP4_SSL("127.0.0.1", 993, ssl_context=CTX) as c:
        c.login("alice@test.local", "testpass")
        c.select("INBOX")
        status, rows = c.uid("search", None, "HEADER", "X-SMail-Test-Marker", '"' + marker + '"')
        if status != "OK" or len(rows[0].split()) != 1: raise RuntimeError("不能唯一定位测试邮件")
        if mode == "send-xss":
            status, parts = c.uid("fetch", rows[0].decode(), "(BODY.PEEK[])")
            if status != "OK" or not isinstance(parts[0], tuple): raise RuntimeError("读取 XSS 样本失败")
            msg = email.message_from_bytes(parts[0][1], policy=policy.default)
            html = next((part.get_content() for part in msg.walk() if part.get_content_type() == "text/html"), "")
            for vector in ("<script>", "onerror=", "javascript:", "https://example.invalid/", "cid:smail-xss-pixel@test.local"):
                if vector not in html: raise RuntimeError("缺失 XSS 样本向量：" + vector)
            if not any(part.get("Content-ID") == "<smail-xss-pixel@test.local>" for part in msg.walk()):
                raise RuntimeError("缺失 CID 图片")
            print("XSS、外链与 CID 样本完整", flush=True)
        status, _ = c.uid("store", rows[0].decode(), "+FLAGS.SILENT", "(\\Seen)")
        if status != "OK": raise RuntimeError("设置已读失败")
    print(invoke("assert", marker, "INBOX", "seen"), flush=True)
finally:
    print(invoke("clean", marker, "INBOX"), flush=True)
after = {u: original_uids(u) for u in ("alice", "bob")}
if any(not before[u].issubset(after[u]) for u in before):
    raise RuntimeError("原邮件 UID 有缺失")
print("清理后数量：", {u: len(v) for u, v in after.items()}, "原 UID 均保留", flush=True)
