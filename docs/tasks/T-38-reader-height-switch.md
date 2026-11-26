# T-38 阅读页：正文截断与切换卡顿（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律用 `scripts/remote.sh`。只改 `web/` 和 `design/`，不要改 `test/`。不要执行 git 写操作。**不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷。**

## 现象（用户在真实邮箱中截图）
1. **正文被截断**：一封 TestFlight 通知邮件（HTML）只显示了约 160px，即 `SafeHtmlFrame` 的默认高度，下面的内容被裁掉，阅读栏下方是一大片空白。
   - 推测原因：邮件自带的 `<style>` 或内联样式让 `html` 和 `body`，或者外层容器，使用 `height:100%`，再加上 `overflow:hidden`，有时还带 `!important`。这样容器高度等于 iframe 视口高度，溢出的内容被裁掉，于是 `body.scrollHeight` 测出来也是 160，高度永远不会增长。
2. **切换邮件卡顿**：第一次打开一封邮件时，后端要从 IMAP 拉正文，需要 2 到 3 秒。这段时间阅读栏仍显示上一封邮件，用户以为卡死了。后端提速另有任务 T-18，前端要先把体验做好。

## 要做的
### A. 高度测量要鲁棒（`web/public/frame-helper.js` 和 `SafeHtmlFrame.vue`）
- 在 srcdoc 中**邮件内容之后**再追加一段我们自己的 `<style>`，内容是 `html,body{height:auto!important;min-height:0!important;max-height:none!important}`。选择器要足够强，例如 `html:root` 和 `html:root>body`，确保后出现且特异性不低于邮件里的常见写法。
- `measureHeight` 改为取以下几项的最大值：
  - `documentElement.scrollHeight`；
  - `body.scrollHeight`；
  - `body.getBoundingClientRect().height`；
  - 所有 `overflow` 不是 visible、并且 `scrollHeight > clientHeight` 的元素的 `rect.top + scrollY + scrollHeight`。

  这样，被 100% 高度加 hidden 裁掉的内容也能撑开 iframe。iframe 变高后，100% 容器会跟着变高，最终收敛。
- 防止反馈循环：
  - 用 `requestAnimationFrame` 合并多次上报；
  - 如果连续 5 次上报的高度都在增长，并且每次的增量都等于上一次 iframe 高度的固定比例（说明内容用了 vh 这类单位），就停止继续增长；
  - 上限仍为 40000。
- 安全约束不变：
  - 不加 `allow-same-origin`；
  - CSP 只放行 `/frame-helper.js`；
  - 父页面继续校验 source、type 和 id。
- vitest：补充测量函数的单测。如果需要，把测量逻辑抽成纯函数，在 `web/src/utils/reader.ts` 和 helper 中各保留一份等价实现，或者用测试读取 helper 文本来做。

### B. 切换邮件立即响应（`MailReader.vue` 和 `stores/messages.ts`）
- 点击另一封邮件后，**立即**用列表中已有的摘要数据（主题、发件人、时间、账户标签、头像）渲染头部和工具栏，正文区显示骨架屏。不要继续显示上一封邮件，也不要整栏只显示一个 loading。
- 用请求序号或 AbortController 丢弃过期的响应，避免快速连续切换时，后返回的旧请求覆盖新邮件。
- **预取相邻邮件**：当前邮件加载完成后，在空闲时（`requestIdleCallback`，退化为 `setTimeout`）预取列表中的下一封和上一封，最多同时发 1 个请求，结果放进 store 的详情缓存。不预取的情况：已缓存、离线，或者省流量模式（`navigator.connection.saveData`）。
- 详情缓存采用 LRU，最多 30 封。收到 `message.updated` 或 `message.deleted` 时，相应失效或更新缓存。
- 键盘 j/k 切换时也要走这套流程。
- vitest：
  - 切换时立即显示摘要头部；
  - 过期的响应被丢弃；
  - 预取命中后不再发请求；
  - LRU 淘汰。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- `test/scripts/e2e.sh` 全部通过，只运行，不改 `test/`。
- 自造一封邮件验证高度：外层 `<div style="height:100%;overflow:hidden">` 包着 2000px 高的内容，同时带 `<style>html,body{height:100%!important}</style>`。确认 iframe 高度大于等于 2000，并且没有出现第二个滚动条。截图 `reader-v2-tall-overflow-1440`。可以通过 `scripts/remote.sh` 在服务器上的隔离环境中构造，不要写入真实邮箱。
- 截图 `reader-switch-skeleton-1440`：切换瞬间的骨架屏状态。
- 回复报告时附上安全自检：iframe 的 sandbox 和 CSP 与 T-37 相同，没有变化。
