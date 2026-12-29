# T-22 后端代码整理与无用代码清理（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律用 `scripts/remote.sh` 在测试服务器执行。只改 `cmd/`、`internal/`、`go.mod`/`go.sum`、`Makefile`、`Dockerfile`，必要时改 `api/openapi.yaml` 的描述文字（**不得改变接口行为、路径、字段、状态码**）。不要改 `web/`（前端由 agy 同时整理）和 `test/`；不要执行 git 写操作；不要碰 `smail-smoke`。

## 目标
在**不改变任何外部行为**的前提下，删除无用代码、合并重复实现、让代码更易读。这是纯重构，用户可见功能、接口契约、数据库结构、配置项、日志里的关键信息都必须保持不变。

## 要做的事
1. **找出无用代码**（用工具，不靠猜）：在服务器上跑 `go run golang.org/x/tools/cmd/deadcode@latest -test ./...`、`staticcheck ./...`（U1000 等）、`go vet ./...`，再人工确认。删除：
   - 没有调用方的函数、方法、类型、常量、变量；
   - 已废弃的旧实现、注释掉的代码块、过时的 TODO、遗留的调试代码；
   - 未使用的导出项（确认仓库内无引用，且不是 `cmd/` 入口、迁移、`go:embed`、反射或测试辅助所需）；
   - `go.mod` 中不再使用的依赖（`go mod tidy`）。
2. **合并重复**：多处复制的工具函数（如 JSON 响应/错误写出、参数校验、时间格式、HTML/文本处理、加密辅助）收敛为一处；相似的 handler 样板可提取小函数，但不要做大规模架构改动。
3. **简化**：去掉不必要的中间层和包装、过深的嵌套、无意义的错误包装；保持错误码与中文错误信息不变。
4. **不要动**：数据库迁移文件（`internal/store/sqlite/migrations` 已发布的迁移不能改）、对外接口、加密格式、备份文件格式、`.smailbak` 兼容性。
5. 删掉功能代码后，对应的只测试该死代码的单测一并删除；其余测试必须保留并通过。

## 验收
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`（报告 `GO_EXIT`）。
- `staticcheck ./...` 无 U1000（未使用）告警；`deadcode` 输出为空或逐条说明保留理由。
- `test/scripts/contract.sh` 通过。
- 报告：删除/合并清单（按包列出文件与符号）、净删行数（`git diff --stat` 汇总）、保留但看似无用的项及理由、任何你认为有风险需要规划者判断的改动。
