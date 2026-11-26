# T-37 阅读页改版：正文高度自适应、智能暗色、头部与操作（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 执行。
只改 `web/` 和 `design/`。

## 背景
- T-36 已审查（前端流水线通过，55 项单测）。
- 用户在真实邮箱冒烟测试中指出阅读页的四类问题，并确认了改版方向：
  1. **正文高度不对**：下方有大片空白，或者被截断。原因是 `SafeHtmlFrame.vue` 不测量真实内容，只按文本长度估算，而且封顶 1600px。
  2. **正文外框和排版**：正文被包在灰边框卡片里，显得拥挤。
  3. **暗色模式**：HTML 正文仍是大白底。
  4. **头部信息和操作**：收件人、抄送等信息不全；没有“全部回复”和“转发”按钮。
- 契约：`Settings` 新增 `htmlDarkMode`（`smart` | `original`，默认 `smart`），后端已实现。
- **不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷**。

## 已确认的设计（2026-11-26，用户确认）

### 1. 正文高度按实际内容自适应（P1）
- **在 iframe 里运行我们自己的辅助脚本**，测量内容高度后通知父页面。安全约束如下，缺一不可：
  - sandbox 设为 `allow-scripts allow-popups allow-popups-to-escape-sandbox`。**绝对不能加 `allow-same-origin`**，iframe 必须保持 opaque origin。
  - 辅助脚本放在静态文件 `web/public/frame-helper.js`，由 srcdoc 用 `<script src="{origin}/frame-helper.js">` 引入。
  - iframe 内 CSP meta 的 `script-src` **只允许这一个完整 URL**，例如 `script-src https://host/frame-helper.js`。不允许 `'unsafe-inline'`，也不允许 `'unsafe-hashes'`。这样即使邮件里残留了内联脚本或事件属性，也执行不了。
  - 页面自身的 CSP（`script-src 'self'`）会被 srcdoc 继承。同源静态文件同时满足两层 CSP，**不需要改后端的响应头**。请验证没有 CSP 违规（E2E 会监听 `securitypolicyviolation`）。
  - 辅助脚本用 ResizeObserver 监听 `document.documentElement`，在图片加载完成和尺寸变化时，调用 `parent.postMessage({type:'smail-frame-height', id, height}, '*')`。
  - 父页面必须校验 `event.source === iframe.contentWindow`，校验 type 和 id，高度限制在 80 到 40000 之间。不能信任 message 里的其他任何字段。
  - 正文区域不出现第二个滚动条，由阅读栏统一滚动。宽表格允许在正文内横向滚动。
- 删掉现有的估算逻辑和 1600px 上限。

### 2. 正文外框与排版
- 去掉正文外面的灰边框卡片。正文直接放在阅读栏内，和头部对齐，左右留白与头部一致。
- HTML 邮件保持原有宽度（大多数营销邮件自己会居中到 600px），不再额外加内边距把它挤小。
- 纯文本邮件：
  - 不再用 `<pre>` 等宽字体，改用正文字体，行高 1.7，最大宽度约 72 个汉字；
  - 保留换行和空行；
  - 自动把 `http(s)://` 和 `mailto:` 链接转成可点击的链接（`target=_blank rel="noopener noreferrer"`），其他协议一律不转；
  - 以 `>` 开头的连续引用行、以及“-----原始邮件-----”或“On ... wrote:”之后的内容，默认折叠成“显示引用内容 …”。
- HTML 邮件中的引用：由辅助脚本识别 `.gmail_quote`、`blockquote[type=cite]`、`#divRplyFwdMsg` 及其之后的内容，在 iframe 内折叠，并提供“…”展开按钮（在 iframe 内处理点击，展开后重新上报高度）。这项为 P2，实在做不稳可以只做纯文本的。

