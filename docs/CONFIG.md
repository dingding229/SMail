# SMail 后端配置

所有配置均来自环境变量。未设置或为空的可选变量使用下表默认值。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SMAIL_LISTEN` | `:8080` | HTTP 监听地址，格式为 `主机:端口`。 |
| `SMAIL_DATA_DIR` | `/data` | 持久化数据目录，运行用户需要写权限。 |
| `SMAIL_SECRET_KEY` | 自动生成，存入 `/data/secret.key` | 可显式提供 Base64 或 64 字符十六进制的 32 字节密钥。两处同时存在且不同则拒绝启动。已有数据库缺少文件时必须提供原密钥。 |
| `SMAIL_BACKUP_MAX_MIB` | `2048` | 单个备份恢复上传上限（MiB），可设 `1`–`16384`。 |
| `SMAIL_UPDATE_CHECK` | `true` | `false` 强制关闭外网更新检查，设置页不能重新启用；`true` 时由设置页开关决定。 |
| `SMAIL_UPDATE_REPO` | `dingding229/SMail` | GitHub 更新来源，限 `owner/repo` 格式。 |
| `SMAIL_DB_DRIVER` | `sqlite` | `sqlite` 或 `postgres`。PostgreSQL 入口已预留，但当前版本启动时会提示暂未实现。 |
| `SMAIL_DB_DSN` | SQLite：`$SMAIL_DATA_DIR/smail.db` | SQLite 使用本地数据库文件路径（可为绝对或相对路径，不是 URI）。选择 `postgres` 时必填。 |
| `SMAIL_BASE_URL` | `http://localhost:8080` | 浏览器访问的外部 HTTP(S) 源地址，不含子路径、查询参数或凭据。用于决定 Cookie 的 `Secure` 属性，并为 OAuth 回调提供基地址。HTTPS 反向代理部署时应填外部 HTTPS 地址。 |
| `SMAIL_WEB_DIR` | `/app/web` | 前端构建产物目录。不存在或没有 `index.html` 时，无法匹配的非 API 页面显示占位页。 |
| `SMAIL_SESSION_TTL` | `720h` | 固定会话有效期，不随访问续期。使用 Go 时长格式，最短 `1s`。 |
| `SMAIL_LOG_LEVEL` | `info` | `debug`、`info`、`warn` 或 `error`。 |
| `SMAIL_IMAP_TRACE` | `0` | 仅用于排查。设 `1` 并同时设置 `SMAIL_LOG_LEVEL=debug` 记录 IMAP 协议；认证参数、SASL 续行和 literal 内容脱敏，literal 仅记长度，每行最多 300 字符。隐藏 ENVELOPE 和疑似验证码；其他协议行仍可能含邮件地址、文件夹等元数据，请限制日志访问并在排查后关闭。 |
| `SMAIL_TRUSTED_PROXIES` | 空 | 逗号分隔的可信反向代理 CIDR，例如 `192.0.2.7/32,2001:db8::7/128`。仅这些代理能影响登录限流使用的客户端 IP。 |
| `SMAIL_ALLOW_LOOPBACK_MAIL` | `false` | 在隔离测试环境设为 `true`，允许 IMAP/SMTP 拨号到 IPv4/IPv6 环回地址；不放开链路本地地址或云元数据地址。 |
| `SMAIL_SYNC_INITIAL_LIMIT` | `500` | 每个文件夹首次同步或 UIDVALIDITY 重建时，最多拉取最近的 N 封邮件头部；允许 `1`–`100000`。 |
| `SMAIL_IMAP_WORK_CONNECTIONS` | `2` | 每账户同步、正文、原文、附件及写回共用的 IMAP 工作连接上限，可设为 `1` 或 `2`。支持 IDLE 的账户另使用一条专用连接；空闲工作连接 2 分钟后关闭。 |
| `SMAIL_BODY_PREFETCH` | `1` | 后台正文预取开关，设 `0` 只关闭完整正文预取，不影响列表摘要或按需读取。 |
| `SMAIL_SYNC_INTERVAL` | `2m` | 不支持 IMAP IDLE 时的 INBOX 轮询间隔，最短 `1s`。 |
| `SMAIL_ATTACHMENT_CACHE_MIB` | `256` | `$SMAIL_DATA_DIR/attachments/` 的附件 LRU 缓存上限，范围 1–16384 MiB。单附件上限 32 MiB；单文件超过配置容量时可下载但不入缓存。 |
| `SMAIL_UPLOAD_MAX_MIB` | `25` | 单个临时上传附件的大小上限，范围 1–256 MiB。 |
| `SMAIL_SEND_MAX_MIB` | `25` | MIME 编码完成后的邮件大小上限，范围 1–256 MiB；包含头部、附件及 Base64 等编码开销。服务商预设 `maxMessageBytes` 可设置更低的上限。 |
| `SMAIL_SEND_MAX_RECIPIENTS` | `100` | To、Cc、Bcc 去重后的合计上限，范围 1–1000。 |
| `SMAIL_SEND_PER_MINUTE` | `30` | 每个账户滚动一分钟内的 SMTP 提交尝试上限，范围 1–1000。校验不通过不计入；超过限制返回 429 和 `Retry-After`。 |
| `SMAIL_PUSH_SUBJECT` | `mailto:admin@localhost` | Web Push VAPID 联系方式，接受邮箱、`mailto:` 或 HTTPS 联系地址。对外部署请填写真实可联系的地址。 |
| `SMAIL_GMAIL_CLIENT_ID`、`SMAIL_GMAIL_CLIENT_SECRET` | 无 | 可选，必须成对设置；用于 Gmail OAuth 授权。 |
| `SMAIL_OUTLOOK_CLIENT_ID`、`SMAIL_OUTLOOK_CLIENT_SECRET` | 无 | 可选，必须成对设置；用于 Outlook OAuth 授权。 |
| `SMAIL_OUTLOOK_TENANT` | `common` | 可选。支持 `common`（个人及组织账户）、`organizations`（组织账户）、`consumers`（个人账户）或租户 UUID；须与应用注册的账户类型一致。 |

