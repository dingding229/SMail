# T-16 真实邮箱兼容修复、内联样式白名单、OAuth 客户端在线配置（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`third_party/`（如需）、`docs/CONFIG.md`、`docs/DEPLOY.md`。不改：`api/openapi.yaml`、`test/`、`web/`。

## 背景
- 用户在测试服务器上用真实 QQ 和 Gmail 账户做冒烟测试（实例 `smail-smoke`，127.0.0.1:25030，数据卷 `smail-smoke-data`）。**不要碰这个容器和数据卷**，验证用你自己的容器和共享测试邮局。
- 我已在 `internal/api/messages.go` 的 `mailError` 里加了 5xx 时记录 `upstreamCause`（未提交，请保留并在此基础上改）。
- 契约已更新：新增 `GET /oauth/clients`、`PUT/DELETE /oauth/clients/{provider}`，以及 `OAuthClient`、`OAuthClientInput` 两个 schema。

## 要做的事

### 1. 【P1】标记已读/星标失败：IMAP FETCH 响应解析错误
- 现象：真实账户上 `PATCH /messages/{id}` 全部返回 502，日志 cause 为：
  `in response-data: imapwire: expected msg-att name, got ")"`
  同步偶尔报“邮箱同步暂时失败”，没有记录原因。
- 分析：`internal/sync/writeback.go` 的 `ensureUID` 发送 `UID FETCH n (UID)`，随后 `UID STORE n +FLAGS.SILENT`。go-imap v2 的解析器不接受 msg-att 列表里多余的空格或空列表，例如 `* 1 FETCH (UID 5 )`、`* 1 FETCH ()`。QQ 邮局已知会返回这种格式，Gmail 也有可能（用户在两个账户上都点过）。
- 要求：
  1. **先定位**。加一个协议追踪开关 `SMAIL_IMAP_TRACE=1`，默认关闭。开启后用 Debug 级别记录 IMAP 交互，并且：
     - `LOGIN`、`AUTHENTICATE` 的参数，以及 XOAUTH2 的续行，一律替换为 `[REDACTED]`；
     - 所有 literal 内容（`{n}` 之后的字节）只记录长度，不记录内容；
     - 每行截断到 300 字符。
     写单测证明密码、token 和邮件正文不会出现在追踪日志里。在 `docs/CONFIG.md` 里注明它只用于排查，会记录邮件地址和主题。
  2. **修复，并做成通用的容错**，不要只针对某一条命令。
     - 首选：在协议读取层做规范化，删除 msg-att 列表中 `)` 前多余的空格，接受空列表。这一层必须能正确跳过 literal，不能改动 literal 内部的字节。
     - 如果只能改 go-imap 本身：放进 `third_party/`，用 `replace` 引用，补丁越小越好，并在 `third_party/README` 说明上游版本和改了什么。
     - `ensureUID` 改用 `UID SEARCH UID n` 判断邮件是否存在，可以作为额外的保险，但不能替代上面的容错。
  3. 用内存或伪造的 IMAP 服务器写测试，重放下面几种响应：带尾随空格、空列表、在 SILENT STORE 后主动推送 FETCH。同步、标记、移动、删除、拉取正文都要覆盖。
- 同步失败的 WARN 日志加上原因，复用 `upstreamCause` 的分类和截断规则。上游失败日志里加上 `provider`（服务商 ID，例如 qq、gmail），不要记录邮箱地址。

