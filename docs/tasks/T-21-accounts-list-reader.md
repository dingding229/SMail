# T-21 账户管理页、邮件列表、阅读页、搜索（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。开始前请阅读：
- `docs/CONVENTIONS.md`
- `design/DESIGN.md` 和 `design/prototype/`（inbox、message、accounts）
- `api/openapi.yaml`
- 你在 T-20 写的 `web/` 代码

**禁止在本机运行 npm、node、vite、浏览器**，所有构建、测试和截图都用 `scripts/remote.sh` 在测试服务器上进行。容器名以 `smail-` 开头，结束后清理。

## 背景
- T-20 已审查通过并提交（5facfa0）。
- 后端情况：
  - 账户接口已经可用，包括 providers、detect、accounts 的增删改查、test 和 sync。
  - 文件夹和邮件接口由开发会话在 **T-13** 中**并行实现**。完成前这些接口返回 404，请按契约开发。
  - 开发期间可用 `web/src/mocks/` 下的 mock 数据：用环境变量 `VITE_MOCK=1` 开启，正式构建中默认关闭，**而且 mock 代码不能被打进生产包**。
  - T-13 完成后，我会通知你切换到真实接口联调。

## 范围
只改 `web/`。

## 要做的事
1. **账户管理页 `/accounts`**（真实接口）：
   - **账户列表**：显示色点、名称、邮箱和状态（ok / syncing / error / auth_error，并附 lastError 说明）。每个账户可以“立即同步”“编辑”“删除”，删除需要二次确认，并说明“只删除本地缓存，不影响服务器上的邮件”。
   - **添加账户向导**：
     - 输入邮箱后调用 `/providers/detect`，自动选出服务商预设并填好服务器参数。
     - 预设里有说明的（比如 QQ、163 需要授权码，Gmail 需要应用专用密码）要显示提示和帮助链接，链接取自 providers 数据。
     - 可以展开“高级设置”，手动填写 IMAP/SMTP 的主机、端口、安全方式和跳过证书验证。勾选“跳过证书验证”时显示风险提示。
     - 提供“测试连接”按钮，分别显示 IMAP 和 SMTP 的结果与中文错误。
     - 保存时如果收到 422，要把 TestResult 显示在对应字段旁边。
     - Outlook 和 oauth2 类型显示“OAuth 授权将在后续版本开放”，不能提交。
   - **编辑账户**：名称、颜色（预设色板加自定义 #RRGGBB）、签名、服务器参数、更换密码（留空表示不改）、启用开关。
2. **邮件列表 `/inbox`**（含统一视图、按账户、按文件夹）：
   - **侧栏**：文件夹树（`GET /folders`），显示未读数，点击切换。
   - **列表项**：与设计稿一致，左侧账户色条加账户标签，显示未读圆点、星标、附件图标、发件人、主题、摘要和时间。时间按今天、昨天、本周、更早四档格式化。
   - **加载**：游标分页无限滚动，下拉刷新（手机），加载中显示骨架屏，以及空状态和错误状态。
   - **筛选**：全部、未读、星标、有附件，用 chips 切换。
   - **搜索**：输入后 300ms 防抖调用 `q`，结果页标明“搜索结果”，可以清除。
   - **多选与批量操作**：
     - 多选的入口：桌面端在“⋯”菜单和工具行里，手机端用长按进入；
     - 批量操作：标为已读或未读、星标、归档、删除、移动；
     - 采用乐观更新，失败时回滚并给出 Toast。
   - **手机滑动手势**：左滑露出“归档 / 删除”，右滑标为已读。首次使用时显示一次提示，关闭后用 localStorage 记住，不再出现。
   - **键盘快捷键**（桌面）：j/k 上下移动，o 或 Enter 打开，e 归档，# 删除，s 星标，u 标为未读，/ 聚焦搜索。快捷键列表放进“⋯”菜单。
3. **阅读**：
   - **布局**：桌面在右栏显示当前邮件，平板和手机进入 `/message/:id`。
   - **打开即已读**：受设置项“打开邮件时自动标为已读”控制，默认开启，调用 `PATCH seen:true`。
   - **正文渲染**：
     - HTML 放进 **sandbox iframe**（`sandbox="allow-popups allow-popups-to-escape-sandbox"`，不加 allow-scripts，也不加 allow-same-origin）；
     - 用 srcdoc 注入，并加一段 CSP meta：`default-src 'none'; img-src <当前页面 origin> data:; style-src 'unsafe-inline'`。origin 写成绝对地址，不要用 'self'，因为 sandbox iframe 的 origin 是不透明的。正文里的图片 URL 由后端签名，带 exp 和 sig，不依赖 Cookie；
     - 高度自适应：由父页面量测，不能靠 iframe 里的脚本；
     - 暗色模式下正文保持原样，不要反色，外围容器用浅底。
   - **外部图片**：出现“已拦截 N 张外部图片 / 显示图片”提示条，点击后用 `allowRemoteImages=true` 重新取。
   - **附件**：显示附件卡片，图片和 PDF 可以预览（inline=true），其他类型下载。
   - **工具栏**：回复、全部回复、转发（跳到 `/compose` 并带上参数，写信页本身留到 T-32）、归档、删除、星标、标为未读、移动到…、下载原文（.eml）。
   - **“查看完整会话”**：调用 `/messages/{id}/thread`，最新一封置顶，较早的往来折叠起来，与设计稿一致。
4. **测试**（vitest）：时间格式化、列表的乐观更新与回滚、sandbox iframe 的属性（断言不含 allow-scripts 和 allow-same-origin）、滑动提示只出现一次。

## 验收标准
- 在服务器上执行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过，并确认生产包里没有 mock 代码（例如用 grep 检查 dist）。
- **真实联调**：参照 T-20 的 e2e 做法，在服务器上启动后端，并让后端加入 `smail-test-net`，设置 `SMAIL_ALLOW_LOOPBACK_MAIL=true`。然后用测试邮局账户 `alice@test.local`、密码 `testpass` 走完以下流程：
  - 服务器 `mail.smail.test`，IMAP 993 tls，SMTP 465 tls，开启跳过证书验证；
  - 通过向导添加账户，再编辑账户，最后删除账户。
  - 邮件列表和阅读部分：如果 T-13 已经完成，也一并联调；否则用 mock 截图，并在报告中注明。
- **截图**：放在 `web/screenshots/`。
  - 三种宽度（1440 / 1024 / 390）各截：accounts、添加账户向导、inbox（含数据）、阅读页；
  - inbox 和阅读页另加暗色版本；
  - 另加 `inbox-390-swipe`。
- 回复报告：说明做了什么，附文件清单和服务器实际输出。**不要执行 git 写操作。**