## 部署注意事项

- `SMAIL_SECRET_KEY` 应通过部署环境或密钥管理工具注入，不要放入源码、日志或报告。跨重启沿用同一密钥，并和数据库分别安全备份；当前没有自动轮换功能，直接更换密钥会使既有密文和已签发的 CSRF 令牌失效。
- SQLite 启动时自动执行嵌入迁移，启用 WAL 和外键检查，并等待写锁最多 5 秒。数据库及 WAL 文件应放在可持久化的本地卷中。
- 在可信网络内完成首次设置，再对外开放。首次设置和登录没有可用的会话 CSRF 令牌，只接受 `application/json`，不接受跨站浏览器请求。登录后，受保护接口的非 GET 请求必须发送当前会话的 `X-CSRF-Token`。修改密码或启停 TOTP 会撤销其他会话，保留当前会话；关闭 TOTP 还须提交当前密码。
- 登录限流默认使用 TCP 对端 IP。只有直连对端匹配 `SMAIL_TRUSTED_PROXIES` 时，服务才会从右向左读取 `X-Forwarded-For`，使用第一个不可信 IP；缺失、无法识别或全为可信地址时回退为对端 IP。仅信任实际代理的精确 CIDR，并确保公网入口代理覆盖来访者自带的转发头或正确追加其真实来源地址。
- IMAP/SMTP 允许自建邮局使用私网地址。连接前校验解析出的 IP 并直接拨号，默认禁止环回，始终禁止链路本地地址（含 `169.254.0.0/16`）。连接和登录各有 15 秒预算；建议使用 `tls` 或 `starttls`，`none` 会明文传输认证信息。自建账户的 `skipTlsVerify` 只影响对应账户、对应协议，建议仅在测试环境使用。
- 前端目录只应存放可公开的构建产物。`/assets/` 使用一年不可变缓存，文件名应带内容哈希；`index.html` 和 `sw.js` 不缓存。

## 邮箱同步

