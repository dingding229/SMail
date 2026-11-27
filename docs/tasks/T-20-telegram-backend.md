# T-20 Telegram 推送、按钮交互与 TMA 后端（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**（Go 后端 + Vue 3 前端，单 Docker 镜像，单管理员用户）。

## 通用规则（必须遵守）
- **禁止在本机编译或测试**，一律通过 `scripts/remote.sh go '…'`、`test/scripts/*.sh` 在测试服务器执行。
- 只改 `internal/`、`cmd/`、`api/openapi.yaml`、`docs/`，以及对应的 `test/contract/`。**不要改 `web/`**（前端另行派单）。
- 不要执行 git 写操作；不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷；不要读取真实邮箱数据或凭据；**测试中不要访问真实 api.telegram.org**，一律用本地假 Bot API 服务。
- 中文注释、错误信息和报告。耗时命令用长 yield_time_ms，输出只保留摘要。

## 参考（只读，GPL-2.0，**只参考思路，不要复制代码**）
PMail：`/Volumes/SSD/项目/pmail/src/server/services/telegram/`（`bot.go`、`settings.go`、`worker.go`、`actions.go`、`webapp.go`）、`server/controllers/telegram_webapp.go`。它用 getUpdates 长轮询、`copy_text` 按钮、`callback_data` 按钮、`web_app` 按钮，以及 initData 校验加短期票据。

SMail 现状：新邮件事件见 `internal/sync/events.go`；Web Push 见 `internal/push/service.go`（排队、合并、按设置开关，可参考它挂接 Telegram）；翻译与 AI 见 `internal/mailintel`；密钥加密方式同 `/settings/ai`；出站防护在 `internal/netguard`；公网地址为配置 `SMAIL_BASE_URL`。

## 用户已定的产品决策
- 推送范围：**所有邮箱收件箱的新邮件**，垃圾邮件不推；设置里可按邮箱关闭。
- 推送内容：**发件人 + 主题 + 摘要（约 300 字）**；识别到验证码时单独一行显示，并带一键复制按钮。
- TMA：用 `SMAIL_BASE_URL` 生成链接；**仅当它是 https 时**才发 TMA 按钮，否则隐藏。
- 代理：**可选** HTTP / SOCKS5 代理，不填则直连。

## 要求

### 1. 配置与绑定
- `GET /settings/telegram`、`PUT /settings/telegram`：
  - `{ enabled, botTokenSet, botUsername?, proxyUrl?, proxySet, accounts: [{accountId, enabled}], quietHours?: {start, end, timezone}, binding?: {chatId, title, boundAt}, webAppAvailable }`；
  - Bot Token 只写不回显（省略表示保留，空字符串表示清除），AES-GCM 加密保存；代理地址含凭据时同样加密，只回显去掉凭据的 host:port；
  - 更换或清除 Token 时作废现有绑定和待发队列。
- `POST /settings/telegram/test`：调用 `getMe`，返回 `{ ok, botUsername, latencyMs, error? }`。
- `POST /settings/telegram/bind-code`：生成一次性绑定码（10 分钟有效，只存哈希），返回 `{ code, deepLink: "https://t.me/<bot>?start=<code>", expiresAt }`。用户在 Telegram 里对 Bot 发送 `/start <code>` 完成绑定；**只允许私聊绑定**，一个 SMail 只绑一个 chat。
- `DELETE /settings/telegram/binding`：解绑并清空待发队列。Bot 收到 `/stop` 也解绑。
- 所有出站请求走 `internal/netguard`（或经配置的代理）；超时、响应体上限、429 `retry_after` 退避；日志不记录 Token、邮件正文和验证码。

### 2. Bot 工作循环
- 启用且已配置 Token 时，后台用 `getUpdates` 长轮询（只订阅 `message`、`callback_query`）；Token 变化时安全重启循环。
- 只处理**已绑定 chat** 的消息和回调，其余一律忽略（回调也要 `answerCallbackQuery`，避免客户端一直转圈）。

