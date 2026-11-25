# T-15 加固：安全响应头、大邮箱性能、资源上限（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`、`docs/DEPLOY.md`、`Dockerfile`。不改：`api/openapi.yaml`、`test/`、`web/`。

## 背景
T-14 已审查并提交（86e681a）。我在服务器上复跑了单测、Compose、SSE 集成测试和契约测试，全部通过，SSE 清理后 INBOX 为 12。
后端功能已基本齐全，本任务做上线前的加固。

## 要做的事
1. **安全响应头**（静态页面和 API 都要加）
   - 静态页面（SPA）：
     - CSP：`default-src 'self'`；`script-src 'self'`；`style-src 'self' 'unsafe-inline'`；`img-src 'self' data: blob:`；`connect-src 'self'`；`frame-src 'self'`（srcdoc iframe 需要）；`worker-src 'self'`；`manifest-src 'self'`；`object-src 'none'`；`base-uri 'none'`；`form-action 'self'`；`frame-ancestors 'none'`。
     - 加 `X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`。
     - `Permissions-Policy` 关闭不用的能力。
     - 只有 `SMAIL_BASE_URL` 是 https 时才加 HSTS。
   - 先检查前端构建产物是否需要 inline script（例如 vite-plugin-pwa 的注册脚本）。如果需要，**优先用 hash**，不要放开 `unsafe-inline`，并在报告中说明。
   - API 响应：`Cache-Control: no-store`（附件和图片代理沿用各自现有的策略）。
   - 写测试：断言每类响应都带上了对应的头。
2. **大邮箱性能**
   - 写一个基准或集成测试工具：用内存 IMAP 服务器生成 1 个账户 × 3 个文件夹 × 各 20,000 封邮件，测量以下指标：
     - 首次同步：限制为 500 封，以及放开到 20,000 封两种情况
     - 增量同步
     - `GET /messages` 首页和深翻页，比如第 200 页
     - 统一视图
     - FTS 中文和英文搜索
     - 未读计数
   - 所有列表查询都要用 `EXPLAIN QUERY PLAN` 确认走索引，必要时补加索引迁移。
   - 目标：
     - 2 万封时列表首页 < 50ms，深翻页 < 100ms
     - 搜索 < 200ms
     - 同步过程中进程 RSS < 200MB
   - 报告中给出实测数据，在测试服务器的容器里测。
   - SQLite 设置：
     - 检查是否开了 WAL、`busy_timeout`、`synchronous=NORMAL`，以及连接池参数；
     - 写入是否有锁竞争（同步和 API 并发写入）；
     - 长时间运行后，WAL 文件是否会无限增长，需要定期 checkpoint。
3. **资源上限**
   - 单个账户同时打开的 IMAP 连接数有上限：IDLE 用 1 条，同步和按需拉取正文共用一个小连接池，默认最多 2 条。Gmail 对每个账户的并发连接数有限制，要避免被封。
   - HTTP 服务器设置 `ReadHeaderTimeout`、`IdleTimeout` 和 `MaxHeaderBytes`。
   - 按需拉取正文：同一封邮件的并发请求合并成一次（singleflight）。
   - 服务退出流程：先停止接受新请求，再关闭 SSE 和 worker，最后关闭数据库；总时间不超过 30 秒，与 compose 中的 `stop_grace_period` 一致。
4. **日志脱敏复查**：全局搜索所有日志调用，确认都不会输出以下内容：密码、token、`SMAIL_SECRET_KEY`、签名 URL 里的 sig、邮件正文、Cookie。为日志加一个单测，在各错误路径下检查日志输出中不含这些敏感值。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 性能数据达到目标；未达到的列出原因，以及接下来准备怎么改。
- 构建镜像并启动：用 curl 检查响应头（端口用 25030–25039，容器名以 `smail-` 开头，结束后清理）。
- 在浏览器里打开首页时，CSP 不能有违规；Playwright 镜像里的 console 不能报 CSP 错误。
- `test/scripts/contract.sh` 不出现新的失败。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