- 启用的账户启动后立即同步；INBOX 优先使用 IDLE，每次至多 25 分钟。其他文件夹按设置项 `syncIntervalMinutes` 轮询（默认 5 分钟，范围 1–1440 分钟）。手动同步触发当前账户的全部文件夹；已记录认证失败的账户要重新验证并保存凭据后才恢复后台重试。
- 文件夹计数反映当前本地缓存。首次同步只下载头部和结构，正文、附件元数据、200 字摘要在按需读取后持久化。用于解析正文的单封原始邮件上限为 32 MiB。同步不会提前下载附件字节；正文和附件按下节规则读取。
- 全文索引覆盖主题、往来地址和已缓存的纯文本正文。三字及以上的搜索词使用 FTS5 `trigram`，支持中文子串；一到两字回落为受账户、文件夹等条件约束的字面匹配，短词查询可能较慢。

## 邮件阅读与媒体

- 邮件详情只输出清洗过的 HTML。默认阻挡外链图片；用户允许时，图片通过 SMail 代理。代理最多跟随三次重定向，每次重新校验并固定公网 IP，不转发 Cookie 或 Referer。上游 10 秒超时、10 MiB 上限；SVG 不经代理，附件 SVG 仅可下载，不以内联方式返回。
- CID 和外链媒体 URL 默认在签发 24 小时后过期，签名使用从 `SMAIL_SECRET_KEY` 独立派生的密钥。有效签名可供 sandbox iframe 无 Cookie 加载；无签名的附件需要登录，图片代理始终要求有效签名。不要把签名媒体 URL 复制到日志或向不受信任的第三方分享。
- 附件按需从 IMAP 读取并缓存，删除本地邮件或账户时清理对应文件。不要直接用静态文件服务暴露 `attachments/`。EML 原文从 IMAP 流式读取，不进缓存。

## 发信、上传与草稿

- 上传文件位于 `$SMAIL_DATA_DIR/uploads/`，上传后 24 小时失效，服务启动时及每 15 分钟清理。此目录也短暂存放待提交的 MIME 文件，不应由静态文件服务提供。
- 上传图片可在 HTML 中用 `cid:<uploadId>` 引用；转发内联附件可继续用其原始 CID，或用 `cid:<attachmentId>` 引用。仅实际被引用的内联图片放入 `multipart/related`。显式提供的 `text` 优先；仅提供 HTML 时生成含链接、列表和分层引用的纯文本。
- SMTP 确认接收后接口返回 `202` 及 Message-ID；已发送归档、旧草稿删除或回复标记失败时，可额外返回 `warning`。此时邮件已经发出，不应只因警告而重发。密送地址只进入 SMTP envelope；草稿的密送地址保存在本机数据库，不写入远端 MIME。

## 实时事件、通知与设置

- SSE 使用同源会话 Cookie，`/api/v1/events` 不适用普通请求写入期限。服务发送 25 秒心跳，每个会话最多五条连接；第六条会替换最早的连接。反向代理应关闭该路径的缓冲，读超时应大于 25 秒。
- 服务在内存中保留最近 1000 条事件。重连时发送 `Last-Event-ID` 可补收遗漏；历史不可用时收到 `reset`，客户端应重新拉取当前列表和计数。服务重启不保留事件历史。
- VAPID 密钥首次启动后以 `SMAIL_SECRET_KEY` 加密存入数据库。新邮件推送只覆盖 INBOX 增量，不推首次同步、UIDVALIDITY 回填或本地移入的邮件；同一账户按 30 秒合并。推送端点只允许公网 HTTPS，不跟随重定向，404/410 自动移除订阅，429/5xx 最多再试三次。
- `/settings` 接受局部更新。`pageSize` 范围 1–200，`syncIntervalMinutes` 范围 1–1440，修改同步间隔会立即唤醒 worker 并重算轮询。`markReadOnOpen` 提供给客户端：GET 详情依旧无副作用，标为已读须由客户端发 PATCH。

## 开发验证

