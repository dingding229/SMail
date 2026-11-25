# T-51 契约测试框架 + 认证接口黑盒测试（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`（尤其是“测试服务器（强制）”一节）、`api/openapi.yaml`、`test/TEST_PLAN.md`。
**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 背景
T-10（后端基础与认证）已合入 main。T-11（账户管理）正由开发会话进行，`internal/` 里有未提交的改动，**本任务不要修改 `internal/`、`cmd/`、`go.mod`**。

## 范围
只改 `test/`。如需新增 Go 依赖（如 kin-openapi），在 `test/contract/` 建立独立 Go module（`module smail/test/contract`），不要改根 go.mod。

## 要做的事
1. **契约校验框架** `test/contract/`：
   - 以黑盒方式测试：测试先在 golang 容器内编译并启动 `./cmd/smail`（临时数据目录、随机密钥），再用 HTTP 访问
   - 加载 `api/openapi.yaml`，对每个请求和响应做 schema 校验（路径匹配、状态码是否已声明、Content-Type、响应体 schema）。契约是 **OpenAPI 3.1**（如 `type: [string, 'null']`），选库前先确认它支持 3.1；不支持就换库（如 `pb33f/libopenapi-validator`），在报告里说明选择
   - 提供公共辅助函数：启动/停止服务、完成 setup 并取得 session + CSRF、带 CSRF 的请求
   - 覆盖率检查：列出契约里所有 operation，标出哪些还没有测试覆盖，输出到报告（这时大部分接口未实现，属于预期，只需列出）
2. **认证接口用例**（对照 TEST_PLAN 中的认证部分）：
   - setup：未初始化 → 200 并写 Cookie（HttpOnly、SameSite=Lax、Path=/api/v1）；再次 setup → 409；密码过短 → 400/422（以实现为准，并检查与契约是否一致）
   - login：正确 / 错误密码；`Sec-Fetch-Site: cross-site` → 403；非 JSON → 400；连续失败触发 429 且带 `Retry-After`
   - session / logout：无 Cookie 401；logout 不带 CSRF 403、带 CSRF 204；logout 后旧 Cookie 失效
   - password：旧密码错误 401；修改后旧密码不能登录、新密码可以；**修改后其他会话是否失效**——以实现为准，记录行为并反馈
   - TOTP：生成 → 用 secret 算出当前验证码 → enable → 不带验证码登录失败 → 带验证码成功 → 同一验证码重放被拒 → 带密码 disable
   - 请求体超过 1 MiB → 413；所有错误响应都符合 `Error` 结构，且不包含密码或令牌
   - 静态托管：`/inbox/x` 回落到占位页（200）；`/api/v1/不存在` → 404 JSON
3. 一键脚本 `test/scripts/contract.sh`：在服务器上执行全部契约测试，输出摘要。

## 验收标准
- `test/scripts/contract.sh` 在服务器上全部通过（报告中贴出实际输出）
- 报告列出：契约与实现不一致的地方（若有）、未覆盖的 operation 清单
- 不修改 `test/` 以外的文件

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
