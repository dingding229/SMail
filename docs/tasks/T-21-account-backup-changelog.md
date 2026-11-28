# T-21 零配置启动、用户名登录、邮件找回密码、备份恢复、更新日志（Codex 开发 · 后端）

**项目根目录：`/Volumes/SSD/项目/SMail`**（Go 后端 + Vue 3 前端，单 Docker 镜像，**仍为单用户**）。

## 通用规则（必须遵守）
- **禁止在本机编译或测试**，一律通过 `scripts/remote.sh go '…'`、`test/scripts/*.sh` 在测试服务器执行。
- 只改 `internal/`、`cmd/`、`api/openapi.yaml`、`docs/`、`README.md`、`docker-compose.yml`、`.env.example`、`Dockerfile`、`.github/workflows/`、`CHANGELOG.md`（新建），以及对应的 `test/contract/`。**不要改 `web/`**（前端另行派单）。
- 不要执行 git 写操作；不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷；测试中不访问真实邮箱、真实 SMTP、真实 GitHub，一律用本地假服务。
- 中文注释、错误信息和报告。日志不得记录密码、密钥、安装 Key、重置码、备份口令。

## 用户已定的产品决策
1. **不设环境变量也能启动**；`docker-compose.yml` 直接使用 Docker Hub 的 `dingding229/smail:latest`。
2. **用户名 + 密码登录**；注册（首次初始化）必须提供**安装时生成的 Key**。仍然只有一个用户，注册只能成功一次。
3. **找回密码用邮件验证码**。
4. **备份：一键下载 + 定时备份 + 上传恢复**。
5. **更新日志：镜像内置 CHANGELOG + 联网检查新版本并提示**。

## 要求

### 1. 零配置启动
- `SMAIL_SECRET_KEY` 改为可选：未设置时，首次启动在数据目录生成 32 字节随机密钥并写入 `/data/secret.key`（0600，原子写入），以后启动读取；设置了环境变量则以环境变量为准。两者都有且不一致时**拒绝启动**并给出中文说明（避免误用错密钥导致数据无法解密）。启动日志只说明密钥来源，不输出内容。
- `SMAIL_BASE_URL` 未设置时保持默认 `http://localhost:8080`，并在启动日志提示公网部署需设置。核对其他必填项，确保全部有安全默认值。
- `docker-compose.yml`：`image: dingding229/smail:latest`；去掉强制 `env_file`（改为可选，例如 `env_file: [{path: .env, required: false}]`，注意 Compose 版本兼容性，不兼容就改用 `environment` 中带默认值的变量）；保留 `build` 段供源码构建但不影响 `docker compose up -d` 直接拉镜像；端口默认仍可用。目标：**空目录里只放 `docker-compose.yml`，`docker compose up -d` 即可跑起来**。
- 同步更新 `README.md`、`docs/DEPLOY.md`、`docs/CONFIG.md`、`.env.example`：说明自动密钥及其备份（备份包会包含它，见第 4 节），环境变量变为可选。

### 2. 安装 Key 与用户名登录
- 安装 Key：未初始化时，启动生成一次性安装 Key（足够长的随机串，如 24 字符 base32 分组），只存哈希；明文写入 `/data/install-key.txt`（0600），并在**启动日志醒目打印**（这是例外，因用户需要从 `docker logs` 获取；初始化完成后不再打印，并删除该文件、作废哈希）。重启时若仍未初始化，复用同一 Key 不重新生成。
- 注册：`POST /setup` 改为 `{ installKey, username, password, email }`。
  - username：3–32 位，字母数字 `._-`，不区分大小写唯一；email：用于找回密码，格式校验；
  - installKey 常数时间比较，失败计数限速（如每 IP 每 15 分钟 10 次），错误信息不区分“Key 错”和其他原因之外的细节；
  - `GET /setup` 返回 `{ initialized, installKeyRequired: true }`，不泄露 Key 文件路径以外的信息（可返回提示文字“在容器日志或 /data/install-key.txt 中查看”）。
- 登录：`POST /login` 改为 `{ username, password, totpCode? }`；用户名比较不区分大小写；保留现有 TOTP、会话、CSRF、限速语义。错误信息统一“用户名、密码或二步验证码错误”。
- **已有实例迁移**：新增迁移；已初始化的老实例没有用户名，迁移时设默认用户名 `admin`、邮箱为空；登录页需知道这一点——在报告中说明，并在 `GET /setup` 或登录失败提示中不泄露用户名。老实例首次登录后应能在设置中修改用户名和邮箱。
- 新增 `GET/PUT /settings/profile`（`{ username, email }`），修改需验证当前密码。

### 3. 邮件验证码找回密码
- `POST /auth/password-reset/request` `{ username 或 email }`：
  - 无论用户是否匹配、是否可发送，**统一返回 202**（防枚举）；
  - 匹配且已设置邮箱时，生成 6 位数字重置码（只存哈希，10 分钟有效，最多尝试 5 次，新码作废旧码），通过 SMail 中**已配置的发信账户**（优先用户在设置里选的“系统通知发信账户”，未选则用第一个可用 SMTP/OAuth 账户）发送到注册邮箱；邮件为纯文本中文模板，不含链接；
  - 请求限速（每 IP、每用户各自限速，例如 15 分钟 5 次）。
- `POST /auth/password-reset/confirm` `{ username 或 email, code, newPassword }`：成功后修改密码、**作废全部会话**，如开启 TOTP 则保留 TOTP（重置后登录仍需二步验证）。
- 设置：`/settings/profile` 增加可选 `notifyAccountId`（系统通知发信账户），以及 `GET /settings/profile` 返回 `resetAvailable`（是否有邮箱且有可用发信账户），供前端提示。
- **兜底**（防止没有发信账户时被锁死）：新增容器内命令 `/app/smail reset-password --username <名>`，交互读取或 `--password-stdin` 读取新密码，作废全部会话。README 中说明 `docker exec -it smail /app/smail reset-password ...`。