按 [协作约定](CONVENTIONS.md) 在测试服务器执行 Go 命令，例如：`scripts/remote.sh go 'go build ./... && make lint test'`。

Dovecot/Postfix 测试邮局就绪后，可让临时 Go 容器加入 `smail-test-net`，不发布任何宿主机端口：

```sh
scripts/remote.sh sh 'docker run --rm --name "smail-test-t11-go-$$" \
  --network smail-test-net -v "$PWD:/src:ro" -w /src \
  -v smail-gomod:/go/pkg/mod -v smail-gocache:/root/.cache/go-build \
  -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false \
  -e SMAIL_MAIL_INTEGRATION_HOST=mail.smail.test \
  golang:1.27.5-bookworm go test -tags=integration -run "^TestMailIntegration$" -count=1 -v ./internal/account'
```

同步集成测试使用同一网络和容器配置，把末行测试命令改为：

```sh
go test -tags=integration -run '^TestIMAPSyncIntegration$' -count=1 -v ./internal/sync
```

共享样例应已由测试会话导入。测试保留全部 12 封样例，只移动、标记或清理本次投递的邮件。

邮件 API 的集成测试需要独立的两封邮件。先执行两次 `test/scripts/mail-helper.sh send`，把输出的两个标记以空格拼接填入临时容器的 `SMAIL_T13_MARKERS`，并保留 `SMAIL_MAIL_INTEGRATION_HOST=mail.smail.test` 与 `smail-test-net`。在该容器运行：

```sh
go test -tags=integration -run '^TestMailAPIIntegration$' -count=1 -v ./internal/api
```

如果投递脚本提示 SMTP 已提交但未确认，可按提示中的唯一标记在测试邮局用 Message-ID 查询；只有确认是本次投递且已经入箱，才将该标记用于测试。测试只对这两封标记邮件做远端写回，并在结束时清理。另执行 `test/scripts/contract.sh` 可运行既有黑盒契约测试。

发信和草稿集成测试复用上述 `smail-test-net` 容器配置及 `SMAIL_MAIL_INTEGRATION_HOST=mail.smail.test`，无需预投递标记邮件：

```sh
go test -tags=integration -run '^TestComposeIntegration$' -count=1 -v ./internal/api
```

测试创建独立标记的邮件与临时文件夹，并在退出时清理；不会改动 Alice/Bob 各自的 12 封共享样例。

实时事件集成测试同样在 `smail-test-net`、`SMAIL_MAIL_INTEGRATION_HOST=mail.smail.test` 下运行，不用预投递邮件：

```sh
go test -tags=integration -run '^TestSSEMailIntegration$' -count=1 -v ./internal/api
```

## 容器部署

镜像默认以 UID/GID `65532:65532` 运行；使用绑定目录时需预先授予写权限。启动会实际写入并清理一个临时文件验证数据目录权限。完整步骤、反向代理、备份和升级见 [部署文档](DEPLOY.md)。

地址补全从同步邮件的 From/To/Cc 和成功发出的邮件增量构建索引。首次升级会回填已缓存的邮件头；结果排除所有已配置的本机账户地址，优先最近往来，同时间按往来频次（Sent 收件人有额外权重）排序。删除账户会清理该账户提供的索引记录。

`/send`、`/drafts` 的 `inlineImages` 支持可嗅探的非 SVG 图片上传。正文用 `cid:<contentId>` 引用；未引用的有效上传保存为普通附件。草稿详情通过 `attachments[].id` / `contentId` 对应已签名的图片 URL；回传同一草稿的 HTML 时会还原 CID，不把临时 URL 发给收件人。阅读器的内联 `style` 和带作用域的 `<style>` 共用属性和值白名单，每封邮件最多处理 64 KiB 样式。CSS 中的 `url()` 一律丢弃；HTML 图片仍走现有签名代理规则。


### 资源和性能诊断

