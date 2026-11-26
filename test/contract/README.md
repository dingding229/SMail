# 黑盒契约测试

运行 `test/scripts/contract.sh`。脚本通过 `scripts/remote.sh sh` 在测试服务器的 Go 容器内运行，绝不启动或停止测试邮局。测试先在临时源码快照构建 `./cmd/smail`，再为每组场景启动独立进程、临时 SQLite 数据目录和随机密钥；退出时停止进程并清理临时文件。使用专用测试邮局和虚构凭据，不使用真实邮箱。

使用独立模块，固定 `libopenapi-validator` v0.13.0 和 `libopenapi`，它们支持 OpenAPI 3.1；当前服务器 Go 1.25 无法使用需要 Go 1.26 的新版。每个契约内 HTTP 请求和响应均由校验器检查，认证场景额外检查 JSON Content-Type 与 Error；刻意构造的非法输入应被请求校验器拒绝。未定义路径的 404、SPA 回退不属于 OpenAPI operation，单独断言。覆盖率由实际请求触发，进程结束时列出所有未覆盖的 operation。

当前不豁免未声明的响应状态：遇到契约与实现不一致时，测试保持失败并反馈规划者。覆盖率不代表每个 operation 的所有状态或业务逻辑已测完。

`TestTOTP` 用临时 secret 计算当前及下一时间步的一次性密码，验证服务端接受、重放拒绝。测试只用虚构数据；真实密钥和令牌不得放进测试日志或仓库。后续如需测试非 JSON 响应（如附件、SSE），需扩展 `call` 的 Content-Type 检查及流读取方式，不能直接沿用当前认证场景的 JSON 假设。

## 账户与真实邮局

测试容器加入 `smail-test-net`，不发布端口；需事先由规划者准备并保留正在运行的 `smail-test-mail`。测试进程使用临时构建快照、数据目录和密钥，创建的账户仅在该进程的临时数据库中，删除账户不会删除邮件。并行开发的根模块如缺少校验和，仅在临时快照补全依赖，源文件不修改。创建后的凭据密文只在测试私有进程内读取用于禁止泄漏断言，不输出到日志。

覆盖率分类对每个契约操作以无会话、不可用占位 ID 和空请求体探测；返回 404 或 501 归为“未实现”，其他状态归为“已实现但无测试”，连接失败为“未能判断”。这是非破坏性启发式，不区分未认证路由主动返回 404、方法返回 405 或尚未实现的业务逻辑，不代表真实实现完成。探测不发送有效会话，也不执行有权限的写操作。

SSRF 测试使用容器内 AF_PACKET 观察 TCP SYN，先对本地监听器执行正向对照以确认观察生效；测试容器需要 `CAP_NET_RAW`（Docker 默认能力）。不向元数据地址发送正向探测。label/color 更新检查是否产生新的 SMTP SYN，并以实际连通性测试作为抓包正向对照。由于并行开发的 T-12 更新账户后会触发后台 IMAP 同步，此处不能将所有 IMAP SYN 等同于连通性测试。网络策略或无路由本身也可能阻止报文，测试结果不能代替网络隔离策略审计。

## T-12 邮件辅助工具

所有命令在本机工作区执行，由脚本通过 `scripts/remote.sh` 进入正在运行的测试邮局：

```sh
# 输出 smail-t12- 后跟 32 位随机十六进制标记；记录该值。
test/scripts/mail-helper.sh send
# 将输出的标记替换到以下命令；发送后初始状态为 unseen。
test/scripts/mail-helper.sh assert smail-t12-0123456789abcdef0123456789abcdef INBOX unseen
test/scripts/mail-helper.sh assert smail-t12-0123456789abcdef0123456789abcdef INBOX seen
# 如邮件被移动，传入其当前文件夹名。
test/scripts/mail-helper.sh clean smail-t12-0123456789abcdef0123456789abcdef INBOX
```

辅助工具发送前不修改现有样例，定位时校验完整自定义头；清理只对匹配 UID 使用 UIDPLUS `UID EXPUNGE`，不使用全局 EXPUNGE。SMTP 投递成功但确认超时时，错误会返回标记以便按该标记清理。工具不会自动跨文件夹搜索，移动后须指定目标文件夹。

## T-54 邮件与媒体安全

`test/scripts/contract.sh` 为邮件用例启动仅连接 `smail-test-net` 的独立临时 Dovecot/Postfix，数据放 tmpfs、无宿主端口；在其中建立 Trash 并投递 12 个样例。测试经 `mail-helper.sh` 定位和操作随机标记邮件，退出时销毁临时邮局；共享邮局用于既有账户测试，不删除其邮件。

图片代理黑盒测试用当前测试进程的随机 `SMAIL_SECRET_KEY`，按 HKDF-SHA256 `smail/media-url/v1` 和 HMAC-SHA256 格式生成测试签名；过期签名也计算正确 MAC，不能只改 `exp`。受限目标使用 AF_PACKET SYN 观察与本机监听正向对照。合法公网图片 200 和公网源重定向到内网暂无法验证：环境没有可控公网源；重定向测试明确跳过，不能把上游 502 当作成功或 SSRF 防护通过。

## T-55 媒体范围及写信测试

`libopenapi-validator` v0.13 不支持响应 `*/*` 和 `type/*`。适配器只在原校验失败时按媒体范围匹配实际 Content-Type，复制原 OpenAPI 模型并将匹配范围映射为等价的精确类型，然后使用相同校验器继续检查响应状态和 schema；不会忽略整个接口。优先精确类型，再按 `type/*`、`*/*` 选择。回归测试覆盖有效范围、错误类型、错误响应状态和无效 schema；附件测试另行断言 `nosniff` 和 `Content-Disposition`。

发信和草稿测试只使用 `run-remote.sh` 启动的独立 tmpfs 邮局；验证后该容器及邮件全部销毁。测试以临时后端的 1 MiB 上传上限、2 个收件人和每分钟 4 封进行边界验证，并通过只读 IMAP 解析收件邮件及草稿。遇到接口返回未在 OpenAPI 中声明的状态时测试不予豁免。

如果并行工作区已挂载 events、push 和 settings，`TestRealtimeIfImplemented` 会在隔离数据库中执行 SSE 有限读取、VAPID 公钥、订阅增删和设置读写；尚未挂载时按探测结果跳过。订阅使用不可回调的测试路径，仅保存和删除，不发送推送。覆盖率中的已实现/未实现是运行时探测结果，会随并行开发变化；SSE 只读取初始事件，不代表心跳和重连已覆盖。

T-58 增加 OAuth 客户端配置与环境变量只读行为，以及隔离邮局的中文、英文和订单号邮件。SSE 在投递前订阅；列表响应交由 OpenAPI 校验，事件的 `snippet` 类型和 `Otp` 必填字段、长度与日期格式单独校验。关闭验证码提取后检查列表与 latest 接口，重新启用后检查恢复；通过 IMAP 验证未读。测试结束会按专属标记清理发信样本，并对两账户的 INBOX、Sent、Drafts 做数量断言。设置非法枚举的 400 按原始契约严格校验，不作豁免。
