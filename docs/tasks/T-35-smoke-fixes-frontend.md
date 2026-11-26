# T-35 冒烟测试反馈：整页滚动、OAuth 客户端配置界面（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 执行。只改 `web/`。

## 背景
- 用户在测试服务器上用真实 QQ 和 Gmail 账户做冒烟测试。**不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷**，验证时使用共享测试邮局和你自己的实例。
- 契约已更新（`api/openapi.yaml`）：新增 `GET /oauth/clients`、`PUT/DELETE /oauth/clients/{provider}`，以及 `OAuthClient`、`OAuthClientInput` 两个 schema。后端由 Codex 开发会话在 T-16 中并行实现。在后端完成之前，前端先按契约做好，并用 mock 写单测。
- 邮件排版错乱（按钮叠在文字上）和标记失败（502）属于后端问题，在 T-16 中修，你不用处理。

## 要做的事

### 1. 【P1】桌面端滚动时整个页面跟着动
- 现象：用户在收件箱（视口约 1464×783）滚动邮件列表或阅读区时，整个页面一起滚动或弹动，顶部栏和侧栏随之移动。正确的行为是：页面本身不滚动，只有列表栏和阅读栏各自滚动。
- 线索：
  - `AppShell.vue` 中 `.shell`、`.shell-main` 用的是 `min-height: 100vh`，侧栏是 `height: 100vh` 加 `sticky`；
  - `InboxView.vue` 用的是 `height: calc(100vh - var(--topbar-height))`，列表头部（统一收件箱标题、搜索、筛选）是否也算在内？
  - 只要高度合计超过视口一点点，文档就能滚动；再加上 macOS 的回弹，就会出现“整页在动”。
- 要求：
  - 先在服务器上用 Playwright 复现，在 1464×783、1440×900、1280×720 三种视口下测量 `document.scrollingElement.scrollHeight - innerHeight`，并在报告中给出修复前后的数值。
  - 修复方向：
    - 应用外框固定为 `height: 100dvh`（用 `100vh` 兜底），`html`、`body` 和外框都不滚动；
    - 各栏用 flex 和 `min-height: 0` 撑满，只在列表、阅读区、设置内容区这些位置设 `overflow-y: auto`；
    - 加 `overscroll-behavior: contain`，避免把滚动传给外层。
  - 邮件正文 iframe 的高度自适应必须继续在阅读栏内部滚动，不能把页面撑高。用 seed 里的长邮件验证。
  - 平板和手机布局不能回退：手机端底部 Tab 固定，iOS Safari（webkit-mobile）地址栏收起和展开时没有跳动或空白。
  - 加一条 E2E 断言的建议写进报告，由测试会话来加：三个桌面视口下文档都不能滚动。

### 2. 【P2】OAuth 客户端配置界面
- 现象：用户添加 Outlook 时提示“管理员尚未配置 Microsoft OAuth，见部署文档”，但在界面里找不到可以配置的地方。
- 在设置页新增“OAuth 应用”分组，对 Google 和 Microsoft 各显示一张卡片：
  - 状态：
    - 未配置；
    - 已配置（来自设置页）；
    - 已配置（来自环境变量）：只读，显示 Client ID，并提示需要修改环境变量后重启。
  - 回调地址：显示 `redirectUri`，并提供复制按钮，说明“在 Google Cloud / Microsoft Entra 应用注册中原样填写”。
  - 表单：
    - Client ID；
    - Client Secret：密码框；已保存过的显示“已保存，留空则不修改”；
    - Tenant：仅 Microsoft，下拉选项为 common、consumers、organizations，并可输入自定义租户 ID，默认 common。
  - 操作：
    - 保存后立即刷新 `/oauth/config` 的缓存，回到添加账户向导时可以直接看到授权按钮；
    - 删除前用确认框说明：已授权的账户会在令牌失效后需要重新授权。
  - 简要步骤：每张卡片下方用 3 到 5 行列出注册要点，例如“平台选 Web；账户类型选含个人 Microsoft 账户；添加 IMAP.AccessAsUser.All、SMTP.Send、offline_access 权限；创建客户端密码”，并链接到部署文档里的对应章节。
- 账户向导中原来的“管理员尚未配置 Microsoft OAuth，见部署文档”改为：“尚未配置 Microsoft OAuth 应用” + “去设置” 按钮，跳转到设置页的对应卡片。Gmail 同理，但 Gmail 继续默认使用应用专用密码。
- 遵守 T-34 的无障碍要求：表单字段有 label，焦点样式可见，确认框使用 `useFocusTrap`。

### 3. 测试（vitest）
- OAuth 卡片的三种状态渲染；Secret 留空时请求体里不带 `clientSecret`；`source=env` 时没有可编辑的控件。
- 向导中“去设置”跳转。

## 验收
- 在服务器上运行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过。
- 在服务器上运行 `test/scripts/e2e.sh`，全部通过（只运行，不要改 `test/`）。
- 截图：
  - `inbox-1464x783-scrolled`：列表滚动到中间位置，顶部栏仍在原位；
  - `settings-oauth-1440`：亮色和暗色；
  - `settings-oauth-390`。
- 回复报告，不要执行 git 写操作。