SQLite 使用 WAL、`busy_timeout=5000`、`synchronous=NORMAL` 和单连接池（1 个打开、最多 1 个空闲）。同步按 100 个邮件头一批写入，API 与同步写入在连接池中排队，避免进程内争抢 SQLite 写锁。自动 checkpoint 阈值为 1000 页，同时每分钟尝试 PASSIVE checkpoint。WAL 在可重用时按 8 MiB 的 `journal_size_limit` 裁剪；这不是磁盘硬配额，单笔大事务或长期持有读快照的外部进程可能暂时使 WAL 变大。应对数据库、WAL 和附件目录留出磁盘余量。

远程性能测试自建 3 个各有 20,000 封合成邮件的内存 IMAP 文件夹，不连接共享邮局；内存 IMAP 子进程排除在后端 RSS 统计之外：

```sh
scripts/remote.sh go 'go test -tags=performance -run "^TestLargeMailboxPerformance$" -v -count=1 -timeout=9m ./internal/api'
scripts/remote.sh go 'go test -run "^TestMessageQueryPlans$" -v ./internal/store/sqlite'
```

OAuth 客户端可由已登录管理员通过设置保存。某服务商的环境变量配置始终优先并只读，另一服务商仍可在线配置。保存立即生效；Client Secret 加密保存且不会返回，编辑时留空表示沿用已有 Secret。删除客户端配置不会删除已授权邮箱；当它需要刷新令牌时，会提示配置客户端并重新授权。

### 阅读设置与验证码

| 设置 | 默认值 | 行为 |
|---|---|---|
| `listDensity` | `comfortable` | 列表密度，可改为 `compact`。 |
| `showSnippet` | `true` | 控制前端是否显示列表摘要；关闭不影响后台预取或搜索。 |
| `otpExtraction` | `true` | 在收件箱和垃圾邮件中从主题、纯文本和 HTML 转出的正文前缀提取验证码。关闭后不再提取，API 和 SSE 的 `otp` 字段为 `null`，最新验证码接口返回 `204`。 |
| `otpInNotifications` | `true` | 允许向 Web Push 正文及 `data.otp` 发送尚未过期的验证码；锁屏上可能被他人看到。关闭时正文为普通通知，并遮盖通知元数据中的疑似验证码。 |

后台优先提交邮件头，再按文件夹分批补摘要：取列表前 200 封与最近 30 天收到的邮件的并集，每批至多 50 封。只用 `BODY.PEEK` 拉取第一段合适的纯文本（无纯文本则取 HTML）的前 4 KiB，不改变已读状态；已缓存正文直接复用。升级前已归档邮件缺少服务器收信时间时用邮件日期回填。已处理的摘要不会仅因重新开启验证码提取而全部重扫；后续同步或新增的按需正文读取仍会提取。

验证码过期后仍保留在列表、详情和摘要更新中。界面使用 `otp.expiresAt` 判断是否置灰；`GET /messages/otp/latest` 只返回收件箱中尚未过期的最新验证码，无结果时返回 `204`。`otp.confidence` 为 0–1，v2 的最低接受值为 0.56；还未回填的历史值为 0。升级后仅扫描收件箱和垃圾邮件最近 30 天的本地数据：优先完整缓存正文，否则用现有摘要。不重新下载邮件。提取开关关闭时回填延后，完成后标记版本。

共享测试邮局验证沿用上面的 Go 容器命令，执行 `go test -tags=integration -run '^TestOTPPreviewIntegration$' -count=1 -v ./internal/api`。测试仅投递并清理自己的三封邮件；过期断言通过测试时钟推进，不修改共享服务器时间。

### 首次打开邮件与后台正文预取

按收信时间取收件箱最新 50 封，只预取已补摘要的邮件，跳过超过 7 天、超过 2 MiB 或正文已缓存的邮件。后台每次用 `BODY.PEEK[]` 批量读取最多 10 封；解析后写入正文和附件元数据，不额外保存附件内容。已预取完成的邮件首次打开直接读缓存；邮件未预取或超出范围时仍按需拉取。

正文读取不等待账户写锁。IMAP 工作槽按前台请求、主同步、摘要、正文预取的顺序分配；槽位全部占用时，较高优先级可中止较低优先级的后台连接。读正文时复用已登录连接，但每次仍校验远端文件夹的 UIDVALIDITY。前台写回不会被这些任务中止。

