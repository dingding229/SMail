# T-42 Telegram 设置页与 TMA 查看邮件页（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 在服务器执行。只改 `web/` 和 `design/`，不要改 `test/`，不要执行 git 写操作，不要碰 `smail-smoke`。全量验收由 Codex 负责，你只需跑前端流水线并确认通过。

## 背景
- 后端 T-20 已完成，接口契约见 `api/openapi.yaml`（`/settings/telegram*`、`/telegram/webapp/*`）。字段以契约为准，先执行 `npm run gen:api`（或项目现有的生成方式）更新 `web/src/api/schema.d.ts`。
- 参考 PMail（GPL-2.0，**只参考交互和布局，不要复制代码**）：
  - `/Volumes/SSD/项目/pmail/src/web/src/features/settings/sections/TelegramSection.tsx`
  - `/Volumes/SSD/项目/pmail/src/web/src/features/admin/AdminTelegramSection.tsx`
  - `/Volumes/SSD/项目/pmail/src/web/src/features/telegram/TelegramMailPage.tsx`

## 要求

### 1. 设置新增“Telegram”模块
- 路由 `/settings/telegram`，加入设置侧栏，排在“通知”之后，图标与现有风格一致。
- **Bot 配置**：启用开关；Bot Token（只写不回显，已设置时显示“已设置 · 替换 / 清除”，语义同 DeepL Key：省略保留、空串清除）；可选代理地址（HTTP/SOCKS5，占位示例，说明“不填则直连”）；“测试连接”按钮，显示 Bot 用户名和延迟或错误原因。
- **绑定**：
  - 未绑定时显示“生成绑定码”，生成后展示绑定码、倒计时、`deepLink` 按钮（新窗口打开 `t.me`）和操作说明：“在 Telegram 中打开 Bot 并发送 /start <码>”；
  - 轮询 `GET /settings/telegram`（每 3 秒，最多到绑定码过期）检测绑定成功；
  - 已绑定时显示 chat 名称和绑定时间，“解绑”按钮需二次确认。
- **推送范围**：每个邮箱一个开关（默认全开），说明“仅推送收件箱新邮件，垃圾邮件不推送”；免打扰时段（开始、结束，时区默认浏览器时区）。
- `webAppAvailable=false` 时，提示“未配置 HTTPS 公网地址（SMAIL_BASE_URL），Telegram 内打开邮件按钮将隐藏”。
- 中英文案都要补齐。

### 2. TMA 查看邮件页
- 路由 `/tma/mail/:id`，**不走登录守卫**，不加载主站布局、侧栏和底部导航，独立轻量页面。
- 加载 `https://telegram.org/js/telegram-web-app.js`（仅此页面动态注入），调用 `Telegram.WebApp.ready()`、`expand()`；读取 `initData`，调用 `POST /telegram/webapp/session` 换票据，再用票据拉取邮件。
- 主题跟随 Telegram：用 `themeParams` 映射到现有 CSS 变量（背景、文字、提示色、按钮色），`colorScheme` 决定亮暗。
- 内容：发件人（含品牌头像）、主题、时间、收件人折叠；验证码卡片（可复制，过期置灰）；正文用现有 `SafeHtmlFrame`；附件列表（用返回的签名链接下载）；外部图片拦截横幅与“显示图片”，语义同主站。
- 顶部或底部操作：**翻译**、**AI 总结**（复用 `MailTranslationCard`、`MailAIPanel` 的展示逻辑，但改为走票据接口；可通过给组件加可选的请求函数 prop 实现，不要复制组件）；AI 未启用时隐藏。
- 复制使用 `navigator.clipboard`，失败时退回选中文本提示。
- 错误态：不在 Telegram 内打开（无 initData）、校验失败、票据过期（提示“链接已过期，请回到 Telegram 重新打开”），都给中文提示。
- 不在此页写入任何本地登录状态，不调用其他主站接口。

### 3. 其他
- 窄屏优先（TMA 实际宽度约 360–430px），亮暗两种主题都要验证。
- 不要用 `v-html` 渲染任何 Telegram 或 AI 返回内容。

## 单测（vitest）
- 设置页：Token 保留/替换/清除三种语义；测试连接成功与失败；绑定码倒计时与绑定成功后切换为已绑定状态；解绑确认。
- TMA 页：无 initData 时显示提示；换票据成功后渲染邮件；票据过期错误提示；翻译与 AI 走票据接口（断言请求路径）。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- 截图（用模拟接口，**不要访问真实 Telegram 或真实邮箱**）：`settings-telegram-1440`（未绑定、已绑定各一张）、`tma-mail-390`（亮色、暗色）、`tma-mail-ai-390`。
- 报告中列出改动的文件和安全自检结论（无 `v-html` 渲染外部内容，TMA 页不持久化登录状态）。
