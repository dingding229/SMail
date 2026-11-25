# T-33 前端：OAuth 授权、联系人补全、内联图片、缺陷修复（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md` 和 `api/openapi.yaml`（`/oauth/*`、`/contacts`、`ComposeInput.inlineImages`）。
**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 执行。只改 `web/`。

## 背景
T-41 已审查并提交（5e0b517）。我在服务器上复跑：30 项单测、lint 和构建都通过，新邮件能实时出现在列表里。
以下后端功能已提交，可以直接联调：
- T-31：Gmail/Outlook OAuth
- T-14：`/contacts` 地址补全、`inlineImages` 内联图片、邮件 `<style>` 安全保留

## 要做的事
1. **【P2 缺陷，测试会话 T-56 发现】手机端账户向导的高级设置点不了**
   - 现象：在 390×844 视口下，展开“高级设置”，填写 IMAP/SMTP 后，点击“跳过 TLS 证书校验”时，点击被 `.advanced-section` 或 `.wizard-form` 拦截，元素拿不到点击。
   - 请排查 Dialog 的滚动容器、z-index、`pointer-events`、底部按钮栏是否遮挡、以及 overflow 层叠。修好后用 Playwright 在手机视口下完整走一遍向导。
   - 复现命令：`scripts/remote.sh sh 'SMAIL_E2E_PROJECT=mobile SMAIL_E2E_GREP="向导添加账户" bash test/e2e/run-remote.sh'`。失败截图和 trace 在服务器的 `test/e2e/results/` 下。
   - 修完后这条 E2E 必须通过（可以运行，但不要修改 `test/`）。
2. **OAuth 授权入口**
   - 添加账户向导：识别为 gmail 或 outlook 时，如果 `GET /oauth/config` 显示该服务商已配置，就显示“使用 Google 授权” / “使用 Microsoft 授权”按钮。点击后整页跳转到 `/api/v1/oauth/{provider}/start`（**顶层导航，不要用 fetch**）。
   - Gmail 同时保留“使用应用专用密码”的方式，作为默认选项，并附说明。Outlook 只提供 OAuth；未配置时提示“管理员尚未配置 Microsoft OAuth，见部署文档”。
   - 回调后会回到 `/accounts?oauth=success|error&reason=…&accountId=…`，按 reason 枚举显示中文说明，然后清掉 URL 参数。
   - 账户状态为 `auth_error` 的 OAuth 账户，在账户页和全局提示条中显示“重新授权”按钮，跳转到 `start?accountId=`。
3. **联系人补全**：写信页的收件人、抄送、密送输入框改用 `GET /contacts?q=`，防抖 150ms，支持键盘上下选择、回车确认，高亮匹配部分，显示名称和地址。不再从列表数据中收集地址。
4. **内联图片**：粘贴或拖入正文的图片先上传，然后在正文中用 `cid:` 引用，发送和保存草稿时带上 `inlineImages`。编辑器中用 blob 或签名 URL 预览。重新打开草稿时，后端会把 cid 改写成签名 URL，保存时要还原成 cid（按附件的 contentId 对应）。
5. **小问题**：“N 封新邮件 ↑”浮标在列表已经位于顶部时不应显示（`inbox-1440-newmail` 截图中，列表在顶部时浮标仍盖在第一封邮件上）。在顶部时，新邮件直接插入列表即可。
6. 测试（vitest）：OAuth 回调参数的解析与清理、reason 映射、联系人补全的键盘交互、cid 与签名 URL 的互相转换。

## 验收
- 在服务器上运行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过，lint 退出码必须为 0。
- 在服务器上运行 `test/scripts/e2e.sh` 和 `test/scripts/e2e.sh --image`，手机端向导用例必须通过（只运行，不改 `test/`）。
- 用 T-32 的 e2e 脚本联调：写信时输入 bob 能弹出补全；粘贴一张图片后发送，bob 收到的邮件中内联图片正常显示（解析 MIME，确认存在 `multipart/related` 和 `Content-ID`）。只操作自己新建的邮件，结束后清理。
- 截图：`accounts-wizard-gmail-1440`（含 OAuth 按钮与应用专用密码说明）、`compose-autocomplete-1440`、`accounts-wizard-390-advanced`（展开高级设置）。
- 回复报告，不要执行 git 写操作。
