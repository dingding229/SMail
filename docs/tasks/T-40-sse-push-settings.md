# T-40 SSE 实时事件、Web Push、设置接口（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读：
- `docs/CONVENTIONS.md`
- `api/openapi.yaml` 中的 `/events`、`/push/*` 和 `/settings`
- T-12 的 `Notifier` 接口

**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 范围
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。

不改：`api/openapi.yaml`（需要改契约时在报告中提出）、`test/`、`web/`、`design/`。

## 要做的事
1. **事件总线** `internal/events`
   - 实现 T-12 的 `Notifier` 接口。同步引擎、邮件操作（T-13）、发信和草稿（T-30）、账户状态变化都通过它发布契约中列出的事件：
     - `message.new`
     - `message.updated`
     - `message.deleted`
     - `folder.updated`
     - `account.status`
     - `sync.progress`
   - 每个事件分配单调递增的 id。内存中保留最近 1000 条，供 `Last-Event-ID` 断线重放。如果请求的 id 太旧，已经不在缓存里，就发送 `event: reset`，让前端整页重新拉取数据（这需要把 `reset` 补进契约，请在报告中提出）。
   - 合并突发事件：首次同步时会连续产生大量 `message.new`。同一个文件夹在 1 秒内的 `folder.updated` 只发最后一条；`sync.progress` 至多每 500ms 发一次。
2. **`GET /events`（SSE）**
   - 需要会话认证（同源 EventSource 会携带 Cookie）。
   - 响应头：`Content-Type: text/event-stream`、`Cache-Control: no-store`、`X-Accel-Buffering: no`。
   - 每 25 秒发送一行注释作为心跳。会话失效或退出登录时关闭连接。
   - 每个会话最多 5 条并发连接，超出时关闭最早的一条。
   - 服务退出时优雅关闭所有连接。
   - 注意不要被 T-10 的请求超时中间件截断：SSE 路由要单独豁免写超时。
3. **Web Push**
   - VAPID 密钥对在首次启动时生成，加密后存入 settings（加密使用 `internal/crypto`）。`GET /push/vapid-key` 返回公钥。
   - `POST /push/subscriptions` 和 `DELETE /push/subscriptions`：保存或删除订阅。endpoint 必须是 https，且长度要有限制。
   - 有新邮件时推送（使用 `SherClockHolmes/webpush-go` 或同类库），payload 用 aes128gcm 加密，内容包括：账户标签、发件人、主题前 80 字、messageId。
   - 推送规则：
     - 只推 INBOX 的新邮件；
     - 首次同步和历史回填不推送；
     - 同一账户 30 秒内的多封新邮件合并成一条（例如“工作 Gmail：3 封新邮件”）；
     - 设置里关闭推送时不发。
   - 推送服务返回 404 或 410 时删除该订阅；返回 429 或 5xx 时退避重试，最多 3 次。
   - **推送请求要经过 SSRF 防护**：endpoint 的解析结果不能是内网、环回或元数据地址。
4. **`GET /settings` 和 `PUT /settings`**（按契约的 Settings schema；只有在契约缺少字段时才在报告中提出）
   - 至少包括以下设置：
     - 打开邮件时自动标为已读；
     - 默认拦截外部图片；
     - 每页条数；
     - 非 INBOX 文件夹的轮询间隔（修改后同步引擎立即生效）；
     - 推送开关。
   - 对每个字段做校验，不合法的返回 400。

## 测试
- **单元测试**：事件合并；`Last-Event-ID` 重放和 reset；SSE 心跳；连接上限；推送合并规则和失效订阅清理（用本地 httptest 作为推送服务）；推送 endpoint 的 SSRF 拦截；设置校验。
- **集成测试**（tag `integration`，测试邮局）：
  - 连接 SSE 后，让 bob 给 alice 发信，10 秒内收到 `message.new`，随后收到 `folder.updated`。
  - 通过 API 把邮件标为已读后，收到 `message.updated`。
  - 只操作本次新发的邮件，不破坏样例邮件。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 集成测试在服务器上通过，报告中贴出实际输出，包括新邮件从投递到 SSE 收到事件的延迟。
- `test/scripts/contract.sh` 运行后不能出现新的失败（附件 Content-Type 校验的问题测试会话正在修，可以忽略）。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
