# SMail 后端配置

所有配置均来自环境变量。未设置或为空的可选变量使用下表默认值。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SMAIL_LISTEN` | `:8080` | HTTP 监听地址，格式为 `主机:端口`。 |
| `SMAIL_DATA_DIR` | `/data` | 持久化数据目录，运行用户需要写权限。 |
| `SMAIL_SECRET_KEY` | 无，必填 | 32 字节密钥，以 Base64 或 64 位十六进制字符串提供。用 `openssl rand -hex 32` 生成。 |
| `SMAIL_DB_DRIVER` | `sqlite` | `sqlite` 或 `postgres`。PostgreSQL 入口已预留，但当前版本启动时会提示暂未实现。 |
| `SMAIL_DB_DSN` | SQLite：`$SMAIL_DATA_DIR/smail.db` | SQLite 使用本地数据库文件路径（可为绝对或相对路径，不是 URI）。选择 `postgres` 时必填。 |
| `SMAIL_BASE_URL` | `http://localhost:8080` | 浏览器访问的外部 HTTP(S) 源地址，不含子路径、查询参数或凭据。用于决定 Cookie 的 `Secure` 属性，并为后续 OAuth 回调提供基地址。HTTPS 反向代理部署时应填外部 HTTPS 地址。 |
| `SMAIL_WEB_DIR` | `/app/web` | 前端构建产物目录。不存在或没有 `index.html` 时，无法匹配的非 API 页面显示占位页。 |
| `SMAIL_SESSION_TTL` | `720h` | 固定会话有效期，不随访问续期。使用 Go 时长格式，最短 `1s`。 |
| `SMAIL_LOG_LEVEL` | `info` | `debug`、`info`、`warn` 或 `error`。 |
| `SMAIL_TRUSTED_PROXIES` | 空 | 逗号分隔的可信反向代理 CIDR，例如 `192.0.2.7/32,2001:db8::7/128`。仅这些代理能影响登录限流使用的客户端 IP。 |
| `SMAIL_ALLOW_LOOPBACK_MAIL` | `false` | 在隔离测试环境设为 `true`，允许 IMAP/SMTP 拨号到 IPv4/IPv6 环回地址；不放开链路本地地址或云元数据地址。 |
| `SMAIL_SYNC_INITIAL_LIMIT` | `500` | 每个文件夹首次同步或 UIDVALIDITY 重建时，最多拉取最近的 N 封邮件头部；允许 `1`–`100000`。 |
| `SMAIL_SYNC_INTERVAL` | `2m` | 不支持 IMAP IDLE 时的 INBOX 轮询间隔，最短 `1s`。 |
| `SMAIL_GMAIL_CLIENT_ID`、`SMAIL_GMAIL_CLIENT_SECRET` | 无 | 可选，必须成对设置；本任务不实现 OAuth 流程。 |
| `SMAIL_OUTLOOK_CLIENT_ID`、`SMAIL_OUTLOOK_CLIENT_SECRET` | 无 | 可选，必须成对设置；本任务不实现 OAuth 流程。 |

## 部署注意事项

- `SMAIL_SECRET_KEY` 应通过部署环境或密钥管理工具注入，不要放入源码、日志或报告。跨重启沿用同一密钥，并和数据库分别安全备份；当前没有自动轮换功能，直接更换密钥会使既有密文和已签发的 CSRF 令牌失效。
- SQLite 启动时自动执行嵌入迁移，启用 WAL 和外键检查，并等待写锁最多 5 秒。数据库及 WAL 文件应放在可持久化的本地卷中。
- 在可信网络内完成首次设置，再对外开放。首次设置和登录没有可用的会话 CSRF 令牌，只接受 `application/json`，不接受跨站浏览器请求。登录后，受保护接口的非 GET 请求必须发送当前会话的 `X-CSRF-Token`。修改密码或启停 TOTP 会撤销其他会话，保留当前会话；关闭 TOTP 还须提交当前密码。
- 登录限流默认使用 TCP 对端 IP。只有直连对端匹配 `SMAIL_TRUSTED_PROXIES` 时，服务才会从右向左读取 `X-Forwarded-For`，使用第一个不可信 IP；缺失、无法识别或全为可信地址时回退为对端 IP。仅信任实际代理的精确 CIDR，并确保公网入口代理覆盖来访者自带的转发头或正确追加其真实来源地址。
- IMAP/SMTP 允许自建邮局使用私网地址。连接前校验解析出的 IP 并直接拨号，默认禁止环回，始终禁止链路本地地址（含 `169.254.0.0/16`）。连接和登录各有 15 秒预算；建议使用 `tls` 或 `starttls`，`none` 会明文传输认证信息。自建账户的 `skipTlsVerify` 只影响对应账户、对应协议，建议仅在测试环境使用。
- 前端目录只应存放可公开的构建产物。`/assets/` 使用一年不可变缓存，文件名应带内容哈希；`index.html` 和 `sw.js` 不缓存。

## 邮箱同步

- 启用的账户启动后立即同步；INBOX 优先使用 IDLE，每次至多 25 分钟。其他文件夹按设置项 `syncIntervalMinutes` 轮询（默认 5 分钟，范围 1–1440 分钟）。手动同步触发当前账户的全部文件夹；已记录认证失败的账户要重新验证并保存凭据后才恢复后台重试。
- 文件夹计数反映当前本地缓存。首次同步只下载头部和结构，正文、附件元数据、200 字摘要在按需读取后持久化。单封原始邮件的按需读取上限为 32 MiB；不保存附件字节或原始邮件，不对外提供正文 API。
- 全文索引覆盖主题、往来地址和已缓存的纯文本正文。三字及以上的搜索词使用 FTS5 `trigram`，支持中文子串；一到两字回落为受账户、文件夹等条件约束的字面匹配，短词查询可能较慢。

## 开发验证

按 [协作约定](CONVENTIONS.md) 在测试服务器执行 Go 命令，例如：`scripts/remote.sh go 'go build ./... && make lint test'`。

Dovecot/Postfix 测试邮局就绪后，可让临时 Go 容器加入 `smail-test-net`，不发布任何宿主机端口：

```sh
scripts/remote.sh sh 'docker run --rm --name "smail-test-t11-go-$$" \
  --network smail-test-net -v "$PWD:/src:ro" -w /src \
  -v smail-gomod:/go/pkg/mod -v smail-gocache:/root/.cache/go-build \
  -e CGO_ENABLED=0 -e GOFLAGS=-buildvcs=false \
  -e SMAIL_MAIL_INTEGRATION_HOST=mail.smail.test \
  golang:1.25-bookworm go test -tags=integration -run "^TestMailIntegration$" -count=1 -v ./internal/account'
```

同步集成测试使用同一网络和容器配置，把末行测试命令改为：

```sh
go test -tags=integration -run '^TestIMAPSyncIntegration$' -count=1 -v ./internal/sync
```

共享样例应已由测试会话导入。测试保留全部 12 封样例，只移动、标记或清理本次投递的邮件。
