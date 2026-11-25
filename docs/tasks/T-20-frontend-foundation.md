# T-20 前端工程骨架、设计系统组件、应用外框、登录（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读：
- `docs/CONVENTIONS.md`（尤其“测试服务器（强制）”）
- `design/DESIGN.md`、`design/tokens.css`、`design/prototype/`（用户已确认定稿）
- `api/openapi.yaml`

**禁止在本机运行 npm/node/vite/浏览器或任何构建、测试**，一律用 `scripts/remote.sh`（如 `scripts/remote.sh node 'npm ci && npm run build'`，工作目录是 `web/`）。截图同 T-01，用服务器上的 Playwright 容器（容器名以 `smail-` 开头）。

## 用户对设计稿的唯一修改
**桌面写信页的“发送”只保留顶部栏右侧那一处**，删除表单底部的“发送邮件 / 保存草稿 / 丢弃”按钮组（顶部已有“保存草稿”“丢弃”“发送”）。请同步改 `design/prototype/compose.html`、`design/DESIGN.md` 和 `compose-1440.png`、`compose-1024.png`。

## 范围
新建 `web/`（以及上面那处设计稿修改）。不改 `internal/`、`cmd/`、`api/`、`test/`。

## 技术栈（已确认）
Vue 3 + TypeScript（strict）+ Vite + Pinia + Vue Router。`vite-plugin-pwa` 先装好并配好 manifest 和图标占位，Service Worker 的离线和推送策略留到 T-41。CSS 方案：直接使用 `design/tokens.css` 的 CSS 变量，加上组件内 scoped CSS，**不要引入 UI 组件库和 Tailwind**。图标用 SVG 组件（可用 lucide-vue-next 或自绘）。中文界面，文案集中在一个模块里，方便以后做 i18n。

## 要做的事
1. **工程骨架** `web/`：
   - `package.json` 提供以下脚本：`dev`、`build`、`typecheck`（vue-tsc）、`lint`（eslint + prettier）、`test`（vitest）。
   - `vite.config.ts` 的 dev 代理把 `/api` 转发到后端。
   - 产物输出到 `web/dist`。提交 `package-lock.json`。
2. **API 客户端** `web/src/api/`：
   - 类型由 `api/openapi.yaml` 生成（`openapi-typescript`，产物要提交，并提供 `npm run gen:api`）。
   - 封装 fetch：
     - 统一处理 `credentials: 'same-origin'`；
     - 写操作自动带 `X-CSRF-Token`（token 来自 setup、login 或 session 的响应，保存在内存里）；
     - 统一处理 `Error` 结构；
     - 收到 401 时跳转登录页。
3. **设计系统组件** `web/src/components/ui/`：Button（主要、次要、危险、纯图标；触控区不小于 44px）、IconButton、Input、PasswordInput、Select、Switch、Segmented、Chip、Badge（账户色点和标签）、Avatar、Dialog、Drawer、Menu（“⋯” 更多菜单）、Toast、EmptyState、Skeleton。样式和交互必须与设计稿一致，亮色和暗色两种主题都要支持。
4. **应用外框** `AppShell`（与设计稿一致）：
   - **桌面（≥1200px）**：左侧栏，包含写新邮件、统一视图、账户与文件夹，底部是账户管理和系统设置。
   - **平板（768–1199px）**：侧栏收成抽屉，顶部栏有汉堡按钮。
   - **手机（<768px）**：底部 Tab 栏（收件箱、写信、账户、设置），并适配安全区（`env(safe-area-inset-*)`）。
   - 本任务里账户和文件夹列表先用 `GET /accounts` 的真实数据。文件夹和未读数接口在 T-13 之前不存在，先显示占位，且不能报错。
   - 路由要齐全：`/inbox`、`/message/:id`、`/compose`、`/accounts`、`/settings`、`/login`、`/setup`。其中收件箱、阅读、写信、账户、设置五个页面本任务只放“外框 + 空状态”，内容在 T-21、T-32 里做。
5. **登录流程**（对接真实后端）：
   - 进入应用时先请求 `GET /setup`：未初始化跳转 `/setup`，已初始化则调用 `GET /auth/session`，失败时跳转 `/login`。
   - `/setup`：设置密码，至少 8 位，要求输入两次。
   - `/login`：密码登录；开启 TOTP 时出现验证码输入框；收到 429 时按 `Retry-After` 显示倒计时。
   - 退出登录。
   - 设置页只实现“修改管理员密码”和“主题”两项，主题有跟随系统、亮色、暗色三档，保存在 localStorage。TOTP 设置等其余内容留到以后。
6. **单元测试**（vitest）：API 客户端的 CSRF 和 401 处理、登录页的 429 倒计时、主题切换。

## 验收标准
- 在服务器上执行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过。
- **端到端验证（在服务器上）**：
  - 在 golang 容器里构建并启动后端，设置 `SMAIL_WEB_DIR` 指向 `web/dist`，使用临时数据目录。
  - 用 Playwright 容器完整走一遍：首次 setup → 退出 → 登录 → 修改密码 → 用新密码登录。
  - 两个容器放在同一个 `smail-` 开头的临时网络里，结束后清理掉容器和网络。
- **截图**：在三种宽度（1440 / 1024 / 390）下截 `/setup`、`/login`、`/inbox` 外框以及 `/settings`，亮色和暗色各一套，放到 `web/screenshots/`。截图要与设计稿外框一致，没有横向滚动。
- 回复报告：说明做了什么、给出文件清单和服务器上的实际输出。**不要执行 git 写操作。**
