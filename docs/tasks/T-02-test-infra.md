# T-02 测试基建（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`（新项目，与 media_tool 无关，先 cd 过去；不要动 media_tool 的任何容器或文件）**
先阅读：`docs/CONVENTIONS.md`、`docs/PLAN.md`、`api/openapi.yaml`、`internal/account/providers.yaml`。

## 范围
只改 `test/` 目录。后端代码正在由开发会话并行编写（T-10），本任务不依赖它。

## 要做的事
1. **本地邮件测试服务器**：`test/mailserver/docker-compose.yml`，提供可用 IMAP(993 TLS / 143 STARTTLS) + SMTP(465 / 587) 的测试邮局，至少两个测试账户。推荐 GreenMail（`greenmail/standalone`），如需更真实的 IMAP 行为（IDLE、CONDSTORE、MOVE、特殊文件夹 SPECIAL-USE）可加 Dovecot 方案；说明你的选择理由。
   - 使用自签名证书（脚本生成，放 `test/mailserver/certs/`，加入 .gitignore），以便测试 `skipTlsVerify`
   - 端口避开常用端口冲突（如映射到 3143/3993/3025/3465/3587），容器名前缀 `smail-test-`
2. **测试数据播种**：`test/seed/` 下的 Go 或脚本工具，向测试账户投递一批样例邮件：纯文本、HTML、含 cid 内嵌图、含外链图片、多附件、GBK/GB2312/Big5 编码主题与正文、超长主题、回复链（References）、带 `List-Unsubscribe`、含恶意 HTML（script、onerror、javascript: 链接、style 注入）用于验证清洗。样例 .eml 放 `test/fixtures/eml/`。
3. **一键脚本**：`test/scripts/mail-up.sh`、`mail-down.sh`、`seed.sh`，可重复执行（幂等）。
4. **测试计划**：`test/TEST_PLAN.md`，列出整个项目的测试策略与用例清单：
   - 后端单元/集成（对照 openapi 每个接口：正常、边界、鉴权、CSRF、错误码）
   - IMAP 同步（首次全量、增量、UIDVALIDITY 变化、远端删除/标记变化回流、IDLE、断线重连）
   - 服务商兼容（163 IMAP ID、Gmail 标签、Outlook OAuth）→ 真实账户冒烟清单（手工）
   - 安全（HTML 清洗、图片代理 SSRF、凭据不落日志、限流）
   - 前端 E2E（Playwright：1440 / 1024 / 390 三种视口，暗色模式，PWA 可安装与离线壳）
5. **契约测试准备**：选型并说明如何用 `api/openapi.yaml` 校验后端响应（例如 kin-openapi 的响应校验中间件，或 schemathesis），写进 TEST_PLAN。

## 验收标准
- `test/scripts/mail-up.sh && test/scripts/seed.sh` 之后，用 `openssl s_client` / `curl imaps://` 能登录测试账户并看到播种的邮件（报告中贴出实际输出）
- `mail-down.sh` 能清理干净
- TEST_PLAN.md 完整

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
