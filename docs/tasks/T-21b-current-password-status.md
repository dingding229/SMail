# T-21b 修复：“当前密码”错误时返回 401 导致页面被登出（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。规则同 T-21：禁止本机编译测试，只用 `scripts/remote.sh`；不执行 git 写操作；不碰 `smail-smoke`。本次**允许同时改 `internal/`、`api/openapi.yaml` 和 `web/`**（改动面小，一并完成）。

## 问题（T-70 验收发现）
登录后在“设置 → 账户资料”保存时输入错误的当前密码，接口返回 401，前端全局 401 处理把用户跳回登录页；期望留在确认对话框里显示“当前密码错误”并允许重试。

## 要求
1. 后端：所有“已登录状态下用 `currentPassword` 二次确认”的接口（至少 `PUT /settings/profile`、`PUT /settings/backup` 设置口令、`POST /backups/restore`，并检查已有的修改密码、TOTP、Telegram 等是否有同类情况），当前密码错误统一返回 **403**、错误码如 `current_password_invalid`、中文信息“当前密码错误”；401 只用于会话无效。保留限速语义（错误次数计入现有认证限速）。
2. `api/openapi.yaml` 同步更新响应码与错误码；契约测试与单测补齐断言（错误当前密码 → 403，会话仍有效）。
3. 前端：上述各处确认对话框收到 403 `current_password_invalid` 时在对话框内显示错误、保留已填内容、不跳登录；恢复上传（XHR）同样处理。补 vitest。
4. 如有已存在的修改密码接口原本就用其他状态码，以项目现有约定为准保持一致，并在报告中说明。

## 验收
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`（报告 `GO_EXIT`）。
- `test/scripts/contract.sh` 通过。
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 通过。
- 报告：改动文件、各接口状态码变化清单。
