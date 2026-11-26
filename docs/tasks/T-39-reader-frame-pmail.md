# T-39 正文 iframe 改为 PMail 方式（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律用 `scripts/remote.sh`。只改 `web/` 和 `design/`。不要执行 git 写操作，也不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷。验收由 Codex 执行，你只需跑前端流水线，确认能通过即可。

## 背景
- 用户在 Chrome 中打开真实邮件时，正文被截断在 160px。控制台显示 `frame-helper.js net::ERR_BLOCKED_BY_CLIENT`：浏览器插件拦截了 iframe 内的辅助脚本，导致无法上报高度。
- 用户要求改成与 PMail 相同的显示方式。参考代码：`/Volumes/SSD/项目/pmail/src/web/src/features/mail/SandboxedHtmlFrame.tsx`（只读参考，不要修改）。

## PMail 方式（照此实现）
1. **sandbox 改为 `allow-same-origin allow-popups allow-popups-to-escape-sandbox`，绝对不能包含 `allow-scripts`**。iframe 内不能运行任何脚本；正因为没有脚本，才可以安全地使用同源。
2. srcdoc 里**不再引用任何脚本**，CSP 改为：`default-src 'none'; style-src 'unsafe-inline'; img-src {origin} data: cid: blob:; font-src data:`。保留 `<base target="_blank">`，并加上 `<meta name="referrer" content="no-referrer">`。
3. **高度由父页面测量**：在 iframe 的 `load` 事件中读取 `iframe.contentDocument` 里 `body.scrollHeight`、`documentElement.scrollHeight` 的最大值，下限 120，再加 8。然后对 `doc.body` 挂 ResizeObserver，用 rAF 合并后重新测量；图片的 load 和 error 事件也要触发重测。卸载组件或重建 iframe 时，断开观察器。
4. **智能暗色和引用折叠改由父页面执行**：把 `web/public/frame-helper.js` 中的颜色转换（applySmartDark）和引用折叠逻辑，移到 `web/src/utils/reader.ts`（或新文件），在 load 后由父页面直接作用于 `contentDocument`。规则、阈值和效果保持不变。引用折叠的展开按钮，由父页面绑定 onclick（参考 PMail 绑定复制按钮的写法），展开后重新测量高度。
5. **删除**以下内容：
   - `web/public/frame-helper.js`；
   - `vite.config.ts` 中的 `__FRAME_HELPER_VERSION__` define，以及 `env.d.ts`、eslint 配置里对应的声明；
   - `validateFrameHeightMessage`、postMessage 监听，以及 T-38 的高度反馈锁；
   - 规划者刚加的“辅助脚本被拦截”兜底逻辑：`frameHelperState`、`FRAME_HELPER_TIMEOUT_MS`、`is-fallback`、`frame-helper-blocked` 提示。

   保留并移植 T-38 的高度测量补强，在父页面实现：
   - 计入 `overflow` 不为 visible、且 `scrollHeight > clientHeight` 的元素；
   - srcdoc 末尾的 `html:root,html:root>body{height:auto!important…}` 覆盖样式继续保留。
6. 其余行为保持不变：
   - 外部图片拦截与签名代理；
   - 暗色原样模式的白色信纸；
   - 宽表格允许横向滚动；
   - 正文区域不出现第二个竖向滚动条（body 的 overflow-y 设为 hidden，与 PMail 一致）。

## 单测（vitest）
- sandbox 恰好是这三个令牌，并且不含 `allow-scripts`；srcdoc 中没有 `<script`；CSP 不含 `script-src`。
- 在 load 后按 contentDocument 测量高度：jsdom 下用 mock 的 scrollHeight 验证。
- 智能暗色和引用折叠函数作用在给定的 Document 上，迁移原有用例。
- 删除已经没有意义的高度消息校验测试。

## 验收（你这边只需跑这一条，其余交给 Codex）
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- 报告里列出改动的文件，以及安全自检结论：没有 `allow-scripts`、iframe 内没有任何脚本、邮件里的内联脚本和 onerror 无法执行。
