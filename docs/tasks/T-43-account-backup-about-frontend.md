# T-43 注册/登录/找回密码、账户资料、备份、关于与更新日志（agy · 前端）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 在服务器执行。只改 `web/` 和 `design/`，不要改 `test/`、后端和文档，不要执行 git 写操作，不要碰 `smail-smoke`。全量验收由 Codex 负责，你只需跑前端流水线并确认通过。

## 背景
后端 T-21 已完成，接口契约以 `api/openapi.yaml` 为准，先按项目现有方式（`npm run gen:api` 或等价脚本）重新生成 `web/src/api/schema.d.ts`，字段不要凭猜测。产品仍为**单用户**。接口要点：
- `GET /setup` → `{ initialized, installKeyRequired }`；`POST /setup` → `{ installKey, username, password, email }`（只能成功一次）。
- `POST /auth/login` → `{ username, password, totpCode? }`（凭据错误提示统一，不要在前端区分原因）。
- `POST /auth/password-reset/request`（`{ username }` 或 `{ email }`，**总是 202**）、`POST /auth/password-reset/confirm`（`{ username 或 email, code, newPassword }`，成功后所有会话失效）。
- `GET/PUT /settings/profile`：`{ username, email, notifyAccountId?, resetAvailable }`，修改需 `currentPassword`。
- `GET/PUT /settings/backup`：`{ passphraseSet, schedule: { enabled, interval: daily|weekly, time, keep }, lastBackup?, lastError? }`，设置口令需当前密码，口令不回显。
- `GET/POST /backups`、`GET /backups/{name}/download`、`DELETE /backups/{name}`：**列表和下载也需要 `X-CSRF-Token` 头**，所以下载要用 fetch 取 Blob 后触发保存，不能用普通 `<a href>`。
- `POST /backups/restore`：multipart，**字段顺序必须是 `currentPassword`、`passphrase` 在前，`file` 在后**；返回 202 `{ restartRequired: true, preRestoreBackup }`。
- `GET /about` → `{ version, commit, builtAt, changelog: [{version, date, sections:[{title, items}]}] }`；`GET /about/update` → `{ checkedAt, latestVersion?, latestCommit?, updateAvailable, releaseUrl?, notes? }`；`GET/PUT /settings/about` → `{ updateCheck }`（环境变量关闭时可能不可改，按契约处理只读状态）。

## 要求

### 1. 初始化（注册）页 `/setup`
- 字段：安装 Key、用户名、密码、确认密码、找回邮箱。
- 说明文字：“安装 Key 在首次启动时生成，可通过 `docker logs smail` 或数据卷中的 `install-key.txt` 查看。”（用 `<code>` 展示命令，文案不要写死容器名以外的路径细节以外的东西。）
- 客户端校验与后端规则一致（用户名 3–32 位 字母数字 `._-`；密码长度；邮箱格式），后端错误逐字段展示。

### 2. 登录页 `/login`
- 改为用户名 + 密码（+ 已开启时的二步验证码，沿用现有流程）。
- 增加“忘记密码？”入口。
- 老实例升级提示：可以在登录页下方用弱提示写“从旧版本升级的实例，默认用户名为 admin”。

### 3. 找回密码页（新路由，如 `/forgot-password`，不走登录守卫）
- 第 1 步：输入用户名或邮箱 → 请求后**一律**显示“如果信息匹配且已配置发信邮箱，验证码已发送到注册邮箱，10 分钟内有效”，不暴露是否存在。
- 第 2 步：验证码（6 位）+ 新密码 + 确认 → 成功后跳登录页并提示“密码已重置，请重新登录”。
- 页面底部说明兜底方式：“若未收到邮件（例如尚未配置发信邮箱），可在服务器执行 `docker exec -it smail /app/smail reset-password --username <用户名>`”。
- 重新发送按钮带 60 秒冷却。

### 4. 设置 · 账户资料（放在设置侧栏“安全”附近或合并入现有安全模块，保持风格一致）
- 用户名、找回邮箱、“系统通知发信账户”（下拉选现有已配置邮箱账户，可选“自动”）；保存时弹窗要求当前密码。
- `resetAvailable=false` 时醒目提示“邮件找回密码当前不可用：请设置找回邮箱并配置至少一个可发信的邮箱账户”。

### 5. 设置 · 备份（新模块 `/settings/backup`）
- 备份口令：未设置时必须先设置（口令 + 确认 + 当前密码），已设置显示“已设置 · 更换”；强调“口令丢失将无法恢复备份，服务器不保存口令”。
- 立即备份按钮；备份列表（名称、大小、时间、来源 手动/定时），下载、删除（二次确认）。
- 定时备份：开关、每天/每周、时间、保留份数；显示最近一次备份时间与 `lastError`。
- 恢复：选择 `.smailbak` 文件 + 备份口令 + 当前密码，二次确认（说明“将先自动备份当前数据，恢复后服务会重启，需重新登录”）；上传显示进度（XHR 或 fetch 流）；收到 202 后进入“正在重启…”状态，轮询 `GET /setup` 或健康接口，恢复可用后跳转登录页。

### 6. 设置 · 关于（新模块 `/settings/about`，排在最后）
- 显示版本、commit 短哈希、构建时间。
- 更新检查：开关；“检查更新”按钮；有新版本时显示新版本号/提交、说明摘要和 `releaseUrl` 外链（新窗口，`rel="noopener noreferrer"`），以及升级命令提示 `docker compose pull && docker compose up -d`。
- 更新日志：按版本折叠列表，最新展开；**纯文本渲染，禁止 `v-html`**。
- 若有新版本，在设置侧栏“关于”项上加小红点（只在设置页内，不打扰主界面）。

### 7. 通用
- 中英文案都要补齐；窄屏（390px）与桌面（1440px），亮暗两种主题都要可用。
- 不要用 `v-html` 渲染任何服务端返回内容。

## 单测（vitest）
- 初始化页：字段校验、提交体包含 installKey/username/email。
- 登录页：提交 username；忘记密码入口。
- 找回密码：请求后总显示统一提示；确认成功跳登录；冷却计时。
- 资料设置：保存需当前密码；`resetAvailable=false` 提示。
- 备份：未设口令时禁用立即备份；下载带 CSRF 头；恢复 multipart 字段顺序（file 最后）；202 后进入重启等待状态。
- 关于：渲染更新日志（无 v-html）；有新版本时显示提示与侧栏红点。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- 截图（用模拟接口，不要访问真实邮箱或 GitHub）：`setup-390`、`login-1440`、`forgot-password-390`、`settings-backup-1440`、`settings-about-1440`（有新版本）、暗色各补一张 `settings-backup-dark-390`。
- 报告中列出改动的文件和安全自检结论。
