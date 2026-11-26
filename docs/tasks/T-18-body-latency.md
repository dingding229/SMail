# T-18 打开邮件延迟：定位耗时并预取正文（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。禁止在本机编译或测试，一律用 `scripts/remote.sh`。只改 `internal/`、`cmd/`、`docs/`，以及必要时 `api/openapi.yaml`。不要执行 git 写操作。**不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷**，也不要读取任何真实账户的数据或凭据。

## 现象（来自用户冒烟测试，真实 QQ 和 Gmail 账户）
- 第一次打开一封邮件时，`GET /api/v1/messages/{id}` 耗时 1.8 到 2.7 秒，期间界面像卡住了。再次打开同一封只要约 3ms（已缓存）。
- `PATCH /messages/{id}`（标为已读）耗时 0.86 到 1.15 秒。前端已做乐观更新，这次不处理。
- 正文拉取在 `internal/sync/body.go` 的 `fetchBody` 中完成，路径是 `foreground(writes=true)` → `grab(w.gate)` → `openMessage`（borrow + SELECT）→ FETCH → 解码 → 保存。

## 要做的
1. **定位耗时**：在 `fetchBody` 中分段计时，包括等待 gate、等待或借用连接（区分复用和新建）、SELECT、FETCH、解码与保存。用 debug 级日志输出，不要包含邮件内容或地址。在报告中写明，结合代码分析，正常情况下哪一段占大头。
2. **只读拉正文不应排在后台写操作后面**：拉正文是 `ReadOnly` 的 SELECT 加 `BODY.PEEK`，评估能否改用 `foregroundMode(writes=false)`。只要连接槽有优先级，前台请求就应抢在后台同步之前，可以参考 previews 的 yield 机制。如果确实需要 gate，在报告中说明原因。保证与移动、删除等写操作之间的一致性：遇到 UIDVALIDITY 或邮件消失时，仍然返回 `ErrStale`。
3. **连接复用**：确认前台借到的是池里已登录的连接，而不是每次都新建 TLS 连接再登录。如果每次都在新建，就修好它。可以在连接上缓存当前已选中的文件夹，同一文件夹时跳过 SELECT，但必须正确处理 UIDVALIDITY。
4. **后台预取正文**：完成摘要预取后，以最低优先级预取正文，条件如下：
   - 只针对 INBOX 中最新的 50 封、并且在最近 7 天内的邮件；
   - 跳过 `size > 2MB` 的邮件；
   - 每批最多 10 封，用一次 UID FETCH 取多封；
   - 遇到前台请求就让出连接，机制与 previews 相同；
   - 新邮件同步进来后，也把它们排进预取队列；
   - 复用 `decodeBody` 和 `SaveMessageBody`，并照常发布 `PreviewChanged`。
   
   附件内容是否落盘，沿用现有 `SaveMessageBody` 的行为，不要额外增加存储。
   加一个设置项不是必须的。如果需要开关，用环境变量 `SMAIL_BODY_PREFETCH`（默认开启，取值 0 表示关闭），并写进 `docs/CONFIG.md`。
5. **单测**：
   - 前台拉正文时，如果后台正在做预取或同步，应能抢占，在限定时间内完成；
   - 预取的范围、大小限制和让出行为；
   - 预取后，`GET /messages/{id}` 不再访问 IMAP，可以用计数的假服务器或现有测试夹具验证。

## 验收
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- `test/scripts/contract.sh` 全部通过。
- 报告需要包括：耗时定位的结论、改动点，以及预估的效果（第一次打开最新邮件不再访问 IMAP）。
