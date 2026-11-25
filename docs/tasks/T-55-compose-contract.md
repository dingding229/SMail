# T-55 契约测试收尾 + 发信/草稿黑盒（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。只改 `test/`。

## 背景
- T-54 已提交（68cb4f2）。你报告的两处契约差异，我已按以下方式处理：
  - `GET /messages` 新增 `400 Error`。
  - 附件下载的 200 响应改为 `'*/*'`（binary），因为附件返回的是自身的 MIME 类型。`application/*`、`image/*` 这类范围写法我也试过，但 libopenapi-validator v0.13 不支持 `*/*`，也不支持类型范围，所以现在 `TestMessagesAndSecurity` 仍然失败。这是测试工具的限制，契约本身符合 OpenAPI 规范。
- `/send` 的 202 响应新增可选字段 `warning`，并新增 `400` 和 `429`（带 `Retry-After`）。
- 开发会话的 T-30（上传、发信、草稿）已完成，代码已在工作区（我会在复核后提交）。现在它正在修复字符集别名问题。

## 要做的事
1. **修复二进制响应的校验**：
   - 只要契约声明了 `*/*` 或 `type/*`，就按 RFC 7231 的媒体范围规则匹配 Content-Type。
   - 可以先尝试升级到支持该规则、且兼容 Go 1.25 的 libopenapi-validator 版本；如果没有合适版本，就在测试辅助代码里实现：先自行按范围检查 Content-Type，再把剩余部分交给校验器。
   - 不能整体豁免附件接口，其他校验（状态码、头部、nosniff、Content-Disposition）照常进行。
2. **补充 T-30 的契约测试和黑盒测试**，覆盖以下接口：
   - `POST /uploads`：正常上传；超过大小限制（可通过配置调小）；文件名中带路径或控制字符时被清洗。
   - `POST /drafts`、`PUT /drafts/{id}`、`DELETE /drafts/{id}`：用 IMAP 确认服务器上的 Drafts 文件夹状态正确，并且重新打开草稿时附件能还原。
   - `POST /send`，覆盖以下场景：
     - alice 发给 bob，带中文主题和中文附件名。用 IMAP 在 bob 那边解析后，逐项比对内容。
     - Bcc 不出现在收件人看到的邮件头里。
     - alice 的“已发送”中只有一份。
     - 回复后，原邮件带上 `\Answered` 标记。
     - 转发时附件内容一致。
     - 收件人超过上限 → 400 或 422（以契约为准）。
     - 连续发送超过限流 → 429，并带 `Retry-After`。测试时可以通过配置把限流调小。
   - 安全：任何响应和服务端日志中都不得出现 SMTP 密码。
   - 所有写操作都只针对测试中新建的邮件，并在结束时清理干净；继续使用 T-54 的隔离临时邮局。
3. 覆盖率要求：已实现的 operation 全部要有测试。报告中列出剩下未实现的 operation（预期只有 events、push、oauth、settings）。

## 验收标准
- `test/scripts/contract.sh` 和 `test/scripts/e2e.sh` 在服务器上全部通过（剩余的 fixme 可以保持跳过），报告中贴出实际输出。
- 如果开发会话仍在修改 `internal/`，导致构建暂时失败，可以等它修完后重跑；但不要修改 `internal/`。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