### 2. 【P1】邮件排版错乱：内联 style 白名单过窄
- 现象：一封 Google 安全提醒邮件里，“查看活动”按钮叠在正文文字上，链接文字也和上一行重叠。
- 原因：`internal/mailview/html.go` 中 `safeStyles` 只允许 `padding`、`margin` 这两个简写属性，没有 `padding-top`、`display`、`border-radius`、`min-width` 等。`display:inline-block` 被删后，带上下 padding 的 `<a>` 变成 inline 元素，和相邻的行重叠；`padding-top: 32px` 被删后，间距也没了。`css.go` 里 `<style>` 的白名单反而更宽。
- 要求：
  - 把内联 style 和 `<style>` 的白名单统一成一份，并且每个属性都校验取值，例如：
    - `display` 只允许 `block|inline|inline-block|table|table-row|table-cell|none|flex|inline-flex|list-item`；
    - 长度只接受数字加单位，以及百分比和 `auto`；
    - 禁止 `url()`、`expression`、`var()` 和 `!important` 注入。
  - 至少加入以下属性：
    - 盒模型：`padding-*`、`margin-*`、`display`、`min-width`、`min-height`、`max-height`、`box-sizing`；
    - 边框：`border-radius`、`border-top|right|bottom|left` 及其 `-color|-width|-style`；
    - 文字：`letter-spacing`、`word-spacing`、`text-transform`、`text-indent`、`word-break`、`overflow-wrap`、`direction`；
    - 表格：`border-collapse`、`border-spacing`、`table-layout`；
    - 列表：`list-style-type`；
    - 背景：`background` 只允许纯色值，否则丢弃。
  - 继续禁止：`position`、`z-index`、`float`、`transform`、`filter`、`behavior`、`-moz-binding`，以及所有带 `url()` 的值。`opacity` 禁止，防止隐藏文字类钓鱼。
  - 补充测试：
    - 用 `test/seed/` 风格自建一封类似 Google 安全提醒的邮件，断言按钮容器保留 `padding-top`、`<a>` 保留 `display:inline-block` 和 `padding`；
    - 已有的 XSS 和 CSS 注入测试向量全部保持通过。
  - 处理 `bgcolor`、`width`、`height`、`align`、`valign`、`cellpadding`、`cellspacing` 这些表格属性时：如果当前允许，就保持不变；如果当前不允许，在报告里说明。

### 3. 【P2】OAuth 客户端在线配置（契约已定，见 `/oauth/clients`）
- 用户反馈：添加 Outlook 时提示“管理员尚未配置 Microsoft OAuth”，但界面上没有地方可以配置。
- 实现要求：
  - 存储：Client ID 用明文，Client Secret 用现有的 AES-GCM 方式加密后保存。可以存在 settings 表，也可以新建迁移，自己决定。
  - 环境变量优先：某个服务商在环境变量里配置了，`source=env`，PUT 和 DELETE 都返回 409。
  - 保存后立即生效：`oauth.Service` 改为可以热更新服务商（加锁，或者用原子替换）。已经在进行中的授权流程不受影响。`GET /oauth/config` 读到的结果要随之变化。
  - PUT：
    - `clientSecret` 留空表示保留原值；首次保存时缺少 Secret 返回 400。
    - `tenant` 只对 outlook 有效，校验规则和 `SMAIL_OUTLOOK_TENANT` 相同。
    - 走 CSRF 校验和同源检查（跨站请求返回 403）。
  - `redirectUri` 由 `SMAIL_BASE_URL` 推导，和 `Start` 实际使用的值保持一致。
  - DELETE：删除配置，但已授权的账户保留，等到刷新令牌失败时进入 `auth_error`。
  - 日志和响应里永远不出现 Secret；在日志脱敏单测里加上这个值。
- 文档：`docs/DEPLOY.md` 增加“配置 Outlook / Gmail OAuth”一节。
  - Microsoft Entra 应用注册步骤：
    - 平台选 Web；
    - 支持的账户类型选“任何组织目录中的账户和个人 Microsoft 账户”；
    - 回调地址填 `<SMAIL_BASE_URL>/api/v1/oauth/outlook/callback`；
    - 添加 API 权限 `IMAP.AccessAsUser.All`、`SMTP.Send`、`offline_access`、`openid`、`email`；
    - 创建客户端密码。
  - Google Cloud 的对应步骤。
  - 说明：`http://localhost` 回调可以在两家使用，便于通过 SSH 隧道测试；其他主机名必须使用 https。

## 验收
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 所有集成测试在共享测试邮局上全部通过；结束后 alice 和 bob 的 INBOX 都是 12 封，Sent 和 Drafts 为空。
- `test/scripts/contract.sh` 运行后不出现新的失败。新接口如果没有契约测试，在报告中列出来，由测试会话补。
- 在报告中贴出：伪造服务器重放 QQ 风格响应的测试输出；Google 风格邮件净化前后的关键片段对比。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