### 4. 备份与恢复
- 备份包内容：SQLite 一致性快照（`VACUUM INTO` 或备份 API，不能直接复制正在写入的文件）+ 加密密钥 + 必要的元数据（版本、迁移号、创建时间）。缓存类可重建数据不备份（列出取舍）。
- **备份包必须加密**：用户在备份设置里设置备份口令（只存校验用哈希/派生参数，不存明文；未设口令不能备份）。加密用 scrypt/argon2id 派生 + AES-256-GCM 流式分块，文件扩展名 `.smailbak`，带格式版本号。
- 接口：
  - `GET/PUT /settings/backup`：`{ passphraseSet, schedule: { enabled, interval: daily|weekly, time, keep }, lastBackup?, lastError? }`；设置口令需当前登录密码确认。
  - `POST /backups`：立即生成一份，存入 `/data/backups/`。
  - `GET /backups`：列表（文件名、大小、时间、来源 手动/定时）。
  - `GET /backups/{name}/download`：下载（名称严格校验，防路径穿越）；`DELETE /backups/{name}`。
  - `POST /backups/restore`：上传 `.smailbak` + 口令（流式、大小上限可配置，默认 2GB，落到 `/data` 内临时文件，不用 /tmp 64MB 的 tmpfs）。校验通过后：备份的迁移号不得新于当前程序；恢复操作先自动给当前数据做一份备份，然后原子替换数据库与密钥，**作废全部会话**，后台任务（同步、推送、Telegram）安全停止后重新加载；如进程内热替换太复杂，可以写入待恢复标记后由进程自行优雅退出、容器 `restart` 后在启动阶段应用——选定方案在报告中说明，前端需要知道“恢复后需重新登录/等待重启”。
- 定时备份：后台调度，失败记录 `lastError`，按 `keep` 轮转删除最旧的定时备份（手动备份不自动删）。
- 备份、恢复、下载都要求已登录 + CSRF；恢复额外要求当前密码。

### 5. 更新日志与新版本检查
- 新建仓库根目录 `CHANGELOG.md`（中文，Keep a Changelog 风格），根据 `git log` 整理已有历史，当前未发布内容放在 `## [未发布]`，本次功能也写进去。
- 构建时把 CHANGELOG 和构建信息嵌入二进制：`go:embed` 或构建复制；`Dockerfile`、工作流增加 `COMMIT`（完整 sha）与构建时间参数，`VERSION` 在 main 分支构建时用 `main-<短sha>` 之类可读值（检查 `docker.yml` 中 metadata 的 version 输出实际为何，按需调整）。
- `GET /about`：`{ version, commit, builtAt, changelog: [{version, date, sections:[{title, items:[...]}]}] }`（后端解析 Markdown 为结构化数据，前端不渲染 HTML）。
- `GET /about/update`：联网检查 GitHub `dingding229/SMail`——优先最新 Release（tag），没有 Release 时比较 main 分支最新提交与当前 commit；返回 `{ checkedAt, latestVersion?, latestCommit?, updateAvailable, releaseUrl?, notes? }`。走 `internal/netguard`，超时、响应体上限，结果缓存 6 小时，失败返回错误但不影响其他功能。仓库地址可用 `SMAIL_UPDATE_REPO` 覆盖，`SMAIL_UPDATE_CHECK=false` 可关闭（默认开启）。
- 在设置中也可开关：`GET/PUT /settings/about` `{ updateCheck: bool }`（与环境变量的优先级在文档写清）。

### 6. 契约与测试
- 所有新接口、改动的请求体、错误码写入 `api/openapi.yaml`。
- 单测与契约测试至少覆盖：
  - 无环境变量启动生成 `secret.key`、重启复用、环境变量与文件不一致拒绝启动；
  - 安装 Key：错误 Key 拒绝、限速、成功后作废与文件删除、重复注册 409；老实例迁移后可用 `admin` 登录；
  - 用户名不区分大小写登录、错误信息不区分原因；
  - 找回密码：统一 202、限速、码过期/错误次数/新码作废旧码、成功后会话全部作废、用假 SMTP 断言邮件内容不含链接；无发信账户时不发送；`reset-password` 命令；
  - 备份：无口令拒绝、口令错误拒绝、篡改检测、路径穿越拒绝、恢复后数据与密钥一致且旧会话失效、迁移号更新的备份被拒、定时轮转只删定时备份；
  - 更新检查：用假 GitHub 服务覆盖有 Release、无 Release 比较提交、超时、缓存、关闭开关；CHANGELOG 解析。

## 验收（你这边跑完再报告）
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过（报告 `GO_EXIT=$?`）。
- `test/scripts/contract.sh` 全部通过。
- 在测试服务器用临时容器（名称 `smail-zeroconf-check`，端口 25032，跑完即删，数据卷也删）：空目录只放新的 `docker-compose.yml`（项目名、卷名加 `smail-zc` 前缀，端口改 25032）验证零配置启动、日志可见安装 Key、健康检查通过。由于 Docker Hub 上的 latest 还没有新代码，验证时先在服务器构建 `smail:zc-check` 并用 `docker compose` 的 override 或 `SMAIL_IMAGE` 指向它（若 compose 中保留了 `${SMAIL_IMAGE:-dingding229/smail:latest}` 写法），镜像用完也删除。
- 报告：接口清单与字段说明（供前端）、迁移、恢复方案、备份格式、安全措施、文档改动、临时容器验证与清理确认。
