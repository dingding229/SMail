# T-12 IMAP 同步引擎（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`（“测试服务器（强制）”一节）、`docs/PLAN.md` 第 2–3 节、`internal/store/store.go`、`internal/mail/`（T-11 已有连接层）。
**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。不改 `api/openapi.yaml`（需要改契约时在报告里提出）、`test/`、`design/`、`web/`。
本任务**不做**邮件查询和操作 API（T-13），也不做 SSE（T-40）。但要留出事件出口：同步引擎通过一个 `Notifier` 接口发布“新邮件、标记变化、文件夹计数变化、账户状态变化”事件，本任务先实现空实现和测试用的记录器。

## 要做的事
1. **同步管理器** `internal/sync`
   - 每个启用的账户一个 worker；服务启动时全部拉起，账户新增、启用、禁用、修改、删除时相应地启动、重启或停止。`POST /accounts/{id}/sync` 改为真正触发一次立即同步（仍返回 202）。
   - 连接复用 T-11 的 `internal/mail/imap`（安全模式、imap_id quirk、SSRF 防护、超时都沿用）。
   - 失败时指数退避（上限 15 分钟）。认证失败要把账户 `status` 置为 `auth_error` 并写入 `lastError`，之后不再重试，直到用户修改凭据。网络错误置为 `error` 并按退避重试。
   - 优雅停止：服务退出时取消所有 worker，30s 内结束。
2. **文件夹同步**
   - 用 LIST 加 SPECIAL-USE 识别 inbox、sent、drafts、trash、junk、archive 这几种角色。服务器不支持 SPECIAL-USE 时，按常见名称识别（含 163/QQ 的中文文件夹名，以及 Gmail 的 `[Gmail]/…`）。
   - 文件夹名使用 modified UTF-7 编码，要正确解码。
   - Gmail（`gmail_labels` quirk）只同步 INBOX、Sent、Drafts、Trash、Spam、Starred，跳过 `[Gmail]/All Mail`，避免重复。
   - 服务器上已删除的文件夹，本地连同其邮件一起删除。
3. **邮件增量同步**（每个文件夹）
   - 以 UIDVALIDITY 加 UID 为主键。UIDVALIDITY 变化时清空该文件夹的本地数据，然后重新同步。
   - 首次同步：只拉最近 N 封（`SMAIL_SYNC_INITIAL_LIMIT`，默认 500），从新到旧，并且分批（每批 100 封）。
   - 增量：拉取 UID 大于本地最大值的新邮件。服务器支持 CONDSTORE 时，用 `CHANGEDSINCE` 同步旗标变化；不支持时，对已有的 UID 范围重新取 FLAGS。服务器上已删除的 UID 要在本地删除，删除检测用 `UID SEARCH ALL` 或 QRESYNC 的 VANISHED。
   - 头部只取 ENVELOPE、FLAGS、BODYSTRUCTURE、RFC822.SIZE 和必要的头字段（References、In-Reply-To、List-Unsubscribe），**不下载正文**。
   - 正文按需拉取：提供 `FetchBody(ctx, messageID)`，取正文并用 go-message 解析出 text/html、附件元数据和内联图片的 cid，保存后返回。T-13 的阅读接口会调用它。
   - snippet 取正文前 200 字。首次同步时可以只拉一个很小的正文片段（`BODY.PEEK[TEXT]<0.2048>`）来生成，但**不要标记为已读**（一律用 PEEK）。
   - 编码：正确处理 RFC 2047 编码的头部，以及 GBK、GB18030、Big5 等字符集（`golang.org/x/text`）。乱码邮件不能导致整个文件夹的同步失败，只记录日志后跳过该封。
   - 会话串：根据 Message-ID、In-Reply-To 和 References 生成 `ThreadID`；没有这些头时，按标准化后的主题加参与者兜底。
4. **IDLE**
   - INBOX 维持一个 IDLE 连接，收到 EXISTS、EXPUNGE 或 FETCH 时触发增量同步。服务器不支持 IDLE 时，改为按 `SMAIL_SYNC_INTERVAL`（默认 2 分钟）轮询。
   - IDLE 每 25 分钟重新发起一次。
   - 其他文件夹按设置里的轮询间隔同步，默认 5 分钟。
5. **全文检索**
   - 写入 `message_fts`。现在的 `unicode61` 分词器不能切分中文，请评估并改用 `trigram`（modernc 的 SQLite 版本需支持），或采用其他可行方案。在报告里说明选择，并给出中文和英文各一个检索示例的结果。
   - 删除邮件时同步删除对应的索引。
6. **写回服务器的操作**（为 T-13 准备，本任务只实现方法并写测试，不暴露 API）：设置或清除 \Seen、\Flagged，移动（优先用 MOVE，不支持时用 COPY + 删除 + EXPUNGE），删除（移入 Trash；已经在 Trash 中的则彻底删除）。
   - 采用乐观更新：先改本地，再改服务器，服务器失败则回滚本地，并发出事件。

## 测试
- 单元测试用 go-imap 的内存服务器，覆盖：首次同步的条数限制、增量、旗标变化、服务器端删除、UIDVALIDITY 变化、文件夹改名或删除、GBK 编码的邮件、坏邮件跳过。
- 集成测试（tag `integration`）连接服务器上的测试邮局 `smail-test-mail`（网络 `smail-test-net`，主机名 `mail.smail.test`，账户 alice/bob，密码 testpass，每个账户已有 12 封样例邮件），覆盖：
  - 首次同步的结果与样例邮件一致；
  - 用 bob 通过 SMTP 给 alice 发一封邮件后，IDLE 能在 10s 内同步到这封新邮件；
  - 在服务器端标记已读、删除后，本地能同步过来；
  - 写回操作（标记、移动、删除）在服务器上生效。
- 注意：测试邮局是测试会话的共享资源。集成测试中新发的邮件、以及做的移动和删除，在测试结束时要清理干净，或者测试只针对自己新发的邮件进行操作，不要破坏那 12 封样例邮件。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 集成测试在服务器上通过，报告中贴出实际输出。
- 报告中写明：首次同步 12 封邮件的耗时；IDLE 收到新邮件的延迟；FTS 中文检索的示例结果。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
