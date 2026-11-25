# T-30 发信、回复/转发、附件上传、草稿（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读：
- `docs/CONVENTIONS.md`（“测试服务器（强制）”一节）
- `api/openapi.yaml` 中的 compose 部分（`/uploads`、`/drafts`、`/send`、`ComposeInput`）
- `internal/mail/smtp`（T-11）
- `internal/sync` 的写回方法（T-12/T-13）

**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可修改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。

不可修改：`api/openapi.yaml`（需要改契约时在报告中提出）、`test/`、`web/`、`design/`。

## 要做的事
1. **`POST /uploads`**（multipart）
   - 单个文件上限 25 MiB，可配置。文件存放在 `SMAIL_DATA_DIR/uploads/`，24 小时后过期，由后台定时清理。
   - 文件名需要清洗：去掉路径和控制字符。Content-Type 以嗅探结果为准，兼顾声明的类型。
   - 返回 uploadId。
2. **邮件构建** `internal/compose`（用 go-message 生成标准 MIME）：
   - 结构为 multipart/mixed，其中正文是 multipart/alternative（text + html）；html 中引用的内联图片放在 multipart/related。
   - 只提供 html 时，自动生成纯文本版本：保留链接、列表和引用层级。
   - 头部要求：
     - From 用账户的 displayName 和 email；
     - 生成 Date 和 Message-ID，Message-ID 的域名取发件邮箱的域；
     - 中文主题和中文显示名按 RFC 2047 编码；
     - 附件文件名按 RFC 2231 编码，兼容 Outlook 和 QQ 邮箱。
   - 回复、全部回复、转发：
     - 根据 `inReplyToMessageId` 设置 In-Reply-To 和 References；
     - 全部回复时，收件人去掉自己的所有账户地址，并去重；
     - 主题前缀为 `Re: ` 或 `Fwd: `，避免重复叠加，也要识别中文“回复：”“转发：”；
     - 正文引用格式（“在 … 写道：”加 blockquote）由前端生成，后端不改写正文；
     - 转发时通过 `forwardAttachments` 引用原邮件的附件，从缓存或服务器读取。
   - 签名由前端插入，后端不追加。
   - 发送前对 html 用宽松策略清洗一次：去掉 script 和事件属性，保留样式。
3. **`POST /send`**
   - 校验：
     - 账户已启用；
     - 收件人数量 ≥1；
     - to、cc、bcc 合计不超过 100（可配置）；
     - 地址格式正确；
     - 上传 id 存在且未过期；
     - 邮件总大小不超过账户上限（默认 25 MiB，可在 providers 中配置）。
   - 通过 SMTP 同步发送：复用 T-11 的连接层，包括安全模式、SSRF 防护和超时。SMTP 返回错误时，给出 502 加中文说明，**不回显凭据**。
   - Bcc 只放进 envelope，不能写进头部。
   - 发送成功后：
     - 追加到该账户的“已发送”文件夹（IMAP APPEND，带 \Seen）。带 `server_saves_sent` quirk 的服务商（Gmail、Outlook，见 providers.yaml）跳过这一步，避免重复；
     - 有 draftId 时删除对应草稿；
     - 回复时给原邮件设置 \Answered；
     - 触发一次该账户的同步。
   - 返回 202 和 Message-ID。追加或删除草稿失败时，不影响“已发送”这个结果，只记录日志并在响应里附带 warning。warning 字段需要在报告中提议加入契约。
4. **草稿** `POST /drafts`、`PUT /drafts/{id}`、`DELETE /drafts/{id}`
   - 草稿通过 IMAP APPEND 存到账户的 Drafts 文件夹，带 \Draft 和 \Seen。
   - 更新草稿 = 追加新版本，然后删除旧版本（EXPUNGE），返回新的 draftId。
   - 草稿中的附件要一起写入 MIME，下次打开草稿时能还原附件。
   - 本地 messages 表要立即可见，不能等下一轮同步。
5. **发件速率**：每个账户每分钟最多 30 封，可配置，防止误操作。

## 测试
- **单元测试**：
  - MIME 结构（解析回来逐项比对）；
  - 中文主题、显示名、附件名的编码；
  - 全部回复的收件人计算；
  - 主题前缀；
  - Bcc 不出现在头部；
  - 上传清理。
- **集成测试**（tag `integration`，测试邮局）：
  - alice 发给 bob（带附件和中文主题），bob 用 IMAP 收到后解析，内容一致；alice 的 Sent 中有且只有一份；
  - 回复后原邮件带上 \Answered；
  - 草稿：保存、更新、删除，服务器 Drafts 文件夹的状态正确；
  - 只能操作本次新建的邮件，最后要清理干净，**不得破坏 12 封样例邮件**。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 集成测试和 `test/scripts/contract.sh` 在服务器上通过，报告中贴出实际输出。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
