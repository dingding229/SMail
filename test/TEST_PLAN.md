# SMail 测试策略与用例清单

## 执行策略

1. 单元：Go 1.27.5+，`gofmt`、`go vet ./...`、`go test ./...`、必要时 `go test -race ./...`。所有测试通过 `scripts/remote.sh` 在测试服务器执行，禁止本机测试。使用独立临时数据库和目录，表驱动覆盖 MIME、字符集、服务商映射、加密随机 nonce/篡改、配置边界和错误转换，不依赖外网。
2. 集成：运行 `test/scripts/mail-up.sh && test/scripts/seed.sh`（脚本自动通过远程服务器执行），后端容器加入 `smail-test-net` 并访问 `mail.smail.test`，使用隔离数据库、假凭据，通过 HTTP 请求及 IMAP 远端状态双重验证。结束运行 `test/scripts/mail-down.sh`，删除本测试项目邮件卷。详见 `mailserver/README.md`。
3. 前端：Playwright 分为模拟 API 的稳定 E2E 和本地后端的端到端两层；各用例隔离账户、数据库、会话和浏览器上下文。失败保存 trace、截图，不保存真实凭据或正文。
4. 真实服务商仅手工、单独授权冒烟；禁止将真实邮箱、密码、token、邮件正文写入仓库和日志。

## API 通用测试矩阵

以 `api/openapi.yaml` 为准，下表每个方法均覆盖正常路径、声明的全部状态码、缺失/非法参数和类型、长度/数值边界、未知 ID、匿名/失效 session。对有副作用的 cookie 认证请求检查缺失/错误/正确 CSRF 以及跨站 Origin；公开接口检查匿名可用。校验错误体符合契约 `Error` 且不泄露敏感信息。契约未声明的错误码/CSRF 先反馈规划者对齐，不擅自将其判为契约正确。

| 方法和路径（覆盖所有 OpenAPI 操作） | 专项用例 |
|---|---|
| GET /health | 匿名、状态/版本、不泄露配置 |
| GET, POST /setup | 首次设置、短密码、重复初始化 409、并发只成功一次 |
| POST /auth/login | 正确密码/TOTP、缺失错误凭据、限流 429 与恢复、cookie 属性 |
| POST /auth/logout; GET /auth/session | 现有会话、退出后失效、匿名 401、重复退出 |
| PUT /auth/password | 正确/错误旧密码、短新密码、会话失效策略 |
| POST, DELETE /auth/totp; POST /auth/totp/enable | 生成但未启用、有效验证码启用、错误码 422、关闭及重新登录 |
| GET /providers; GET /providers/detect | 完整预设、域名大小写、无匹配/MX 失败、非法域名 |
| GET, POST /accounts; POST /accounts/test | 新增各认证类型、服务器不可达、超时、认证失败、自签证书正常验证失败及跳过成功、返回无密码 |
| GET, PATCH, DELETE /accounts/{accountId}; POST /accounts/{accountId}/sync | 读改删、无效 ID、部分字段、同步并发、远端失败、删除后关联数据 |
| GET /oauth/{provider}/start; GET /oauth/{provider}/callback; GET /oauth/config | 未知 provider、state 错误/过期/重放、取消授权、缺失参数、重定向安全、token 不泄漏 |
| GET /folders | 空结果、多账户过滤、计数、非法账户 |
| GET /messages | 统一/文件夹/搜索、分页边界、空结果、异常过滤/排序 |
| GET, PATCH, DELETE /messages/{messageId} | 正文、已读星标回写、删除、非法标记及未知 ID、重复操作 |
| GET /messages/{messageId}/raw; GET /messages/{messageId}/attachments/{attachmentId}; GET /messages/{messageId}/thread | 原文/附件字节及 MIME、跨邮件附件 ID、路径穿越、回复链 |
| POST /messages/batch | 空列表、重复/混合 ID、数量限制、部分失败及远端回写 |
| GET /proxy/image | 合法图片、无 URL、超时/非图片/过大及下方 SSRF |
| POST /drafts; PUT, DELETE /drafts/{draftId} | 新建/替换/删除、附件与回复引用、无效 ID、并发更新 |
| POST /uploads; POST /send | 大小/类型边界、过期 uploadId、新信/回复/转发、SMTP 失败 502、输入 422、已发送不重复 |
| GET /events | SSE 类型/数据、心跳、Last-Event-ID、鉴权、慢客户端及资源释放 |
| GET /push/vapid-key; POST, DELETE /push/subscriptions | 公钥持久化、订阅增删、非法/重复/失效端点 |
| GET, PUT /settings | 默认及持久化、枚举/数值上下界、非法字段、并发 |

