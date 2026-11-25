# T-53 端到端（E2E）测试框架 + 同步黑盒测试（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`、`test/TEST_PLAN.md`、`web/tools/e2e-t20.mjs`（agy 在 T-20 做的一次性 e2e 脚本，可以参考）。
**禁止在本机编译、测试或运行浏览器**，一律用 `scripts/remote.sh`。

## 背景
- T-52 已提交（f923206）。你报告的账户接口 400 已补进契约，`contract.sh` 全部通过。
- T-12（同步引擎）和 T-20（前端骨架与登录）已提交。
- 正在并行进行的任务：
  - 开发会话做 T-13（邮件查询与操作 API），会改 `internal/`；
  - agy 做 T-21（账户页、列表、阅读），会改 `web/`。
- 契约有新变化：附件接口和图片代理接口增加了 `exp`、`sig` 签名参数，带有效签名的请求不需要会话 Cookie。T-13 完成后，契约测试要覆盖这一点（见下文第 3 项）。
- **本任务只改 `test/`。**

## 要做的事
1. **E2E 框架** `test/e2e/`：
   - 使用 Playwright Test（TypeScript），在服务器上的 `mcr.microsoft.com/playwright:v1.49.1-noble` 容器里运行。
   - 一键脚本 `test/scripts/e2e.sh` 依次完成：
     - 在 golang 容器里构建后端；
     - 在 node 容器里构建前端（`web/dist`）；
     - 在 `smail-test-net` 网络里启动后端，使用临时数据目录，设置 `SMAIL_WEB_DIR`、`SMAIL_ALLOW_LOOPBACK_MAIL=true`；
     - 运行 Playwright；
     - 清理所有临时容器，名称都以 `smail-` 开头。
   - 定义三个 project：desktop 1440×900、tablet 1024×768、mobile 390×844（开启触摸）。
   - 公共 fixture：完成首次 setup 并登录；用 API 创建测试邮局账户（alice）；等待首次同步完成。
   - 失败时保留 trace 和截图，放到 `test/e2e/results/`，并把这个目录加入 `.gitignore`。改 `.gitignore` 是本任务唯一允许改的 `test/` 以外的文件。
2. **现在就能写的 E2E 用例**：
   - setup → 退出 → 登录 → 修改密码 → 用新密码登录；
   - 输错密码超过限制后显示 429 倒计时；
   - 主题在跟随系统、亮色、暗色之间切换，刷新后保持不变；
   - 三种视口下的外框（侧栏、抽屉、底部 Tab）都正确，页面没有横向滚动。
3. **等前面任务完成后再补的用例**（先写好并标 `test.fixme`，在报告里列出来；我会在 T-13 和 T-21 合入后通知你启用）：
   - 用向导添加账户 → 列表出现邮件 → 打开邮件 → 已读状态同步到服务器（用 `mail-helper.sh assert` 检查）；
   - bob 发信后，前端在 30s 内出现新邮件（后端走 IDLE，此时还没有 SSE，靠前端刷新也可以）；
   - 中文搜索；
   - **XSS 防护**：用一封含 `<script>`、`onerror` 和 `javascript:` 链接的邮件，断言 iframe 里没有任何脚本执行，可以用 `page.on('dialog')` 和 `console` 监听来检测；
   - 外部图片默认被拦截，点击“显示图片”后经代理加载；
   - **签名 URL 契约测试**：没有 Cookie 但带有效 sig 时返回 200，篡改或过期的 sig 返回 403。
4. **测试邮件**：在 `test/seed/` 里新增一封恶意 HTML 测试邮件（XSS 向量 + 外链图片 + cid 内联图片），并让 `mail-helper.sh` 能投递它。**不要改动已有的 12 封样例邮件**。

## 验收标准
- `test/scripts/e2e.sh` 在服务器上，第 2 项的用例在三个视口下全部通过；第 3 项的用例标为 fixme。报告中贴出实际输出。
- `test/scripts/contract.sh` 仍然全部通过。
- 服务器上没有残留的临时容器和网络（报告中贴出 `docker ps -a | grep smail` 的结果）。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
