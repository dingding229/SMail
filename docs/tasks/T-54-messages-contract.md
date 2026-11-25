# T-54 邮件接口契约测试 + 安全黑盒（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`、`api/openapi.yaml`（folders、messages、proxy/image 部分）、`docs/CONFIG.md`（T-13 新增的配置项）。
**禁止在本机编译或测试**，一律用 `scripts/remote.sh`。

## 背景
- T-53 已提交（36e9f25），我在服务器上复跑也通过。
- T-13 已提交（f8976cb），邮件查询和操作接口已实现。
- 契约已补充：附件接口返回 401、403、404、502；图片代理接口 `security: []`，返回 400、403、502。
- 开发会话正在做 T-30（发信和草稿），会改动 `internal/`；agy 正在做 T-21 前端。**本任务只改 `test/`**。

## 要做的事
1. **契约测试扩展**（`test/contract/`）：创建 alice 账户并等待同步完成后，覆盖以下接口：
   - `GET /folders`（含 `accountId` 过滤）
   - `GET /messages`：统一视图（role=inbox、starred、all）、按账户和文件夹查询、unread/starred/hasAttachments 过滤、中文和英文的 q 搜索（含 1–2 个字的短词）、limit 上限、游标翻页完整无重复
   - `GET /messages/{id}`：普通邮件、HTML 邮件、不存在的邮件返回 404
   - `PATCH`、`DELETE`、`POST /messages/batch`：**只能对你自己用 `mail-helper.sh` 新发的邮件操作**，并用 `mail-helper.sh assert` 确认服务器端已生效
   - `GET /messages/{id}/raw`：确认是 message/rfc822，并且带 Content-Disposition
   - `GET /messages/{id}/attachments/{attId}`：
     - Content-Disposition 要含 RFC 5987 文件名
     - 必须带 `nosniff`
     - `inline=true` 时，非图片和非 PDF 的附件仍然以 attachment 方式返回
   - `GET /messages/{id}/thread`
2. **签名 URL**（启用 T-53 的 fixme #6，并在契约测试中加上同样的断言）：
   - 无 Cookie、sig 有效 → 200
   - 篡改 sig、篡改 url 参数、sig 已过期 → 403
   - 无 Cookie 也无 sig 的附件请求 → 401
   - 把附件接口的签名拿去请求代理接口（或反过来），必须被拒绝
3. **XSS 黑盒**：用 `mail-helper.sh send-xss` 投递恶意邮件，然后通过 API 取回 `html`，断言：
   - 不含 `<script`、`on*=` 事件属性、`javascript:`、`<base`、`<meta`、`<iframe`、`<form`、`<svg`
   - 外链图片默认不出现原始 URL
   - `allowRemoteImages=true` 时，外链图片改写成 `/api/v1/proxy/image?...&exp=...&sig=...`
   - cid 图片改写成带签名的附件 URL
   - 再补充 10 个以上常见的绕过向量（大小写混写、实体编码的 `javascript:`、`data:text/html`、`srcset`、CSS `expression()`、`url()` 带转义等），写进 `xss.eml` 或新建一封邮件
4. **图片代理的 SSRF 黑盒**：
   - 签名需要服务端生成。可以先通过取 `allowRemoteImages=true` 的邮件拿到合法签名，再看能否改写；也可以在测试中直接使用 `SMAIL_SECRET_KEY`，按 T-13 的派生方式自己签名。方法自定，在 README 中说明。
   - 断言以下情况都被拒绝，且不发起连接（沿用 T-52 的 SYN 观察）：
     - `http://127.0.0.1/`
     - `http://169.254.169.254/`
     - `http://mail.smail.test/`（内网）
     - 指向内网的重定向
     - 非 http/https 协议
   - 如果要验证“合法公网图片”的正向情况，需要一个可控的公网图片源，这在当前环境里没有。这部分请在报告里说明，不要为了让测试通过而放宽 SSRF 策略。
5. 覆盖率输出更新：已实现的 operation 全部要有测试。

## 验收标准
- `test/scripts/contract.sh` 和 `test/scripts/e2e.sh` 在服务器上全部通过（e2e 中剩余的 fixme 保持跳过），报告中贴出实际输出。
- 报告中列出契约与实现之间的差异（如果有），以及发现的安全问题，标明严重程度和复现步骤。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
