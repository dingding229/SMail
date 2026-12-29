# T-23 最终代码整理：收尾未提交的清理、删除剩余无用代码、全量验收（Codex）

**项目根目录：`/Volumes/SSD/项目/SMail`**。SMail 是 Go 后端 + Vue 3 前端的单用户邮箱聚合客户端，打包为一个 Docker 镜像。你没有本项目的历史上下文，先读 `README.md`、`docs/tasks/T-22-backend-cleanup.md`、`docs/tasks/T-44-frontend-cleanup.md`、`scripts/remote.sh`、`test/scripts/`。

## 硬性规则
- **禁止在本机编译、测试、运行 npm/node/go/浏览器**，一律用 `scripts/remote.sh`（子命令 sync / go / node / sh / fetch）和 `test/scripts/*.sh` 在测试服务器执行。
- **不执行任何 git 写操作**（add/commit/stash/checkout/restore/reset/clean 等都不行）；`git status`、`git diff`、`git show`、`git grep` 等只读命令可以用。提交和推送由规划者完成。
- 测试服务器由多个项目共用：只能动自己创建的、`smail-` 开头的资源，端口只用 25031–25039；**绝不碰** `smail-smoke` 容器、`smail-smoke-data` 卷、`/root/docker/smail-smoke.env`。不要执行 `docker system prune` 一类的全局清理。
- 报告、代码、日志里不得出现服务器地址、密钥、口令、邮箱地址。不访问真实邮箱、SMTP、GitHub。
- 回复使用中文。

## 现状
工作区里有约 90 个未提交改动，是 T-22（后端，已验收）和 T-44（前端，agy 完成，**尚未审查和验收**）的成果。在它们的基础上继续，不要推倒重来。

## 要做的事
1. **审查 T-44 的前端改动**（`git diff -- web design`、新增的 `web/src/styles/auth.css`、`web/src/utils/validation.ts`、`web/knip.json`）：
   - 登录、初始化、找回密码页的样式抽到了 `auth.css`，逐条核对与原先各页 scoped 样式等价，确认没有因为变成全局样式而影响其他页面，亮暗主题和 390/1440 宽度外观不变；
   - 删除的脚本、原型、截图、i18n 键、导出确认没有任何引用（含 `package.json`、`Makefile`、`Dockerfile`、`.github/`、文档、动态拼接的 i18n 键）；
   - `knip.json` 的忽略项要合理，不能靠忽略掩盖无用代码。有问题直接修。
2. **继续清理剩余的无用部分**，范围包括 `cmd/`、`internal/`、`web/`、`test/`、`scripts/`、`deploy/`、`design/`、`Makefile`、`Dockerfile`、`.dockerignore`、`.gitignore`、`.env.example`：
   - 后端：`deadcode -test ./...`（含 `integration,performance` 标签）、`staticcheck ./...`、`go mod tidy` 无变化；另跑一次不带 `-test` 的 `deadcode ./...`，找出只被测试使用的生产代码；
   - 前端：`knip`、未使用的依赖、CSS 类与变量、i18n 键、组件 props/emits、store 字段；
   - 测试与脚本：重复或已失效的夹具、脚本、不再被调用的辅助函数。**不得删除仍有效的测试用例来换取通过或减少行数**；
   - 注释掉的代码、调试输出、过时 TODO、与代码不符的注释；文档中指向已删除文件的失效链接。
3. **适度简化**：只合并真正重复的实现。不做大规模架构调整，不为减少行数牺牲可读性。

## 不能变的
接口路径/字段/状态码/错误码与中文错误信息、`api/openapi.yaml` 的契约、已发布的数据库迁移、数据库结构、环境变量与默认值、加密格式、`.smailbak` 格式、PWA/Service Worker 行为、界面外观和交互。`web/src/api/schema.d.ts` 与 `web/src/generated/` 是生成文件，不手改。
`docs/tasks/` 是历史任务书，**不要删除或修改**；拿不准的项不要删，写进报告由规划者判断。

## 验收（全部跑完，以最终代码为准）
1. `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`。
2. `test/scripts/contract.sh`。
3. `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`。
4. 生产 Docker 镜像能构建，容器能启动且健康检查通过。
5. `test/scripts/e2e.sh` 全量，两种模式都跑（用法见脚本；上次基线：107 通过、0 失败、13 跳过）。通过数减少或跳过数增加必须逐条解释。
6. 清理本任务创建的临时容器、卷、镜像，并确认不存在。

失败时先判断是否由清理引起：是则修复并重跑受影响的项；若是原本就有的产品问题，只报告不改。

## 报告
- 各项验收的退出码和通过/失败/跳过数量；
- 对 T-44 的审查结论与修正；
- 本次新删除/合并清单（文件与符号）；
- 保留但看似无用的项及理由，需要规划者判断的风险；
- 清理确认。
