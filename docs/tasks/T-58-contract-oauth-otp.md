# T-58 补契约用例：OAuth 客户端、验证码、阅读设置、SSE 摘要（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译、测试或运行浏览器**，一律使用 `scripts/remote.sh`。只改 `test/`。

## 背景
- 开发会话已完成以下任务，代码在工作区，尚未提交：
  - T-16：真实邮箱兼容；OAuth 客户端在线配置 `/oauth/clients`；
  - T-17：验证码提取 `MessageSummary.otp`、`GET /messages/otp/latest`、列表摘要预取、4 个新设置项。
- 前端由 agy 在 T-36 改版，邮件列表、设置路由和验证码界面都会变。E2E 选择器的更新等 T-36 完成后另派，**本任务不改 E2E**。
- **不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷**。

## 要做的事（黑盒契约测试，放在 `test/contract`）
1. `/oauth/clients`
   - `GET` 返回 200，内容符合 schema；未登录返回 401。
   - `PUT`：
     - 首次保存缺少 Secret 返回 400；
     - 保存成功后，响应里不含 Secret，`hasSecret=true`，`GET /oauth/config` 随之变为 true；
     - Secret 留空表示保留原值；
     - `tenant` 非法返回 400；
     - 跨站请求返回 403。
   - 环境变量来源（`source=env`）：PUT 和 DELETE 都返回 409。需要单独起一个带 `SMAIL_GMAIL_CLIENT_ID` 和 `SMAIL_GMAIL_CLIENT_SECRET` 的实例，用测试值。
   - `DELETE` 返回 204，之后 `/oauth/config` 变回 false。
   - 全程检查所有响应体里都不出现 Secret 的原值。
2. 验证码
   - 用 `test/seed/mail_helper.py` 给 alice 投递 3 封新邮件：中文验证码、英文验证码（`G-` 前缀）、含订单号但没有验证码。
   - 等摘要预取完成：轮询或订阅 SSE，最多 30 秒。然后断言：
     - 列表中这三封的 `snippet` 不为空；
     - `otp` 分别是对象、对象、`null`，并且符合 `Otp` schema。
   - `GET /messages/otp/latest`：返回 200，`messageId` 是最新的那封；关闭 `otpExtraction` 后返回 204，所有 otp 都变成 null；重新打开后恢复。
   - SSE：收到 `message.updated` 时，`snippet` 和 `otp` 字段符合契约。
   - 预取之后，IMAP 服务器上这三封邮件仍然没有 `\Seen` 标记。
3. 设置：`listDensity`、`showSnippet`、`otpExtraction`、`otpInNotifications` 的默认值正确；非法枚举值返回 400 或 422（以契约为准，契约没写清楚的，在报告中提出）。
4. 清理：结束后 alice 和 bob 的 INBOX 都是 12 封，Sent 和 Drafts 为空，没有遗留的临时容器。

## 验收
- `test/scripts/contract.sh` 全部通过，贴出实际输出。
- 如果发现契约与实现不一致，**不要放宽断言**。在报告中写清楚差异，并判断该改契约还是改实现。
- 按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
