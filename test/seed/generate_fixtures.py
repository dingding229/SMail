#!/usr/bin/env python3
"""生成可审查、稳定的 MIME 样本；仅在有意修改样本时执行。"""
from email.message import EmailMessage
from email.policy import SMTP
from email.header import Header
from email.utils import formatdate
from pathlib import Path
import base64

DEST = Path(__file__).resolve().parent.parent / 'fixtures' / 'eml'
DEST.mkdir(parents=True, exist_ok=True)

def new(name, subject):
    msg = EmailMessage(policy=SMTP)
    msg['From'] = 'sender@test.local'
    msg['To'] = 'alice@test.local, bob@test.local'
    msg['Subject'] = subject
    msg['Date'] = formatdate(1700000000, localtime=False)
    msg['Message-ID'] = f'<smail-{name}@test.local>'
    return msg

def save(name, msg):
    for index, part in enumerate(msg.walk()):
        if part.is_multipart():
            part.set_boundary(f'smail-{name}-{index}-boundary')
    (DEST / f'{name}.eml').write_bytes(msg.as_bytes())

m = new('plain', '纯文本测试')
m.set_content('这是一封纯文本测试邮件。\n第二行。')
save('plain', m)
m = new('html', 'HTML 与外链图片')
m.set_content('HTML 邮件的纯文本版本')
m.add_alternative('<html><body><h1>HTML 正文</h1><img src="https://example.invalid/tracker.png"></body></html>', subtype='html')
save('html', m)
m = new('cid', 'CID 内嵌图')
m.set_content('内嵌图片')
m.add_alternative('<html><body><img src="cid:pixel@test.local"></body></html>', subtype='html')
m.get_payload()[-1].add_related(base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/aWQAAAAASUVORK5CYII='), maintype='image', subtype='png', cid='<pixel@test.local>', filename='pixel.png', disposition='inline')
save('cid', m)
m = new('attachments', '多附件测试')
m.set_content('包含两个附件')
m.add_attachment(b'fixture text\n', maintype='text', subtype='plain', filename='sample.txt')
m.add_attachment(bytes(range(32)), maintype='application', subtype='octet-stream', filename='sample.bin')
save('attachments', m)
for charset, text in [('gbk','简体中文编码测试'), ('gb2312','简体中文测试'), ('big5','繁體中文編碼測試')]:
    # Header 指定字符集，正文同样使用该字符集；禁止隐式回退 UTF-8。
    m = new(charset, str(Header(text, charset)))
    m.replace_header('Subject', Header(text, charset).encode())
    m.set_content(text, charset=charset, cte='base64')
    save(charset, m)
    # 序列化后保留指定字符集的 RFC 2047 主题。
    path = DEST / f'{charset}.eml'
    lines = path.read_bytes().split(b'\r\n')
    lines = [b'Subject: ' + Header(text, charset).encode().encode('ascii') if line.startswith(b'Subject: ') else line for line in lines]
    path.write_bytes(b'\r\n'.join(lines))
m = new('long', '超长主题 ' + '测试主题' * 100)
m.set_content('超长主题正文')
save('long', m)
m = new('thread-root', '讨论：测试线程')
m.set_content('线程起始邮件')
save('thread-root', m)
m = new('thread-reply', 'Re: 讨论：测试线程')
m['In-Reply-To'] = '<smail-thread-root@test.local>'
m['References'] = '<smail-thread-root@test.local>'
m.set_content('线程回复邮件')
save('thread-reply', m)
m = new('unsubscribe', '订阅与退订')
m['List-Unsubscribe'] = '<mailto:unsubscribe@test.local>, <https://example.invalid/unsubscribe>'
m['List-Unsubscribe-Post'] = 'List-Unsubscribe=One-Click'
m.set_content('订阅测试')
save('unsubscribe', m)
m = new('malicious', '恶意 HTML 清洗测试')
m.set_content('无害替代文本')
m.add_alternative('''<html><head><style>@import url(https://example.invalid/x.css); body {background: url(https://example.invalid/track)}</style></head><body><script>window.evil=1</script><img src="x" onerror="alert(1)"><a href="javascript:alert(1)">危险链接</a><div style="background:url(javascript:alert(1));position:fixed">危险样式</div></body></html>''', subtype='html')
save('malicious', m)
print(f'已生成 {len(list(DEST.glob("*.eml")))} 个样本')
