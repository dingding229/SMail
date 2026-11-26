# T-17 验证码提取、列表摘要预取、阅读设置项（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。不改：`api/openapi.yaml`、`test/`、`web/`。

## 背景
- T-16 已审查并提交（be74c4b），冒烟实例已更新。
- 用户确认了新需求：列表改版（默认“舒适”三行，含摘要）、设置拆分模块、**验证码提取**。前端由 agy 在 T-36 并行开发。
- 契约已更新（契约先行）：
  - `MessageSummary.otp`，类型为 `Otp | null`；新增 `Otp` schema；
  - `GET /messages/otp/latest`；
  - `Settings` 新增 `listDensity`、`showSnippet`、`otpExtraction`、`otpInNotifications`；
  - SSE `message.updated` 增加可选字段 `snippet` 和 `otp`。
- 冒烟测试发现，真实邮箱的列表几乎没有摘要：只有拉过正文的邮件才有 snippet，所以“舒适”模式下第三行是空的。
- **不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷**。

## 要做的事

### 1. 列表摘要预取
- 同步新邮件时，为最近的邮件补取摘要：每个文件夹最新的 200 封，以及 30 天内收到的邮件，两者取并集。
- 拉取方式：
  - 先用 BODYSTRUCTURE 找到第一个 `text/plain` 部分；没有的话找 `text/html`，取到后去掉标签。
  - 用 `BODY.PEEK[<part>]<0.4096>` 只拉前 4KB。**必须用 PEEK，不能改变已读状态。**
  - 按部分的 Content-Transfer-Encoding 和 charset 解码，复用现有的字符集别名和 GB18030 兜底。
  - 生成最多 200 字的单行纯文本。
- 时机和限流：
  - 在后台进行，不能阻塞同步主流程；
  - 复用每个账户的连接上限（2 条工作连接），按批处理（例如每次 50 封）；
  - 首次同步大邮箱时，要排在首屏列表数据之后。
- 补取完成后：写入 snippet，更新 FTS，通过 SSE 发送 `message.updated {id, snippet, otp?}`。
- 已拉过正文的邮件，直接用正文生成摘要，不重复拉取。

### 2. 验证码提取
- 新增 `internal/otp` 包，提供纯函数 `Extract(subject, text string, received time.Time) (*Otp, bool)`，做成表驱动，方便测试。
- 识别范围：只看主题和正文前 4KB；只处理角色为 inbox 和 spam 的文件夹。
- 关键词（不区分大小写），需要在验证码前后 60 个字符以内出现：
  - 中文：验证码、校验码、动态码、动态密码、确认码、安全码、登录码、认证码
  - 英文：verification code、security code、one-time、OTP、passcode、login code、sign-in code、confirmation code、your code、PIN
- 验证码格式：
  - 4 到 8 位纯数字；
  - 或 6 到 8 位大写字母加数字，且至少含 1 个数字；
  - 允许带一个 `-` 分组（例如 `482-913`、`G-482913`），展示时保持原样，复制时由前端处理。
- 必须排除，并写进测试：
  - 年份：`2026`，或者紧邻年、月、日的数字；
  - 手机号（11 位）、金额（`¥`、`$`、`元`、小数点、千分位）、时间（`12:30`）、日期（`2026-11-26`）；
  - 订单号或单号（附近有订单、单号、order、invoice、tracking 等词）、邮编、URL 里的数字、邮箱地址里的数字。
  - 有多个候选时，取离关键词最近的一个；无法确定时宁可不识别。
- 有效期：
  - 正文写了“N 分钟内有效”、“valid for N minutes”、“expires in N minutes”时，按 N 分钟计算（上限 60）；
  - 否则为收信时间加 10 分钟。
- 存储：新建迁移，在 messages 表加 `otp_code` 和 `otp_expires_at` 两列，并建索引，供“最新验证码”查询使用。识别发生在两个时机：摘要预取完成时，以及正文拉取完成时。
- `otpExtraction=false` 时：
  - 不再计算验证码；
  - API 返回的 otp 一律为 null（已存储的数据保留即可，也可以清空，自己决定）；
  - `/messages/otp/latest` 返回 204。
- 隐私：验证码**不能**写进日志；在日志脱敏单测里加入一个验证码值。验证码不写进 FTS 的额外字段，正文本身照常建索引即可。

### 3. `GET /messages/otp/latest`
- 返回所有账户收件箱中 `otp_expires_at > now` 且最新的一条，没有就返回 204。查询要走索引。

### 4. 推送通知
- `otpInNotifications=true`，并且新邮件带验证码时，Web Push 的 payload 正文改为“验证码 482913 · 发件人名”，附带 `data.otp`，前端 SW 可能会用。
- 设置为 false 时只发送常规通知，**payload 里不能带验证码**。

### 5. 设置项
- `listDensity`、`showSnippet`、`otpExtraction`、`otpInNotifications` 要按契约读写、设默认值并校验取值。现有的设置迁移和默认值逻辑要兼容旧数据。

## 验收
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- `internal/otp` 的测试向量至少 40 条，正例和反例各占一半左右，覆盖中英文、QQ/腾讯云、Google（`G-123456`）、Microsoft、Apple、GitHub、银行类等常见格式。报告中列出这些向量的摘要。
- 在共享测试邮局上做集成测试：
  - 给 alice 投递 3 封邮件：一封中文验证码、一封英文验证码、一封含订单号但没有验证码；
  - 同步后，断言 snippet 不为空、otp 识别正确、`/messages/otp/latest` 返回中文那封（时间最新）；
  - 验证码过期后返回 204；
  - 结束后清理，alice 和 bob 的 INBOX 都恢复为 12 封。
- 预取不能改变已读状态：测试结束后，断言测试邮件在服务器端仍然没有 `\Seen` 标记。
- `test/scripts/contract.sh` 运行后不出现新的失败。新接口和新字段由测试会话补契约用例，请在报告中列出来。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
