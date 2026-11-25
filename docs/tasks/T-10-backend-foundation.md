# T-10 后端基础：工程骨架、配置、存储层、凭据加密、应用登录（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`（新项目，与 media_tool 无关，先 cd 过去）**
先阅读：`docs/CONVENTIONS.md`、`docs/PLAN.md`、`api/openapi.yaml`、`internal/account/providers.yaml`。

## 范围
只改：`go.mod`、`go.sum`、`cmd/`、`internal/`（`providers.yaml` 除外）、`docs/CONFIG.md`、`Makefile`。不要建 `web/`、`test/`、Dockerfile。

## 要做的事
1. **工程骨架**：module `smail`，Go 1.23+；`cmd/smail/main.go` 启动 HTTP 服务（默认 `:8080`），优雅退出（SIGTERM，10s 超时）。
2. **配置** `internal/config`：环境变量读取与校验，至少包括
   - `SMAIL_LISTEN`（默认 `:8080`）、`SMAIL_DATA_DIR`（默认 `/data`）
   - `SMAIL_SECRET_KEY`（必填，32 字节 base64 或 hex；缺失时启动报错并提示生成命令）
   - `SMAIL_DB_DRIVER`（`sqlite` 默认 | `postgres`）、`SMAIL_DB_DSN`（postgres 时必填；sqlite 默认 `$DATA_DIR/smail.db`）
   - `SMAIL_BASE_URL`（OAuth 回调和 Cookie Secure 判断用）、`SMAIL_WEB_DIR`（前端静态文件目录，默认 `/app/web`）
   - `SMAIL_SESSION_TTL`（默认 720h）、`SMAIL_LOG_LEVEL`
   - Gmail/Outlook OAuth 的 Client ID/Secret（`SMAIL_GMAIL_CLIENT_ID` 等，可选）
   - 写入 `docs/CONFIG.md`
3. **存储层** `internal/store`：
   - 定义领域模型与 Repository 接口（Settings/Auth、Session、Account、Folder、Message、Attachment 元数据、PushSubscription、Upload），**业务层只依赖接口**
   - 搜索接口 `SearchIndex` 独立定义（SQLite 用 FTS5，PG 将来用 tsvector）
   - 实现 `internal/store/sqlite`（`modernc.org/sqlite`，WAL，`busy_timeout`，外键开启），带版本化迁移（嵌入 SQL 文件，启动自动执行）
   - `internal/store/postgres`：只建包和 `New()` 返回“暂未实现”错误，迁移目录占位，保证接口可以替换
   - 根据 `SMAIL_DB_DRIVER` 选择实现的工厂函数
   - Message 表需要支持：按账户/文件夹/role 过滤、按 date 倒序游标分页、未读/星标/附件过滤、(account, folder, uidvalidity, uid) 唯一
4. **凭据加密** `internal/crypto`：AES-256-GCM 封装（随机 nonce，带版本前缀便于密钥轮换），单元测试覆盖加解密、篡改检测。
5. **应用登录** `internal/auth` + `internal/api`：按 openapi.yaml 实现
   - `GET/POST /api/v1/setup`、`POST /auth/login`、`POST /auth/logout`、`GET /auth/session`、`PUT /auth/password`、`POST/DELETE /auth/totp`、`POST /auth/totp/enable`
   - 密码 argon2id；Session 存库，Cookie `smail_session` HttpOnly、SameSite=Lax、按 BASE_URL 决定 Secure
   - CSRF：非 GET 请求校验 `X-CSRF-Token`
   - 登录失败限流（同 IP 5 次/分钟 → 429）
   - TOTP（`pquerna/otp`）
   - `GET /api/v1/health`
   - 统一错误响应结构、请求日志中间件、panic 恢复、请求体大小限制
6. **静态前端托管**：非 `/api` 路径从 `SMAIL_WEB_DIR` 提供文件，不存在的路径回落到 `index.html`（SPA）；目录不存在时返回简单占位页。`/assets/*` 设置长缓存，`index.html` 和 `sw.js` 不缓存。
7. **providers**：`internal/account` 用 `go:embed` 加载 `providers.yaml`，实现 `GET /api/v1/providers` 与 `GET /providers/detect`（先做域名匹配，MX 推断可先留 TODO，下一任务完成）。
8. `Makefile`：`make run`、`make test`、`make lint`（go vet + gofmt 检查）。

## 验收标准
- `go build ./...`、`go vet ./...`、`gofmt -l .`（无输出）、`go test ./...` 全部通过
- `SMAIL_SECRET_KEY=... SMAIL_DATA_DIR=./tmp go run ./cmd/smail` 启动后，用 curl 演示：setup → login → session → 带/不带 CSRF 的 logout → 错误密码 6 次触发 429 → providers/detect?email=a@163.com 返回 163 预设
- crypto、auth、store/sqlite 有单元测试（store 测试用临时目录）

## 完成后
按 CONVENTIONS 第 5 条回复报告（含上面 curl 演示的实际输出）。**不要执行 git 写操作。**