## IMAP 同步

- 首次全量：双账户、空/多文件夹、特殊文件夹、UID/Message-ID 和 MIME 映射；重复执行不重复，中断后恢复。
- 增量：新邮件、UID 间隙、离线变化和旧邮件重扫；成功持久化后才推进水位。
- UIDVALIDITY 改变：重建邮箱或测试桩更改值，旧 UID 缓存失效并全量重建，不误关联邮件。
- 远端删除/标记：直接修改已读、星标、移动、删除/EXPUNGE，下一轮回流；本地操作回写、重复及冲突按约定验证。
- IDLE：新邮件/标记事件、续租退出；无 IDLE、CONDSTORE、MOVE 时回退，以服务器实际 CAPABILITY 为准。
- 断线重连：超时、连接中断、重启、退避和取消；恢复补齐无重复，无 goroutine 泄漏。
- 检查 `fixtures/eml/`：纯文本、HTML、CID、外链、多附件、GBK/GB2312/Big5 主题正文、超长主题、References 回复链、退订头、恶意 HTML。

## 手工真实账户冒烟

需用户授权、备份并确认会发送/移动/删除；记录执行日期、版本、匿名化服务商、能力和结果，不记录真实凭据或邮件。

- 163/126/yeah：授权码、登录后 IMAP ID、无 ID 失败、同步发信和特殊文件夹。
- Gmail：OAuth/应用密码（允许时）、标签映射、多标签去重、归档/删除语义、服务端 Sent 不重复追加。
- Outlook：OAuth state、取消、刷新/过期/撤销、IMAP/SMTP XOAUTH2、重连、Sent 不重复追加。
- QQ/自建：授权码、TLS、收发附件及状态回写；完成后清理样本并撤销授权。真实服务商政策以执行时官方说明为准。

## 安全

- HTML 清洗：script、onerror/事件处理器、javascript:、恶意 CSS/style、SVG、编码变体和嵌套；正常格式、CID、纯文本回退仍可用；默认不加载外链图。
- 图片代理 SSRF：拒绝 loopback、私网、链路本地、云元数据、IPv4/IPv6 变体、DNS 重绑定、重定向绕过；每跳重新校验并限制协议、大小、类型、时长。
- 凭据：密码、token、密钥、邮件正文不落日志/trace/错误；密文、随机 nonce、篡改与错误密钥；cookie HttpOnly/SameSite/Secure、CSRF、登出失效。
- 限流：登录失败、恢复窗口、并发与多实例边界，不暴露敏感信息。

## 前端 E2E / PWA

- Playwright 覆盖 1440、1024、390 CSS px 和暗色模式：首次设置/登录、账户、统一收件箱、搜索分页、阅读附件、回复发送/草稿、标记移动删除、设置及故障恢复。
- 无横向溢出、触摸目标、键盘焦点/顺序、对话框焦点、可访问名称、对比度、加载/空/错误状态。
- 验证 manifest、图标、HTTPS 或 localhost 下 service worker 和可安装条件；在支持的真实浏览器人工确认安装及启动；离线壳加载、网络恢复后同步，不缓存敏感正文。

## OpenAPI 契约测试准备

建议选用支持项目 OpenAPI 版本的 `kin-openapi`：集成测试加载 `api/openapi.yaml`，按请求匹配 operation 并校验参数及请求体，再用 response validator 校验状态、头、Content-Type 和响应 schema。使用测试 session/CSRF；二进制原文/附件、204 单独覆盖；SSE 读取有限事件后专门断言，不等待无限流结束。CI 对未声明状态码、schema 不匹配及漏测方法/path 报错。实际引入时确认 OpenAPI 3.1 支持；亦可在隔离环境用 Schemathesis 做生成式测试，禁止对真实账号运行破坏性用例。

契约未详述的鉴权、CSRF 和通用错误码作为缺口反馈规划者。本计划不表示自动化已经实现或通过。
