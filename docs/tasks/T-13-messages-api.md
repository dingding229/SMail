# T-13 文件夹与邮件查询/操作 API（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。开始前请阅读：
- `docs/CONVENTIONS.md`，尤其是“测试服务器（强制）”一节；
- `api/openapi.yaml` 中的 folders、messages、proxy/image 部分；
- T-12 的 `internal/sync`，包括 `FetchBody` 和写回方法。

**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。不改 `api/openapi.yaml`（需要改契约时在报告中提出）、`test/`、`web/`、`design/`。

## 要做的事
按契约实现以下接口：

1. **`GET /folders`**（可按 `accountId` 过滤）：返回各文件夹的 `unreadCount` 和 `totalCount`，以及 `parentId`（按 delimiter 推导）。
2. **`GET /messages`**：
   - **统一视图**：不传 `accountId` 和 `folderId` 时，按 `role` 合并所有启用账户中同一 role 的文件夹，默认 `inbox`。`role=starred` 表示所有已加星标的邮件；`role=all` 表示所有账户、所有文件夹的邮件。
   - **过滤**：`unread`、`starred`、`hasAttachments` 可以和 `q` 叠加。`q` 走 T-12 的 FTS（trigram）。只有 1–2 个字的查询要能正常工作，并在报告里说明做法。
   - **分页**：按 `date DESC, id DESC` 做 keyset 游标分页，游标对客户端不透明（base64）。`limit` 默认 50，最大 200。分页过程中插入新邮件，不能导致重复或漏掉邮件。
3. **`GET /messages/{id}`**：
   - **正文**：未缓存时调用 `FetchBody` 拉取；服务器不可达时返回 502 Error。
   - **HTML 清洗**：用 bluemonday 的自定义策略：
     - 保留常见排版元素和内联样式白名单；
     - 移除 script、iframe、object、form、事件属性、`javascript:` 协议；
     - 链接统一加 `target=_blank rel="noopener noreferrer"`。
   - **cid 图片**：改写为 `/api/v1/messages/{id}/attachments/{attId}?inline=true`。
   - **外部图片**：
     - 默认把 `src`（以及 `srcset`、CSS 里的 `url()`）替换为占位，并设置 `hasRemoteImages=true`；
     - `allowRemoteImages=true` 时，改写为 `/api/v1/proxy/image?url=…&sig=…`，`sig` 是服务端 HMAC（密钥由 `SMAIL_SECRET_KEY` 派生）。
   - 读取不改变已读状态。
   - **签名 URL（重要）**：前端用不带 allow-same-origin 的 sandbox iframe 渲染正文，iframe 里的请求属于跨站，SameSite=Lax 的会话 Cookie 不会发送。因此正文中改写出来的 cid 图片 URL 和代理图片 URL 都要带 `exp`（默认当前时间 + 24h）和 `sig`。sig 是对“路径 + 关键参数 + exp”算的 HMAC。附件接口和代理接口在 sig 有效时**不需要会话**；没有 sig 时仍走会话认证。sig 无效或已过期返回 403。签名密钥从 `SMAIL_SECRET_KEY` 用 HKDF 派生，用途和加密密钥分开。
4. **`PATCH /messages/{id}`**（seen、flagged、folderId 移动）、**`DELETE /messages/{id}`**、**`POST /messages/batch`**（逐项返回成败）：
   - 这些操作都调用 T-12 的写回方法。
   - batch 时同账户的操作要合并成一次 IMAP 命令（UID 集合），不要逐封执行。
   - `archive`：移到该账户 role=archive 的文件夹；没有该文件夹时，这一项失败并给出说明。
   - `markSpam`：移到该账户 role=spam 的文件夹。
5. **`GET /messages/{id}/raw`**：从服务器流式取出完整原文，用 `BODY.PEEK[]`，`Content-Disposition: attachment`。
6. **`GET /messages/{id}/attachments/{attId}`**：
   - 按需从服务器取对应的 MIME part，并缓存到 `SMAIL_DATA_DIR/attachments/`，缓存总量设上限并按 LRU 淘汰，上限写进 CONFIG.md。
   - 设置正确的 Content-Type 和带 RFC 5987 文件名的 Content-Disposition。`inline=true` 时只允许图片和 PDF 以 inline 方式返回，其他类型一律 attachment。
   - 所有响应加 `X-Content-Type-Options: nosniff`。
   - 删除账户或邮件时清理对应的缓存文件（T-11 遗留项）。
7. **`GET /messages/{id}/thread`**：同账户内按 `ThreadID` 查询，按时间倒序。
8. **`GET /proxy/image`**：
   - 校验 sig；只允许 http 和 https。
   - DNS 解析后拒绝内网、环回、链路本地和元数据地址：这里与收发信不同，内网地址也要拒绝。连接要固定到已校验的 IP，防止 DNS rebinding。
   - 最多跟随 3 次重定向，每一跳都要重新校验。
   - 响应 Content-Type 必须是 `image/*`；大小上限 10 MiB；超时 10s。
   - 必须有有效的 sig+exp。
   - 不转发 Cookie 和 Referer，返回时加 `Cache-Control: private, max-age=86400`。

## 测试
- 单元测试：
  - HTML 清洗：用一组 XSS 向量，包括 `<img onerror>`、`<a href="javascript:">`、`<svg><script>`、`<style>@import`、`<base href>`、`<meta http-equiv=refresh>`；
  - cid 改写；
  - 外部图片拦截与放开；
  - 游标分页的稳定性；
  - 统一视图的合并；
  - 代理的 SSRF 拦截（含重定向到内网的情况）。
- 集成测试（tag `integration`，测试邮局）：
  - 同步 alice 的邮件后，用 API 列表、搜索中文和英文、读取 HTML 邮件、下载附件、取 raw；
  - 标记已读或星标后，服务器端也随之生效（可用测试会话提供的 `test/scripts/mail-helper.sh assert`）；
  - 批量移动和删除只能针对**自己新发的邮件**（用 `mail-helper.sh send` 发），不得破坏那 12 封样例邮件。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 集成测试在服务器上通过，报告中贴出实际输出。
- `test/scripts/contract.sh` 仍然全部通过（不要改 test/，只运行它）。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