设置 `SMAIL_LOG_LEVEL=debug` 即可看到「邮件正文拉取分段耗时」，不必开启 IMAP 协议追踪。`gate_used=false` 表示绕过账户写锁；`slot_wait` 是工作槽排队，`pool_lookup` 是池内查找，`connection` 区分新建和复用，另有 `connect_login`、`select`、`fetch`、`decode`、`save`。日志不含邮件内容、地址或凭据。用合成邮件复现：

```sh
scripts/remote.sh go 'go test -count=1 -v -run "^(TestBodyPhaseTimingsColdAndReused|TestForegroundBodyPreemptsBackground|TestFirstMessageGETUsesPrefetchedBody)$" ./internal/sync ./internal/api'
```


### 邮件翻译和 AI

功能默认关闭。管理员启用后，只有主动调用对应接口才会将邮件内容发送给所选引擎；后台预取和验证码回填不会触发外发。公网免费翻译接口依赖上游网页协议及配额，有可能限流或改变，SMail 不会静默切换到其他引擎。MyMemory 需要明确源语言，SMail 在本机估算，结果可能有误；配置邮箱后会随请求发送给该引擎。

- **翻译设置**：`GET/PUT /api/v1/settings/translation`。可选引擎 `google`、`bing`、`mymemory`、`deepl`、`ai`；有启用项时默认引擎必须在启用列表中。`deeplTier` 为 `free` 或 `pro`。默认上限为每次 20,000 字符、每日 200,000 字符（UTC 日界线）；默认上游超时 30 秒。未命中缓存的翻译先预留额度；上游报错不退还已预留额度。`defaultTargetLang: "auto"` 跟随界面语言。
- **AI 设置**：`GET/PUT /api/v1/settings/ai`。支持 OpenAI 兼容 API，`baseUrl` 可填 `/v1` 或完整 `/chat/completions`；接口回显规范化后的完整地址。默认只允许 HTTPS 公网；`allowPrivateNetwork` 应仅为可信自建服务打开，HTTP 只允许在受控私网内使用。云元数据地址和跳转始终禁止。默认超时 30 秒；`POST /api/v1/settings/ai/test` 可在正式启用前探测，不发送邮件。连接失败通过 HTTP 200 的 `ok: false` 和 `error.code` 返回；已有 AI 请求时返回 `429 ai_busy`。
- **密钥**：两个设置的 `PUT` 均只更新提交的字段。`deeplKey` / `apiKey` 只写，省略保留，显式空字符串清除。使用服务端 AES-GCM 加密，响应只含 `deeplKeySet` / `apiKeySet` 状态。
- **结果**：邮件接口返回 `cached` 和 `truncated`。翻译达到预算时可能保留未翻译原文；极大 HTML 只处理安全前缀。摘要与提取支持 `refresh: true`；AI 翻译、探测、摘要、提取共用单并发限制。翻译 HTML 在每次返回前按当前邮件过滤和图片策略重建；AI 摘要、要点和提取项按纯文本渲染。
- **缓存**：按邮件、操作、引擎、语言与输入哈希区分；配置变化影响结果时也参与缓存键。最多 128 条、每条最多 512 KiB，较大的结果不落缓存，邮件删除时级联清理。缓存命中不消耗翻译额度。新接口和错误码详见 `api/openapi.yaml`。

### Telegram 通知与小程序

默认关闭。在设置页填入 Bot Token、启用并测试连通性，再生成绑定码；在 Telegram 私聊里打开返回的 `deepLink`，向 Bot 发送 `/start <code>`。绑定码只可用一次，10 分钟有效。页面可轮询 `GET /api/v1/settings/telegram` 检查 `binding`。单实例只绑定一个私聊；设置页解绑或向 Bot 发送 `/stop` 会撤销票据和旧按钮，并清空待发邮件。更换或清除 Token 同样撤销绑定。不要让其他实例或 webhook 使用同一个 Bot Token，否则 Telegram 可能拒绝长轮询。