### 3. 新邮件推送
- 订阅新邮件事件：仅收件箱、非垃圾邮件、所属邮箱已启用、不在免打扰时段（免打扰时段内的邮件**不补发**）。
- 持久化待发队列（新增迁移），失败重试、24 小时过期、全局限速（Telegram 单 chat 约 1 条/秒）；进程重启后继续发送。
- 消息使用 HTML parse_mode，所有字段严格转义；摘要 300 字截断。
- 内联键盘：
  - 有验证码：`📋 复制验证码 123456`，使用 `copy_text` 按钮；
  - `🌐 翻译`、`✨ AI 总结`：`callback_data`（≤64 字节，带邮件 id 与签名或可验证引用，防止伪造）；AI 未启用时不出 AI 按钮，翻译未启用引擎时不出翻译按钮；
  - `📬 打开邮件`：`web_app` 按钮，仅当 TMA 可用时出现。

### 4. 回调动作
- 先 `answerCallbackQuery`（显示“正在翻译…”/“正在总结…”），再异步执行，结果以**回复原消息**的方式发出：
  - 翻译：使用 `mailintel` 翻译主题和正文纯文本，目标语言用翻译设置默认值，结果截断到 Telegram 上限（4096 字）并注明截断；
  - AI 总结：使用 `mailintel` 总结，输出摘要和要点；
  - 同一邮件同一动作并发去重；复用 `mailintel` 已有缓存、每日额度与 `ai_busy` 语义，出错时回复中文错误说明。

### 5. TMA 查看邮件
- `POST /telegram/webapp/session`：请求体 `{ initData, messageId }`。
  - 按 Telegram 规范校验 initData（HMAC-SHA256，密钥派生自 Bot Token，`auth_date` 不超过 24 小时），且 `user.id` 必须等于已绑定 chat；
  - 通过后签发**只读、绑定单封邮件、15 分钟有效**的票据。
- `GET /telegram/webapp/messages/{id}?ticket=…`：返回与现有邮件详情相同结构的数据（HTML 走 mailview 同一过滤，默认拦截外部图片，`allowRemoteImages` 同现有语义）；图片代理、附件下载链接用现有签名机制。
- `POST /telegram/webapp/messages/{id}/translate`、`/ai/summary`：凭票据调用，与主站接口等价。
- 票据不能访问其他邮件，也不能调用任何其他接口；不设置登录 Cookie。
- TMA 前端页面路由约定为 `/tma/mail/{id}`（前端另做），需在 CSP 中允许 `https://telegram.org/js/telegram-web-app.js`（仅该页面，或说明全局放开的影响后再决定）。

### 6. 契约与测试
- 新接口与错误码全部写入 `api/openapi.yaml`。
- 单测与契约测试（用本地假 Bot API）至少覆盖：
  - 绑定码一次性、过期、非私聊拒绝、`/stop` 解绑；
  - 非绑定 chat 的消息和回调被忽略且回调被应答；
  - 推送过滤（垃圾邮件、关闭的邮箱、免打扰）；
  - 键盘组合（有无验证码、AI 是否启用、TMA 是否可用），`callback_data` ≤64 字节且伪造被拒；
  - 消息 HTML 转义（主题含 `<b>`、`&` 等）；
  - 429 退避与重启后队列续发；
  - initData 校验：签名错误、过期、用户不符均拒绝；票据跨邮件、过期、篡改均拒绝；
  - Token 更换后旧绑定作废。

## 验收（你这边跑完再报告）
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过（报告 `GO_EXIT=$?`）。
- `test/scripts/contract.sh` 全部通过，并为新接口补齐契约测试。
- 报告内容：新接口清单、新增迁移、Bot 循环与队列设计、安全措施（initData 校验、票据、callback 防伪、转义、出站防护、密钥加密）、前端需要的字段说明（设置页与 TMA 页）。
