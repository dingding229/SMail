# T-24 升级 Go 与依赖、CI 测试门禁、静态资源压缩（Codex 开发并验收）

**项目根目录：`/Volumes/SSD/项目/SMail`**。基线为 `main` 的 009485b（T-23 成果，已发布），工作区除本任务书外是干净的。

## 硬性规则
沿用 `docs/tasks/T-23-final-cleanup.md` 的「硬性规则」全文，重点：禁止在本机编译、测试或运行 npm/node/go/浏览器；不执行任何 git 写操作；测试服务器上只动自己创建的 `smail-` 资源，端口只用 25031–25039；绝不碰 `smail-smoke` 容器、`smail-smoke-data` 卷、`/root/docker/smail-smoke.env`；报告、代码、日志不出现服务器地址、密钥、口令、邮箱地址。
例外：允许从 Go 模块代理、npm 源、Docker 镜像源、vuln.go.dev 下载依赖和漏洞数据。
使用中文回复。命令输出请截短，避免会话过大。

## 一、升级 Go 与依赖
1. Go 工具链升到 1.27（不低于 1.27.5）。`Dockerfile`、`scripts/remote.sh`、`test/contract/run-remote.sh`、`test/e2e/run-remote.sh`、`docs/CONVENTIONS.md`、`docs/CONFIG.md` 等所有引用保持一致；用 `git grep` 查全，`docs/tasks/` 不改。
2. 升级后端依赖，最低要求：`golang.org/x/net` ≥ 0.64.0，`golang.org/x/text` ≥ 0.41.0，`golang.org/x/crypto` ≥ 0.56.0，`golang.org/x/sys` ≥ 0.44.0，`golang-jwt/jwt/v5` ≥ 5.2.2，`go-chi/chi/v5` ≥ 5.5.0。`bluemonday`、`modernc.org/sqlite`（与其要求的 `modernc.org/libc` 版本配套）和其余直接依赖升到同一主版本内的最新稳定版。`go-imap/v2` 是 beta，若新版有破坏性变化则保持原版并说明。`test/contract/go.mod` 同步处理。
3. 前端只在现有主版本范围内更新 `package-lock.json`；不做 Vite、Vitest、Vue、TypeScript 等的主版本升级，不用 `npm audit fix --force`。图标包是精确版本，不动。运行时依赖不得有已知漏洞；仅存于开发工具的剩余告警列出即可。
4. `govulncheck ./...` 对主模块必须为 0 个可达漏洞。不得用忽略名单掩盖；确实无法修复的写进报告。
5. **重点核对行为回归**：HTML 净化与正文渲染（`internal/mailview`、`internal/mailtext`、`internal/compose`、`internal/mailintel`）、字符集解码、OAuth 身份令牌校验、SQLite 迁移与 FTS 搜索、旧库升级、`.smailbak` 备份恢复。不得通过放宽断言让测试通过；断言确需调整时逐条说明原因。
6. 增加小型回归测试：深度嵌套、大量重复属性、异常 DOCTYPE、foreign content（svg/math）等恶意 HTML 能在合理时限内处理完，且净化结果不含脚本或事件属性。已有用例覆盖的不重复写。

## 二、CI 测试门禁（`.github/workflows/docker.yml`）
1. 增加两个并行任务，`image` 任务通过 `needs` 依赖它们，任一失败都不得构建和发布：
   - 后端：gofmt 检查、`go vet ./...`、`go test -count=1 ./...`、`govulncheck ./...`；
   - 前端：`npm ci`、typecheck、lint、单元测试、build。
2. push、tag、PR、手动触发都执行。用官方 setup-go / setup-node 并启用缓存，Go 版本与 Dockerfile 一致；`govulncheck` 固定版本。权限保持 `contents: read`，不新增密钥，测试任务不得接触 Docker Hub 密钥。每个任务设 `timeout-minutes`。
3. 现有镜像标签、多架构、构建参数与缓存行为不变。
4. 契约和 E2E 测试依赖专用测试环境，本次不进 CI。
5. 无法在此处实际触发 Actions：用 `actionlint` 在测试服务器检查工作流，并在干净容器里按工作流中的原命令各跑一遍。

## 三、静态资源压缩
1. 前端构建时为较大的文本资源（js、css、html、svg、json、webmanifest 等，约 1 KB 以上且压缩后确实更小）生成 `.br` 和 `.gz` 预压缩文件。使用 Node 自带 zlib，不新增依赖。Service Worker 等在构建末尾产生的文件，压缩版必须对应最终内容。
2. `internal/api/static.go` 按 `Accept-Encoding` 选择 br、gzip 或原文件：
   - 正确处理 `q=0`、`*` 和大小写；没有预压缩文件时回退原文件；
   - `Content-Type` 按原文件名确定，设置正确的 `Content-Encoding`；凡是有压缩版本的资源，所有响应（含原文件和 304）都带 `Vary: Accept-Encoding`；
   - HEAD、条件请求和 Range 行为正确，不同编码不能共用同一个强 ETag；
   - 保留现有 Cache-Control 规则、路径校验和防符号链接越界，压缩文件也要走相同校验；不能因直接请求 `.br`/`.gz` 而返回错误类型或意外缓存。
3. **`/api/` 响应一律不压缩**（SSE 要实时推送，附件要支持 Range，含敏感信息的响应也不宜压缩）。
4. 预压缩文件不得进入 PWA 预缓存清单。Caddy 示例无需改动。
5. 补 Go 单元测试覆盖上述协商规则。报告首页首次加载的压缩前后传输量。

## 不能变的
接口契约、错误码与中文提示、`api/openapi.yaml`、数据库结构与已发布迁移、环境变量与默认值、加密格式、`.smailbak` 格式、PWA 行为、界面外观与交互。
在 `CHANGELOG.md` 的「未发布」中用简短中文记录用户可见的变更（安全升级、加载更快）。

## 验收（以最终代码为准，全部跑完）
互不依赖的项可以并行，以缩短时间；不得跳过。
1. `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`（基线 288 通过），`go mod tidy` 无变化，`staticcheck` 和 `govulncheck` 干净。
2. `test/scripts/contract.sh`（基线 46 通过、1 跳过）。
3. 前端 typecheck、lint、单元测试、build（基线 102 通过）。
4. 生产镜像 amd64 与 arm64 均能构建；amd64 容器启动并健康。用 curl 核对 br/gzip/原文三种响应解压后与原文件一致，`/api/` 响应没有 `Content-Encoding`。
5. 旧版数据升级：用已发布镜像 `dingding229/smail:sha-009485b` 创建临时实例数据，再以新镜像打开，确认能登录、搜索正常；可复用 `test/scripts/t70-upgrade.sh` 的思路。
6. `test/scripts/e2e.sh` 两种模式全量（基线各 107 通过、0 失败、13 跳过）。通过减少或跳过增加须逐条解释。
7. 清理本任务创建的临时容器、卷、镜像并确认不存在。

## 报告
各项退出码与通过/失败/跳过数量；依赖版本前后对照；`govulncheck` 结果及剩余告警；压缩前后体积；改动文件清单；未做或无法验证的项及风险；清理确认。
