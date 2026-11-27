# SMail

SMail 是面向个人使用的自托管多邮箱聚合客户端，使用 Go + Vue 3，前端和后端打包在同一个 Docker 镜像中，每个实例由一位管理员使用。

## 主要功能

- **多邮箱收发**：通过 IMAP 同步、SMTP 发送。在统一收件箱查看多个账户，也可按账户浏览、搜索和整理邮件。支持配置 Gmail 和 Outlook OAuth。
- **验证码识别**：从邮件主题和正文提取验证码，支持快速复制和查看有效期。
- **翻译与 AI**：支持邮件翻译，可配置 OpenAI 兼容服务做 AI 总结与结构化信息提取。启用后，主动使用对应功能会将相关邮件内容发送给所选服务。
- **PWA 与 Web Push**：在受支持的浏览器中安装应用并开启新邮件通知。
- **Telegram**：向已绑定的私聊推送收件箱新邮件，支持验证码复制、翻译和 AI 总结按钮，并可通过 Telegram 小程序（TMA）打开邮件。

## 快速部署：使用 Docker Hub 镜像

[Docker Hub 上的 `dingding229/smail`](https://hub.docker.com/r/dingding229/smail) 支持 `linux/amd64` 和 `linux/arm64`。`latest` 方便首次体验；生产环境建议选用已发布的 `sha-<短哈希>` 或完整版本号标签，避免升级时意外切换版本。

### 方式一：`docker run`

在部署主机的新目录中生成密钥和配置。只在首次安装时执行；如果 `.env` 已存在，以下命令不会覆盖它。

```sh
(
  umask 077
  set -C
  key=$(openssl rand -hex 32) || exit 1
  printf 'SMAIL_SECRET_KEY=%s\nSMAIL_BASE_URL=http://localhost:8080\n' "$key" > .env
)
```

然后启动容器。`.env` 提供 `SMAIL_SECRET_KEY` 和 `SMAIL_BASE_URL`，命名卷保存 `/data`，端口只监听宿主机回环地址：

```sh
docker run -d --name smail --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -v smail-data:/data \
  --env-file ./.env \
  --read-only --tmpfs /tmp:rw,nosuid,nodev,noexec,size=64m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true \
  dingding229/smail:latest
```

打开 `http://localhost:8080`，首次访问时设置管理员密码。如果部署在远程主机，可先通过 SSH 端口转发访问。**完成管理员初始化前，不要开放公网访问。** 如需检查容器是否就绪，可执行 `docker exec smail /app/smail healthcheck`。

**将首次生成的密钥单独加密备份，不要提交 `.env`。** 丢失或重新生成密钥后，原来保存的邮箱凭据等加密数据将无法解密。

### 方式二：Docker Compose

在包含仓库 [docker-compose.yml](docker-compose.yml) 的项目根目录操作。首次安装时，从 [.env.example](.env.example) 复制 `.env` 并限制权限；如果已有 `.env`，直接编辑，不要覆盖或更换密钥。

```sh
(umask 077; set -C; cat .env.example > .env)
chmod 600 .env
```

在 `.env` 中填写以下设置。把 `<随机生成>` 替换为 `openssl rand -hex 32` 的输出；生产部署时把 `latest` 替换为已发布的固定标签。

```dotenv
SMAIL_SECRET_KEY=<随机生成>
SMAIL_BASE_URL=http://localhost:8080
SMAIL_BIND_IP=127.0.0.1
SMAIL_IMAGE=dingding229/smail:latest
```

```sh
docker compose pull smail && docker compose up -d --no-build
```

`SMAIL_IMAGE` 指定要拉取的镜像；`--no-build` 避免使用 Compose 文件中的源码构建配置。首次访问和 `docker run` 相同。两种方式任选其一；Compose 默认使用带项目名前缀的命名卷，不会自动接管 `docker run` 的同名逻辑卷。

## HTTPS 与反向代理

公网部署时，建议由反向代理终止 HTTPS，SMail 继续只在本机暴露 HTTP 端口。仓库提供同机部署的 [Caddyfile 示例](deploy/Caddyfile)，默认转发到 `127.0.0.1:8080`。将 `SMAIL_BASE_URL` 设置为浏览器实际访问的 HTTPS 源地址，例如 `https://mail.example.com`，不要附加子路径。

`SMAIL_TRUSTED_PROXIES` 只填写 SMail **实际看到**的可信代理对端 CIDR，多个值用逗号分隔。同机部署时，对端也可能是 Docker 网桥网关，而不是 `127.0.0.1`；不要信任所有地址。PWA 推送上线需要浏览器信任的 HTTPS，并将 `SMAIL_BASE_URL` 设为 HTTPS；Telegram 小程序的「打开邮件」按钮也只有在该变量为 HTTPS 时才会出现。详细步骤见[部署文档](docs/DEPLOY.md#https-与反向代理)。

## 配置 Telegram 推送

1. 在 Telegram 中向 `@BotFather` 创建 Bot，取得 Token。
2. 在 SMail 的 **设置 → Telegram** 中填入 Token、启用并测试连通性。需要代理时，可填写 HTTP 或 SOCKS5 代理地址。
3. 生成一次性绑定码，打开返回的链接，在 Bot **私聊**里发送 `/start <码>`。绑定完成后，Bot 会推送符合逐邮箱开关和免打扰设置的收件箱新邮件。

若 `SMAIL_BASE_URL` 不是 HTTPS，Bot 仍可推送，但不显示小程序的「打开邮件」按钮。

## 升级、备份与恢复

升级前先停止服务并备份完整的 `/data`，再恢复运行或进行升级。不要只复制 SQLite 主文件而遗漏 WAL。将 `SMAIL_SECRET_KEY` 与数据归档分开加密备份；恢复时将数据还原到卷内，并使用**原密钥**启动。不要用 `docker compose down -v` 清理仍需保留的数据卷。

使用预构建镜像时，在 `.env` 中把 `SMAIL_IMAGE` 改为目标标签，再执行：

```sh
docker compose pull smail && docker compose up -d --no-build
```

启动时会自动迁移数据库；需要回滚时，优先还原升级前的数据备份，而不是让旧镜像打开已迁移的数据库。详见[备份与恢复](docs/DEPLOY.md#备份与恢复)和[升级说明](docs/DEPLOY.md#升级与多架构构建)。

## 常用配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SMAIL_SECRET_KEY` | 无，必填 | 32 字节加密密钥，支持 Base64 或 64 字符十六进制。用 `openssl rand -hex 32` 生成。 |
| `SMAIL_BASE_URL` | `http://localhost:8080` | 用户访问的外部源地址，影响安全 Cookie、OAuth 回调和 Telegram 小程序。 |
| `SMAIL_LISTEN` | `:8080` | 容器内 HTTP 监听地址。通常无需修改，宿主机端口用 Compose 变量或 `docker run -p` 调整。 |
| `SMAIL_DATA_DIR` | `/data` | 持久化目录；SQLite 默认数据库为该目录下的 `smail.db`。 |
| `SMAIL_TRUSTED_PROXIES` | 空 | 可信反向代理 CIDR 列表，用逗号分隔。 |
| `SMAIL_SESSION_TTL` | `720h` | 管理员会话有效期，使用 Go 时长格式。 |
| `SMAIL_LOG_LEVEL` | `info` | 可设 `debug`、`info`、`warn` 或 `error`。 |
| `SMAIL_IMAGE` | `smail:local` | Compose 镜像名。使用预构建镜像时设为 `dingding229/smail:<标签>`。 |
| `SMAIL_BIND_IP` | `0.0.0.0` | Compose 的宿主机绑定地址。初次设置或同机反代时建议显式设为 `127.0.0.1`。 |
| `SMAIL_HOST_PORT` | `8080` | Compose 的宿主机端口，映射到容器内 `8080`。 |

全部选项见[配置文档](docs/CONFIG.md)。

## 从源码构建

在项目根目录执行：

```sh
docker build -t smail .
```

[GitHub Actions 工作流](.github/workflows/docker.yml) 构建 `linux/amd64` 和 `linux/arm64` 镜像。`main` 推送发布 `latest` 和 `sha-<短哈希>`；推送符合语义化版本的 `v*` 标签时，还会发布版本号标签（例如 `v1.2.3` 对应 `1.2.3` 和 `1.2`）。PR 只构建，不推送。

Fork 后如需发布自己的镜像，在 GitHub 仓库的 **Settings → Secrets and variables → Actions** 中设置 `DOCKERHUB_USERNAME` 和具有读写权限的 `DOCKERHUB_TOKEN`。可选仓库变量 `DOCKERHUB_IMAGE` 用于指定镜像名；不设则发布至 `<Docker Hub 用户名>/smail`。

## 许可证

本项目使用 [MIT 许可证](LICENSE)。第三方品牌图标的来源与许可见[第三方品牌图标说明](web/THIRD_PARTY_ICONS.md)。
