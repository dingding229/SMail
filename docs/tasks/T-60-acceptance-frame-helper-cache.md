# T-60 验收：阅读页辅助脚本缓存与 WebKit 修复（Codex）

**项目根目录：`/Volumes/SSD/项目/SMail`**。禁止在本机编译或测试，一律通过 `scripts/remote.sh` 与 `test/scripts/*.sh` 在测试服务器执行。**只运行、只报告，不要修改任何文件**，不要执行 git 命令，不要碰 `smail-smoke` 容器与 `smail-smoke-data` 数据卷。

## 待验收的改动（规划者已完成）
- `internal/api/security.go`：页面 CSP 的 `script-src` 额外写明 `http(s)://{Host}/frame-helper.js`（可信代理时含 X-Forwarded-Host，主机字符白名单）。单测在 `security_test.go`。
- `internal/api/static.go`：根目录下不带哈希的静态文件（frame-helper.js、manifest、图标等）返回 `Cache-Control: no-cache`。
- `web/vite.config.ts` + `SafeHtmlFrame.vue`：辅助脚本地址带内容哈希 `?v=<12 位十六进制>`，iframe 内 CSP 仍只写路径。
- 测试：`send-tall-html` 测试邮件；`future.spec.ts` 与 `webkit-smoke.spec.ts` 中的正文撑开用例；WebKit 镜像模式后端槽位 4。

## 执行（全部在服务器上）
1. `COPYFILE_DISABLE=1 scripts/remote.sh sync`
2. `COPYFILE_DISABLE=1 scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`
3. `COPYFILE_DISABLE=1 scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，并确认 `dist/assets/*.js` 中出现 `frame-helper.js?v=` 后跟 12 位十六进制。
4. `COPYFILE_DISABLE=1 test/scripts/contract.sh`
5. `COPYFILE_DISABLE=1 test/scripts/e2e.sh` 与 `COPYFILE_DISABLE=1 test/scripts/e2e.sh --image`

## 报告
- 每一步的通过数、失败数、跳过数。
- 任一失败：给出用例名、断言错误原文、results 目录下失败产物的路径。如能判断，区分产品缺陷与测试环境偶发（如后端启动 502、槽位不足）；偶发的可原样重跑一次，并注明重跑结果。
- 不要尝试修复。
