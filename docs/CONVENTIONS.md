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

## 后端约定
- Go 1.23+，module 名 `smail`；`go vet ./...`、`gofmt` 必须干净；`go test ./...` 通过。
- 不使用 CGO（SQLite 用 `modernc.org/sqlite`）。
- 数据访问只经 `internal/store` 的接口；业务代码不得直接写 SQL。SQL 方言差异集中在 `internal/store/sqlite`，为将来 `internal/store/postgres` 留好位置。
- 配置全部来自环境变量（前缀 `SMAIL_`），见 `docs/CONFIG.md`（由开发维护）。
- 日志用 `log/slog`，凭据/token/邮件正文不入日志。
- 错误响应严格遵循 openapi.yaml 的 `Error` 结构。

## 前端约定
- Vue 3 + TypeScript + Vite + Pinia + Vue Router，工程在 `web/`。
- 接口类型从 `api/openapi.yaml` 生成（`openapi-typescript`），不要手写重复类型。
- 开发服务器通过 Vite proxy 把 `/api` 转发到 `http://localhost:8080`。
