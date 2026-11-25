# T-41 PWA（安装、离线壳、推送通知、实时更新）+ 写信页细节（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读：
- `docs/CONVENTIONS.md`
- `api/openapi.yaml` 中 `/events`（含 `reset` 事件）、`/push/*`、`/settings` 部分
- `docs/DEPLOY.md`

**禁止在本机运行 npm、node 或浏览器**，一律使用 `scripts/remote.sh`。只改 `web/`。

## 背景
- T-32 已审查并提交，端到端联调效果很好。
- 后端 T-40 已提交：SSE 事件流、Web Push（VAPID）、设置接口。
- T-42 已提交：Docker 单镜像。

## 要做的事
1. **SSE 实时更新**（目前列表只能手动刷新）
   - 登录后建立 `EventSource('/api/v1/events')`，断线后由浏览器自动重连（会携带 Last-Event-ID）。
   - 按事件更新各个 store：
     - `message.new`：插到当前视图的列表顶部，前提是这封邮件符合当前筛选条件；
     - `message.updated`、`message.deleted`：更新或移除对应邮件；
     - `folder.updated`：刷新未读数；
     - `account.status`：更新账户状态，账户变为 `auth_error` 时显示全局提示条；
     - `sync.progress`：在侧栏的账户旁显示同步进度；
     - `reset`：整页重新拉取数据。
   - 页面不可见超过 5 分钟时断开 SSE，页面重新可见时恢复连接并重新拉取一次。
   - 新邮件到达时，如果当前不在列表顶部，显示“N 封新邮件 ↑”浮标，点击后回到顶部。
2. **PWA**（`vite-plugin-pwa`）
   - manifest：名称 SMail，`display: standalone`，`theme_color` 和 `background_color` 跟随设计令牌，`start_url: /inbox`，带快捷方式“写信”。
   - 图标：按设计稿的 logo 生成 192、512、maskable 以及 apple-touch-icon 等尺寸。图标源文件和生成脚本放在 `web/tools/`，在服务器上执行。
   - Service Worker 缓存策略：
     - 静态资源 precache；
     - `/api/*` **一律不缓存**（network-only）；
     - SPA 导航走 network-first，离线时回落到缓存的 index.html，并显示“离线中”提示条。离线时可以浏览已加载的界面，写操作给出明确提示。
   - 有新版本时弹出提示“有新版本，点击刷新”（`registerType: 'prompt'`），不要静默更新。
   - 安装入口：
     - 支持 `beforeinstallprompt` 的浏览器，在设置页显示“安装到桌面 / 主屏幕”；
     - iOS Safari 显示“分享 → 添加到主屏幕”的说明。
3. **推送通知**
   - 在设置页加一个“新邮件通知”开关，与 `/settings.notifications` 双向同步。打开时依次：请求通知权限 → 用 `/push/vapid-key` 订阅 → `POST /push/subscriptions`；关闭时调用 DELETE。
   - Service Worker 处理 push 事件：显示通知（标题为账户名，正文为发件人和主题，带 logo 图标）；点击通知时，聚焦或打开 `/message/{id}`。
   - 权限被拒绝、浏览器不支持、或页面不是 HTTPS 时，给出明确说明（PWA 和推送必须使用 HTTPS，见 `docs/DEPLOY.md`）。
   - 补全 T-20 留下的设置项，与 `/settings` 双向同步：
     - 打开邮件时自动标为已读
     - 默认拦截外部图片
     - 每页条数
     - 非 INBOX 文件夹的轮询间隔
4. **写信页细节**（T-32 审查发现的问题）
   - 手机端，键盘上方的格式工具栏中，“• 列表”被折成两行，“清除”被截断。工具栏改用**图标按钮**（与设计稿一致，同时提供 aria-label 和 title），单行显示，放不下时可以横向滚动。桌面端也统一改成图标。
   - 手机写信页在**键盘弹出时隐藏底部 Tab 栏**，使用 visualViewport 判断。
5. **测试**（vitest）：
   - SSE 事件到 store 的映射，包括 `reset`
   - 不可见时断开、恢复时重连
   - 推送开关的状态机，包括权限拒绝的情况
   - Service Worker 的路由规则：`/api` 不缓存

## 验收标准
- 在服务器上执行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过。注意 lint 中 prettier 的检查也必须通过，上次 ComposeView.vue 的格式问题是我修的。
- 服务器端到端测试：
  - 用 T-42 的镜像，或源码构建的后端，加入 `smail-test-net`。
  - Playwright 验证：bob 发信后，**不刷新页面**，15 秒内新邮件就出现在列表中，未读数加 1。
  - 用 Playwright 的 `context.setOffline(true)` 验证离线壳和“离线中”提示条。
  - 用 Chromium 的 manifest 检查确认应用可安装。
  - Web Push 不需要真的发到推送服务，只需验证订阅请求已经发出，并且后端已记录订阅（`GET` 不到也可以，在报告中说明验证方法）。
  - 只操作自己新发的邮件，结束后清理。
- 截图：
  - `settings-1440` 和 `settings-390`（含通知和安装项）
  - `offline-390`
  - `inbox-1440-newmail`（新邮件浮标）
  - `compose-390-keyboard`（新版工具栏）
- 回复报告，内容包括做了什么、文件清单、服务器的实际输出。**不要执行 git 写操作。**
