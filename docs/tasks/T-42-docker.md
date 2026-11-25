# T-42 单镜像 Docker 构建与部署（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`、`docs/PLAN.md`（部署部分）和 `docs/CONFIG.md`。
**禁止在本机执行 docker build/run 或编译**，一律用 `scripts/remote.sh` 在测试服务器上完成。

## 范围
可新增或修改：`Dockerfile`、`.dockerignore`、`deploy/`、`docker-compose.yml`、`docs/DEPLOY.md`、`docs/CONFIG.md`、`cmd/`、`internal/`（仅限健康检查和启动相关的必要改动）、`Makefile`。
不改 `web/` 源码、`test/`、`api/`、`design/`。如果确实需要改，在报告中提出。

## 要做的事
1. **多阶段 `Dockerfile`**：
   - 前端阶段：基于 `node:22-bookworm-slim`，在 `web/` 下执行 `npm ci && npm run build`，并利用层缓存（先只复制 package*.json）。
   - 后端阶段：基于 `golang:1.25-bookworm`，`CGO_ENABLED=0`，加 `-trimpath -ldflags "-s -w -X main.version=…"`。版本号通过构建参数 `VERSION` 传入，默认取 `git describe`；如果构建上下文里没有 `.git`，则用 `dev`。
   - 运行阶段：基于 `gcr.io/distroless/static-debian12:nonroot`，以 **非 root 用户**（uid 65532）运行。前端产物放在 `/app/web`，二进制放在 `/app/smail`。设置 `SMAIL_DATA_DIR=/data`，声明 `VOLUME /data`，`EXPOSE 8080`。
   - **健康检查**：distroless 里没有 curl，请给二进制增加一个子命令 `smail healthcheck`，请求本机 `/api/v1/health`，成功退出 0，否则退出 1。Dockerfile 里的 `HEALTHCHECK` 调用这个子命令。
   - 支持多架构 `linux/amd64` 和 `linux/arm64`。Dockerfile 要写成能用 buildx 构建的形式，例如用 `--platform=$BUILDPLATFORM` 加 `GOARCH=$TARGETARCH` 做交叉编译。服务器上只需实际构建 amd64，在报告中说明 arm64 的构建方法。
   - 镜像 OCI labels：title、version、source、licenses（licenses 先写 `TBD`，在报告中提醒规划者确认）。
2. **`.dockerignore`**：排除 `.git`、`node_modules`、`web/dist`、`test/`、`design/`、`docs/`、`*.db`、截图、`.env*` 等，确保构建上下文尽可能小。
3. **`docker-compose.yml`（部署示例）**：
   - 只有一个服务 `smail`。
   - 使用命名卷挂载 `/data`。
   - 从 `.env` 读取 `SMAIL_SECRET_KEY` 等配置，并提供 `.env.example`，其中**不能出现真实密钥**。
   - `restart: unless-stopped`。
   - 设置 `read_only: true`，配合 tmpfs 挂载 `/tmp`。
   - `cap_drop: [ALL]` 和 `security_opt: [no-new-privileges:true]`。
   - 端口默认映射 `8080:8080`。
   - 附一份可选的 Caddy 反向代理示例 `deploy/Caddyfile`，演示 HTTPS、SSE 不缓冲，以及如何设置 `SMAIL_TRUSTED_PROXIES`。
4. **启动检查**：
   - 启动时，如果 `SMAIL_SECRET_KEY` 缺失或格式不对，给出清晰的中文报错并退出。
   - 如果 `/data` 不可写，给出包含 uid 提示的报错，例如“请执行 chown 65532 …”。
   - 启动日志打印版本、监听地址和数据目录，**不打印密钥**。
5. **`docs/DEPLOY.md`**：用中文写快速开始（生成密钥 → 编写 .env → `docker compose up -d` → 首次打开网页设置密码），并说明以下内容：
   - 反向代理与 HTTPS（`SMAIL_BASE_URL`、`SMAIL_TRUSTED_PROXIES`，PWA 和推送都必须使用 HTTPS）；
   - 备份（`/data` 和密钥要分开备份）；
   - 升级；
   - 常见问题（Gmail 应用专用密码、QQ/163 授权码、163 必须开启 IMAP）。

## 在测试服务器上验收（容器名以 `smail-` 开头，端口只能使用 25030–25039）
- 运行 `scripts/remote.sh sh 'docker build -t smail:test .'` 能成功构建。报告中贴出镜像大小，目标是 < 60MB。
- 运行一个名为 `smail-t42` 的容器：端口映射 `25030:8080`，挂载命名卷 `smail-t42-data`，并按 compose 中的安全选项运行（read_only、cap_drop、no-new-privileges）。在服务器上用 curl 验证：
  - `/api/v1/health` 返回 200；
  - `docker inspect` 显示健康状态为 healthy；
  - 首页 HTML 正常返回，SPA 回退正常；
  - setup 和 login 正常；
  - 容器以 uid 65532 运行（报告中给出验证方法）。
- 重启容器后数据仍在（setup 状态保留）。
- 验收完成后**删除**测试容器、卷和镜像，或者只保留 `smail:test` 镜像，在报告中写明保留了什么。不要动服务器上其他项目的容器。
- 原有的检查仍要通过：`scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
