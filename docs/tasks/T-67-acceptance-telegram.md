# T-67 验收：Telegram 推送、按钮交互与 TMA（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。禁止在本机编译或测试，一律通过 `scripts/remote.sh` 和 `test/scripts/*.sh` 在测试服务器执行。**不要改业务代码**，只验收并报告；可以为验收新增 e2e 用例（只放在 `test/`）。不要执行 git 写操作；不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷；不要读取真实邮箱；**不要访问真实 api.telegram.org**，一律用本地假 Bot API。耗时命令用长 yield_time_ms，输出只保留摘要。

## 背景
- 后端 T-20（`docs/tasks/T-20-telegram-backend.md`）与前端 T-42（`docs/tasks/T-42-telegram-frontend.md`）已完成，未提交。

## 验收
1. `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`，报告 `GO_EXIT=$?`。
2. `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，报告退出码与单测数量。
3. `test/scripts/contract.sh` 全部通过，报告覆盖率。
4. 端到端两种模式全量跑一遍，报告通过、失败、跳过数。
5. **新增端到端用例**（放 `test/e2e/specs/telegram.spec.ts`，用隔离临时邮局和本地假 Bot API；SMAIL_BASE_URL 可按 e2e 环境现有方式设置）：
   - 设置页：填 Token → 测试连接成功 → 生成绑定码 → 假 Bot API 推送 `/start <码>` 的私聊 update → 页面变为已绑定；
   - 投递一封含验证码的新邮件到收件箱 → 假 Bot API 收到 `sendMessage`，文本含发件人/主题/摘要且已转义，键盘含 `copy_text`（值为验证码）、翻译按钮；垃圾邮件文件夹的邮件不推送；
   - 假 Bot API 推送翻译按钮的 callback → 收到 `answerCallbackQuery` 和回复原消息的译文（翻译上游用本地假服务）；
   - TMA 页：用测试 Bot Token 正确签名的 initData 打开 `/tma/mail/{id}`（注入假的 `window.Telegram.WebApp`），能看到主题与正文；篡改签名时显示错误提示；
   - 若 e2e 环境无法满足 https 的 TMA 条件，请说明并改为契约层覆盖，不要改业务代码绕过。
6. 报告：每项结果；如有失败，给出失败用例名和关键错误行，不要修改业务代码。