### 3. 智能暗色（用户选择“智能暗色”）
- 规则：
  - 纯文本邮件始终跟随主题。
  - HTML 邮件：当 `htmlDarkMode=smart` 且当前是暗色主题时，由辅助脚本做颜色转换：
    - 浅色背景（亮度 > 0.6）换成暗色表面色；
    - 深色文字（亮度 < 0.4）换成浅色文字；
    - 中等亮度、饱和度高的颜色块（按钮、品牌色块）保持不变，保证文字和它之间仍有足够对比度；
    - 图片、背景图和 SVG 都不动；
    - 设置 `color-scheme: dark`。
  - 是否转换，由父页面在 srcdoc 的 `<html data-smail-dark="1">` 上声明，辅助脚本读取这个属性。切换后重建 iframe。
- 工具栏有一个“暗色正文”开关，只在暗色主题下显示。切换后写入 `htmlDarkMode` 设置，以后都按这个选择显示，并显示 toast“已切换为原样显示”（或对应文字）。
- `original` 模式：HTML 邮件放在白色信纸上，四周加 12px 留白和圆角，与暗色背景区分开。
- 用 3 类邮件验证效果：白底营销邮件、深色品牌邮件、只有文字的 HTML 邮件。

### 4. 头部信息与操作
- **工具栏**：
  - 左侧：回复（主按钮）、全部回复、转发，路由 `mode` 分别为 `reply`、`replyAll`、`forward`，写信页已支持；
  - 右侧：归档、删除、星标、更多。更多里包括：移动到、标为未读、查看原文（`/messages/{id}/raw`）、打印。
  - 窄屏时文字按钮只显示图标并加 aria-label；手机端改成底部操作栏。
- **头部**：
  - 主题；
  - 头像（与列表 v2 的规则一致）；
  - 发件人名称和地址；
  - 右侧显示时间（今天显示时分，悬停显示完整时间）和账户标签。
- **收件人折叠成一行**：
  - 默认显示“发给 我、另外 N 人 ▾”。收件人中与当前账户地址相同的，显示为“我”。
  - 展开后完整列出：发件人、收件人、抄送、密送（只在已发送邮件中显示）、回复地址（Reply-To 与发件人不同时）、完整日期。
  - 每个地址可以点击，点击后打开写信页，并把该地址填入收件人。
- **附件放在正文下方**（用户选择）：
  - 显示文件类型图标（pdf、图片、文档、表格、压缩包、其他）、文件名和大小；
  - 图片附件显示缩略图（通过签名 URL）；
  - 支持预览和下载，保留现有的预览弹窗。
- 保留外部图片拦截提示条、验证码卡片（T-36）和已有的签名 URL 机制。

## 验收
- 在服务器上运行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过。
- 在服务器上运行 `test/scripts/e2e.sh`，全部通过，CSP 违规为零（只运行，不要改 `test/`）。如果选择器失效，在报告中列出来。
- vitest 单测：
  - 高度消息的来源校验，伪造的 source、type、id 都要被拒绝；
  - 链接自动识别，`javascript:` 和 `data:` 不能被转成链接；
  - 引用折叠；
  - 收件人折叠与“我”的识别；
  - 附件类型图标映射。
- **安全自检**，写进报告：
  1. 在一封正文里带内联脚本和 `onerror` 的邮件中（可以用 `test/seed/xss.eml`），浏览器控制台不能有任何脚本执行，只能有 CSP 违规的报告。
  2. 在 iframe 里访问 `parent.document` 会抛出跨域异常。
  3. 伪造一条高度消息，父页面会忽略它。
- 截图（亮色和暗色）：
  - `reader-v2-html-1440`：选一封长 HTML 营销邮件，正文高度完整，没有大片空白；
  - `reader-v2-html-dark-smart-1440` 和 `reader-v2-html-dark-original-1440`；
  - `reader-v2-plain-1440`：要包含引用折叠和链接；
  - `reader-v2-recipients-expanded-1440`；
  - `reader-v2-390`。
- 更新 `design/DESIGN.md`：把“已确认设计决策”第 8 条写成“阅读页 v2”。
- 回复报告，不要执行 git 写操作。