- `botToken`、`proxyUrl` 只在需要修改时提交；省略保留，空字符串清除。`proxyUrl` 可填完整 `http://` 或 `socks5://` 地址（可含认证），不填走直连。响应只返回 `botTokenSet`、`proxySet` 和脱敏后的 `host:port`；不要将脱敏值原样提交。仅配置可信代理；目标固定为 Telegram，代理地址仍走 `netguard`，Telegram HTTPS 证书仍由 SMail 校验。
- `accounts` 是逐邮箱推送设置，新邮箱默认开启；`quietHours` 支持 IANA 时区及跨午夜，传 `null` 清除。仅推送实际新增的收件箱邮件，不补发历史导入邮件、垃圾邮件或免打扰期间的新邮件。已入队的通知遇到免打扰会等待结束，超过 24 小时淘汰。
- 启用后会将发件人、主题、约 300 字摘要和未过期验证码（如果已识别且启用提取）发送给已绑定 Telegram 私聊。队列只持久化邮件引用，失败时重试，重启继续；全局约每秒发送一条，并遵循 Telegram 的 `retry_after`。如果上游已接受消息但网络在确认前断开，重试可能造成重复，Telegram 端无发送幂等键。
- `webAppAvailable` 表示 `SMAIL_BASE_URL` 是否已配置为 HTTPS，而非是否已绑定。`/tma/mail/{id}` 仅在 HTTPS 下收到 Bot 按钮；只有该页面可加载 Telegram 的官方 Web App 脚本，并允许 Telegram Web 嵌入。其他页面保持原 CSP。
- TMA 前端将未经修改的 `Telegram.WebApp.initData` 和路径里的 `messageId` 发送到 `POST /api/v1/telegram/webapp/session`。返回 `ticket`、`expiresAt`，票据有效 15 分钟，只用于同一个 `messageId` 的详情、翻译和 AI 总结；不应存入本地持久存储、日志或分析事件。TMA 不使用主站登录 Cookie，也不会更改邮件已读状态。
- TMA 详情默认拦截外部图片，可按次显式传 `allowRemoteImages=true`。附件直接使用返回的短时 `downloadUrl` 或 `inlineUrl`，不拼接主站下载路由、不自行附加票据。票据过期或解绑时用 `telegram_ticket_invalid` 提示重新开启或校验。设置、错误码和 TMA 请求契约见 `api/openapi.yaml`。


### 单用户注册、找回与备份

`/setup` 只允许一次安装，安装 Key 在数据卷和启动日志中提供。老实例自动迁移为用户名 `admin`，找回邮箱为空；资料设置需要当前密码。密码找回选择启用且有凭据的系统通知发信账户，未指定时按账户顺序尝试；找回邮箱和账户均可在资料页修改。验证码仅存带服务密钥的校验摘要，10 分钟有效，最多尝试 5 次。找回和本地重置保留 TOTP，并使旧会话失效。

备份格式 `SMAILBK1` 使用 scrypt 派生口令私钥；仅存随机盐及 X25519 公钥，定时任务无需保存口令或解密密钥。每份文件使用新的临时公钥及随机 nonce 前缀，经 HKDF 派生 AES-256-GCM 密钥，按 1 MiB 分块鉴别并设置认证结束块。应用备份保留 SQLite 邮件数据、账户、凭据及持久设置；不包含附件文件缓存、临时上传、语言结果缓存、旧会话、待确认验证码及 Telegram 待发/按钮引用。恢复上传字段顺序为 `currentPassword`、`passphrase`（两者可互换）、`file`；下载和备份列表也必须提供 `X-CSRF-Token`。若当前实例尚未设备份口令，恢复前保护备份使用本次上传口令。

更新检查仅在登录后访问 `/about/update` 时联网。成功结果缓存 6 小时，设置关闭后即不再访问外网。镜像构建把根目录 CHANGELOG 嵌入二进制；`/about` 返回结构化纯文本，发布镜像同时提供完整提交号、UTC 构建时间。
