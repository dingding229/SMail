# T-69 仓库根目录 README（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。仓库已公开在 GitHub `dingding229/SMail`，镜像发布在 Docker Hub `dingding229/smail`（GitHub Actions 自动构建，标签 `latest`、`sha-<短哈希>`，推送 `v*` 标签时另有版本号标签；架构 amd64、arm64）。许可证 MIT。

## 规则
- 只新增 `README.md`（中文），必要时可小改 `docs/DEPLOY.md`、`docs/CONFIG.md`、`docker-compose.yml`、`.env.example` 使其与 README 一致；不要改代码。
- 不要执行 git 写操作；不要碰 `smail-smoke`；**禁止本机编译或测试**，如需验证一律用 `scripts/remote.sh`。
- README 中**不得出现**测试服务器地址、SSH 密钥路径、任何个人邮箱或真实凭据；示例一律用 `mail.example.com`、`<随机生成>` 之类占位。

## 内容要求
1. **简介**：一句话定位（自托管多邮箱聚合，Go + Vue 3，单 Docker 镜像，单管理员）与主要功能列表（多账户 IMAP/SMTP、统一收件箱、验证码识别、翻译、AI 总结、Web Push/PWA、Telegram 推送与 TMA 查看等，以代码实际具备的为准，不要编造）。
2. **快速部署（Docker Hub 镜像）**——主路径，读者照做即可跑起来：
   - `docker run` 一条命令示例（含 `-v smail-data:/data`、端口、必需环境变量 `SMAIL_SECRET_KEY`、`SMAIL_BASE_URL`，以及推荐的 `--read-only --tmpfs /tmp ... --cap-drop ALL --security-opt no-new-privileges:true`）；
   - `docker compose` 示例（基于仓库 `docker-compose.yml`，说明用 `SMAIL_IMAGE=dingding229/smail:<标签>` 拉镜像而非本地构建），建议生产固定 `sha-` 或版本标签；
   - 生成密钥：`openssl rand -hex 32`，强调丢失密钥则已存凭据无法解密，需单独备份。
   - 首次访问设置管理员密码，完成前不要暴露公网。
3. **HTTPS 与反向代理**：简述并链接 `deploy/Caddyfile` 与 `docs/DEPLOY.md`；说明 `SMAIL_TRUSTED_PROXIES`；指出 PWA 推送和 Telegram 内打开邮件（TMA）需要 `SMAIL_BASE_URL` 为 https。
4. **Telegram 配置简述**：在 @BotFather 创建 Bot → 设置页填 Token（可选 HTTP/SOCKS5 代理）→ 生成绑定码并在 Bot 私聊发 `/start <码>`；TMA 按钮仅 https 时出现。
5. **升级、备份与恢复**：`docker compose pull && up -d`；备份 `/data` 与密钥，链接 `docs/DEPLOY.md` 详细步骤。
6. **配置项**：列出最常用的环境变量（名称、默认值、说明），完整列表链接 `docs/CONFIG.md`。所有变量名、默认值必须从代码（如 `internal/config`）和 `docs/CONFIG.md` 核对，不得臆造。
7. **从源码构建**：`docker build -t smail .`；简述 GitHub Actions 工作流 `.github/workflows/docker.yml` 及 fork 后需配置的 `DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN`、可选 `DOCKERHUB_IMAGE`。
8. **许可证**：MIT，第三方品牌图标见 `web/THIRD_PARTY_ICONS.md`。
- 顶部可加 Docker Hub、构建状态、License 徽章（链接用公开地址）。

## 验收
- 文中每条命令、变量名、端口、路径都与仓库现状一致（自行逐条核对，报告中列出核对依据，例如变量出自哪个文件哪一行）。
- 如有时间，在测试服务器用一个**临时**容器（名称 `smail-readme-check`，端口 25031，跑完即删，数据卷也删）按 README 的 `docker run` 示例跑一遍，确认 `/app/smail healthcheck` 通过；不要动 `smail-smoke`。
- 报告：新增/修改的文件、核对清单、临时容器验证结果（含清理确认）。
