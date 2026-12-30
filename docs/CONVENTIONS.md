# SMail 协作约定（所有执行者必读）

项目根目录：`/Volumes/SSD/项目/SMail`（**注意：不是 media_tool**，所有命令先 `cd` 到这里）

## 角色
- Claude：规划、契约、任务卡、评审、git 提交与合并
- Codex 开发会话：Go 后端、Docker
- Codex 测试会话：测试基建、测试用例、测试报告
- agy：UI 设计与 `web/` 前端

## 规则
1. **不要执行任何 git 写操作**（commit/branch/checkout/reset/stash 等），提交由 Claude 完成。只读的 `git status/diff` 可以用。
2. 只修改任务卡写明的目录；需要改契约 `api/openapi.yaml` 时，在报告中提出，不要直接改。
3. 文档、注释、提交说明、面向用户的报错均用简体中文；代码标识符用英文。
4. 不要把任何真实邮箱、密码、token 写进仓库或日志。测试只用测试服务器和假数据。
5. 完成后回复一份报告：做了什么、改了哪些文件、如何验证（给出可复现的命令及结果）、遗留问题。

## 测试服务器（强制）
- **禁止在本机进行任何编译、测试、构建镜像、启动容器**（包括 go build/test/vet、npm install/build、docker build/compose、Playwright）。只允许编辑文件和只读查看。
- 一律通过 `scripts/remote.sh` 在测试服务器执行，它会先把本地工作区同步到服务器 `/root/docker/SMail`：
  - Go：`scripts/remote.sh go 'go test ./...'`（容器 golang:1.27.5-bookworm，CGO_ENABLED=0，模块缓存在卷 smail-gomod）
  - 前端：`scripts/remote.sh node 'npm ci && npm run build'`（容器 node:22，工作目录 /src/web）
  - Docker/compose 等：`scripts/remote.sh sh 'docker compose -f test/mailserver/docker-compose.yml up -d'`
  - 服务器上生成、需要入库的文件（go.sum、测试报告、截图）用 `scripts/remote.sh fetch <路径>...` 拉回本地
- 服务器是**多项目共用**的生产性质主机（磁盘仅剩约 13G）：
  - 只能操作名称以 `smail-` 开头的容器、网络、卷、compose 项目，**绝不能动其他容器**（mediatool、pmail、ai-proxy 等），不要执行 `docker system prune`、`docker volume prune` 之类的全局清理
  - SMail 对外端口只用 **25030–25039**；测试邮局等内部服务端口只绑定 127.0.0.1 或只走 docker 网络
  - 不要在宿主机 apt 安装软件、修改系统配置；需要的工具放进容器
- SSH 主机别名 `smail-test` 已由 Claude 配好，密钥不得写入仓库、日志或报告。

## 后端约定
- Go 1.27.5+，module 名 `smail`；`go vet ./...`、`gofmt` 必须干净；`go test ./...` 通过。
- 不使用 CGO（SQLite 用 `modernc.org/sqlite`）。
- 数据访问只经 `internal/store` 的接口；业务代码不得直接写 SQL。SQL 方言差异集中在 `internal/store/sqlite`，为将来 `internal/store/postgres` 留好位置。
- 配置全部来自环境变量（前缀 `SMAIL_`），见 `docs/CONFIG.md`（由开发维护）。
- 日志用 `log/slog`，凭据/token/邮件正文不入日志。
- 错误响应严格遵循 openapi.yaml 的 `Error` 结构。

## 前端约定
- Vue 3 + TypeScript + Vite + Pinia + Vue Router，工程在 `web/`。
- 接口类型从 `api/openapi.yaml` 生成（`openapi-typescript`），不要手写重复类型。
- 开发服务器通过 Vite proxy 把 `/api` 转发到 `http://localhost:8080`。
