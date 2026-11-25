# T-31 Gmail / Outlook OAuth2 授权（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读：
- `docs/CONVENTIONS.md`
- `api/openapi.yaml` 中的 `/oauth/*`、accounts，以及 `AccountInput` 的 `authType`
- `internal/mail/transport/credentials.go`（T-11 预留的 XOAUTH2 接口）

**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`、`docs/DEPLOY.md`。不改 `api/openapi.yaml`（需要改契约时在报告中提出）、`test/`、`web/`、`design/`。

## 要做的事
1. **OAuth 配置**
   - 读取 `SMAIL_GMAIL_CLIENT_ID/SECRET` 和 `SMAIL_OUTLOOK_CLIENT_ID/SECRET`。
   - Outlook 额外支持 `SMAIL_OUTLOOK_TENANT`，默认 `common`。
   - `GET /oauth/config` 返回各服务商是否已配置。
   - 回调地址为 `{SMAIL_BASE_URL}/api/v1/oauth/{provider}/callback`。
2. **授权流程**（授权码模式 + **PKCE S256** + state）
   - `GET /oauth/{provider}/start`（需要会话；`accountId` 可选，表示重新授权）：
     - 生成 state 和 code_verifier，绑定到当前会话，10 分钟内有效，只能使用一次，存在服务端；
     - 302 跳转到服务商；
     - Gmail 的 scope 为 `https://mail.google.com/`，加 `openid email`；`access_type=offline&prompt=consent`，以确保拿到 refresh_token；
     - Outlook 的 scope 为 `https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid email`。
   - `GET /oauth/{provider}/callback`：
     - 校验 state（含会话绑定）后换取 token；
     - 从 id_token 取 email（验证签名，或者只用 userinfo 接口，二选一并在报告中说明）；
     - 新建账户时，服务器参数使用 providers.yaml 的预设，`authType=oauth2`；重新授权时更新已有账户的 token，并且 email 必须一致；
     - 创建前用 XOAUTH2 做一次 IMAP 和 SMTP 连通性测试；
     - 完成后 302 到 `/accounts?oauth=success&accountId=…`，失败时到 `?oauth=error&reason=<代码>`。reason 只能是固定的错误代码，**不能带上服务商返回的原文**。
   - 回调请求是从服务商跳转回来的**跨站导航**：SameSite=Lax 的 Cookie 在顶层 GET 导航中会被发送，可以依靠会话。但这个接口要豁免 T-10 中拒绝 `Sec-Fetch-Site: cross-site` 的检查，**只豁免这一个接口**，并且必须严格校验 state。
3. **Token 管理**
   - access_token 和 refresh_token 都用 `internal/crypto` 加密存储，purpose 与账户 id 绑定；任何响应和日志中都不得出现 token。
   - 连接 IMAP 或 SMTP 前，如果 access_token 将在 5 分钟内过期，就先刷新。刷新时加锁，避免同一账户被并发重复刷新；刷新后服务商返回新的 refresh_token 时要替换。
   - 刷新失败并返回 `invalid_grant` 时，把账户状态设为 `auth_error`，lastError 写“授权已失效，请重新授权”，同时发布 `account.status` 事件。之后同步引擎停止重试，直到用户重新授权（与 T-12 中认证失败的处理一致）。
   - 实现 T-11 预留的 XOAUTH2 SASL：IMAP 使用 `AUTHENTICATE XOAUTH2`，SMTP 使用 `AUTH XOAUTH2`。
4. **账户接口调整**
   - 用 `POST /accounts` 直接提交 `authType=oauth2` 时，继续返回 422，提示通过 `/oauth/{provider}/start` 添加。
   - 用 PATCH 修改 OAuth 账户的服务器参数时，不允许改为密码认证。
   - 删除账户时，尽力撤销 token（调用 Google 的 revoke 端点；Outlook 不支持撤销，跳过即可）。
5. **文档**：在 `docs/DEPLOY.md` 中加入申请 Client ID 的步骤：
   - **Google Cloud Console**：OAuth 同意屏幕设为“外部 / 测试”，添加测试用户，说明 `https://mail.google.com/` 属于受限 scope，个人自用保持“测试”状态即可，但 refresh_token 7 天后会过期，需要重新授权；要长期使用，建议改用应用专用密码。
   - **Azure 应用注册**：重定向 URI、API 权限。
   - 给出回调地址示例。

## 测试
- 用 httptest 模拟一个 OAuth 服务商（授权端点、token 端点、userinfo/JWKS）来做单元测试，覆盖：
  - PKCE 参数；
  - state 一次性使用、过期、会话不匹配；
  - 回调错误时不回显服务商原文；
  - token 加密存储；
  - 过期前刷新与并发刷新锁；
  - invalid_grant 转为 auth_error；
  - 重新授权时邮箱不一致被拒绝。
- XOAUTH2：用 go-imap 内存服务器，自定义一个 SASL 服务端校验 XOAUTH2 字符串格式；SMTP 部分用 go-smtp 测试服务器。
- 不需要连接真实的 Google 或 Microsoft（我们没有测试用的 Client ID）。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- `test/scripts/contract.sh` 中不出现新的失败（未配置 Client ID 时，`/oauth/config` 返回两个 false）。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
