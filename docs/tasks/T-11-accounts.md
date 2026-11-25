# T-11 邮箱账户管理与连通性测试（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`（尤其是“测试服务器（强制）”一节）、`api/openapi.yaml`（accounts 相关的 path 与 schema）、`internal/account/providers.yaml`。
**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。不改 `api/openapi.yaml`（需要改契约时在报告中提出）、`test/`、`design/`、`web/`。

## T-10 评审遗留（先修）
1. **登录限流在反向代理后失效**：`peerIP(r.RemoteAddr)` 在 Nginx/Caddy 后面拿到的全是代理 IP，攻击者连错 5 次就能把真正的用户锁在门外。新增 `SMAIL_TRUSTED_PROXIES`（逗号分隔的 CIDR，默认空）：只有直连来源属于可信代理时，才从 `X-Forwarded-For` 自右向左取第一个不可信地址；否则用 RemoteAddr。补测试，更新 docs/CONFIG.md。

## 要做的事
1. **服务商识别补全**：`GET /providers/detect` 增加 MX 推断（`net.Resolver` 查 MX，按 providers.yaml 的 `mx` 后缀匹配，超时 3s，结果缓存 1h）。识别不到时按 `imap.<域名>:993` / `smtp.<域名>:465` 给出猜测值，`provider` 返回 null。
2. **IMAP/SMTP 连接层**（`internal/mail/imap`、`internal/mail/smtp`，用 `emersion/go-imap/v2`、`emersion/go-smtp`、`go-sasl`）：
   - 安全模式支持 tls / starttls / none，`skipTlsVerify` 仅对该账户生效
   - 认证支持 PLAIN/LOGIN；预留 XOAUTH2 接口（T-31 实现取 token）
   - quirk `imap_id`：登录前后发送 RFC 2971 ID（name=SMail, version）
   - 连接、登录各自超时 15s；错误归类为 `auth_failed / connect_failed / tls_failed / timeout`，`error` 字段给出面向用户的中文说明，**不要回显密码，也不要回显服务器原始响应中可能带凭据的内容**
3. **账户接口**：按契约实现 `GET/POST /accounts`、`POST /accounts/test`、`GET/PATCH/DELETE /accounts/{id}`、`POST /accounts/{id}/sync`（本任务只返回 202 并记录，真正的同步在 T-12）
   - POST 创建前做连通性测试，失败返回 422 + TestResult
   - 密码用 `internal/crypto` 加密，purpose 绑定账户 id；响应中永不返回密码
   - PATCH 修改服务器或凭据时重新测试；只改名称、颜色、签名时不测试
   - DELETE 删除账户及其所有本地数据（文件夹、邮件、附件缓存），走事务
   - 校验：邮箱格式；端口 1–65535；host 不能为空；color 必须是 #RRGGBB；`authType=oauth2` 在 T-31 前返回 422 `invalid_input`（“OAuth 授权将在后续版本开放”）
4. **SSRF 防护**：自建邮局允许填内网地址（用户自己的邮局可能就在内网），但禁止连 `127.0.0.0/8`、`::1`、`169.254.0.0/16`（云元数据）。用 `SMAIL_ALLOW_LOOPBACK_MAIL=true` 放开，供测试用。
5. **集成测试**：测试会话已在 `test/mailserver/` 准备了 Dovecot+Postfix 测试邮局（正在改为在服务器上运行，见 `test/mailserver/README.md`）。请写集成测试（build tag `integration`），从 golang 容器加入其 docker 网络后直连。若测试邮局还没就绪，先用 go-imap 自带的内存服务器（`imapserver` + `imapmemserver`）写单元测试，覆盖 tls/starttls、认证失败、超时、ID 命令。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l .)" && go test -count=1 ./...'` 全部通过
- 报告中贴出：在服务器容器里用 curl 演示 `POST /accounts/test`，三种情况——成功（连测试邮局或内存服务器）、密码错误（auth_failed）、端口不通（connect_failed / timeout）；以及 `POST /accounts` 成功后 GET 的响应里没有密码字段
- 可信代理限流的单元测试通过

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
