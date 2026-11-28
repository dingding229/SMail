# SMail 部署

SMail 的容器同时提供 Web 界面和 API。容器以 UID/GID `65532:65532` 运行，只持久化 `/data`，容器内端口为 `8080`。

## 快速开始

只需 Docker 和 Compose 2.24.0 或更新版本。将 `docker-compose.yml` 放到空目录，然后执行：

```sh
docker compose up -d
docker compose logs smail
```

默认拉取 `dingding229/smail:latest` 并对外开放 `0.0.0.0:8080`（只想本机访问可设 `SMAIL_BIND_IP=127.0.0.1`）。打开 `http://localhost:8080`，用启动日志或 `/data/install-key.txt` 中的一次性安装 Key 设置管理员用户名、密码和找回邮箱。注册必须使用安装 Key，请尽快完成初始化，不要分享包含安装 Key 的日志。老实例默认用户名为 `admin`，原密码与 TOTP 不变。

`.env` 可选；通常只在设置外部 HTTPS 地址、调整监听或固定镜像标签时创建。首次启动会生成或保存 `/data/secret.key`（`0600`）。老实例必须保留原 `SMAIL_SECRET_KEY`；若文件与环境变量不一致，停止启动而不改写密钥。

健康检查可执行 `docker compose exec -T smail /app/smail healthcheck`。无法使用邮件找回密码时，使用 `docker compose exec smail /app/smail reset-password --username admin`；改用实际用户名。配合 `--password-stdin` 可从标准输入读取密码，避免将密码放进命令行参数。重置会注销全部会话，保留已生效的 TOTP。

## HTTPS 与反向代理

跨设备使用 PWA 和浏览器推送时，请使用浏览器信任的 HTTPS；不要把本机 `localhost` 的开发例外当作部署方案。仓库附有 [Caddyfile](../deploy/Caddyfile)，适用于 Caddy 和 Docker 在同一台主机的情况：

- 让 Caddy 的域名指向部署主机，开放 Caddy 的 HTTPS 端口，按示例设置 `SMAIL_DOMAIN`，或直接把示例域名替换为实际域名。
- 在 `.env` 中设 `SMAIL_BIND_IP=127.0.0.1`、`SMAIL_BASE_URL=https://你的域名`，并把 `SMAIL_PUSH_SUBJECT` 设为可联络的邮箱或 HTTPS 地址。Caddy 示例转发到 `127.0.0.1:8080`；改宿主机端口时要同时调整上游地址。
- `SMAIL_TRUSTED_PROXIES` 填 SMail **实际看到**的代理对端地址或 CIDR。宿主机 Caddy 转发到 Docker 发布端口时，对端可能是 Docker bridge 网关，而不是 `127.0.0.1`。可用下列命令查看默认网络的网关，再按实际拓扑配置，例如 `172.18.0.1/32`。如果 Caddy 是另一个容器，优先信任其固定地址；不要把整个用户网络或 `0.0.0.0/0` 标为可信。

  ```sh
  docker inspect --format '{{range .NetworkSettings.Networks}}{{println .Gateway}}{{end}}' "$(docker compose ps -q smail)"
  ```

- 示例覆盖由客户端自带的 `X-Forwarded-For`，并禁用 Caddy 响应缓冲。若 Caddy 还位于其他代理后面，按实际拓扑重新配置可信代理链。代理读超时须大于 SSE 的 25 秒心跳间隔。

改动 `.env` 后执行 `docker compose up -d` 以重建服务。HTTPS 应在代理处终止；不需要在容器内配置证书。

## 备份与恢复

- 优先使用设置页生成 `.smailbak`：它包含一致性 SQLite 快照、实例密钥和版本信息，由独立口令加密。备份口令不保存在服务器，遗失后无法解密。下载后应移到独立介质，但不要把口令与文件放在一起。
- 定时备份用 UTC，每日或每周一按设置时间执行，同一日期至多一次；只清理超出保留数的定时备份。成功上传会先生成当前实例的保护备份，再写待恢复标记并优雅退出；容器在重启时完成替换。若没有自动重启策略，请手动启动容器。恢复后重新登录；如果用了显式的 `SMAIL_SECRET_KEY`，它必须与备份中的密钥匹配。

- 备份完整的 `/data`，包括 SQLite 数据、缓存和尚未使用的上传。建议先停止 SMail，避免只复制主数据库而遗漏 WAL 或正在写入的文件。不要在备份期间执行 `docker compose down -v`。
- 手工归档包含 `/data/secret.key`，文件本身**未加密**，必须保护或另行加密。使用环境变量显式设置密钥时，请另外备份原配置，并避免把明文 `.env` 与归档放在一起。
- 可在部署主机上用临时容器生成归档。以下命令用同一 UID 读取挂载，归档写到当前目录：

  ```sh
  cid=$(docker compose ps -q smail)
  docker compose stop smail
  umask 077
  docker run --rm --network none --user 65532:65532 --volumes-from "$cid":ro \
    debian:12-slim tar -C /data -czf - . > smail-data.tar.gz
  docker compose start smail
  ```

  恢复时先停服务，把归档还原到数据卷，确保 `/data` 对 `65532:65532` 可读写，再带原密钥启动。若自定义 SQLite 路径位置不在 `/data`，需要同时备份该路径。

## 升级与多架构构建

升级前先做备份。预构建镜像通过更新 `.env` 的 `SMAIL_IMAGE` 固定到目标版本，执行 `docker compose pull smail && docker compose up -d --no-build`；源码部署则切换到目标源码后执行 `SMAIL_IMAGE=smail:local docker compose up -d --build`。容器启动时自动迁移数据库；如果新版本改了数据库结构，不要直接用旧二进制打开新数据库，必要时从升级前的备份恢复。

版本可以用 `--build-arg VERSION=...` 注入，二进制和 OCI 标签使用同一值。发布构建可用 `make image VERSION=<版本> SOURCE=<源仓库地址>`；不指定版本时，`make image` 从带 Git 元数据的发布源码取得 `git describe`，没有元数据则使用 `dev`。直接运行 `docker build` 时，`.git` 不进入构建上下文，未显式传入 `VERSION` 就使用 `dev`。设置 `SOURCE`（Compose 用 `SMAIL_SOURCE`）可把默认的源占位标签替换成实际仓库地址。

在具备 Docker Buildx 的构建主机，可以交叉编译并把两种架构推到有权限的镜像仓库：

```sh
docker buildx build --platform linux/amd64,linux/arm64 \
  --build-arg VERSION="$VERSION" --build-arg SOURCE="$SOURCE" \
  -t "$IMAGE" --push .
```

只为 arm64 导出到本机 Docker 时，使用 `--platform linux/arm64 --load`，并设对应镜像标签；运行验证需要 arm64 主机或可用的模拟环境。项目工作区的构建和测试仍须通过 `scripts/remote.sh` 在约定的测试服务器执行。

## 常见问题

- **启动提示密钥无效**：`SMAIL_SECRET_KEY` 解码后必须正好是 32 字节。新部署可用 `openssl rand -hex 32`；升级或恢复要用原密钥。
- **数据目录不可写**：使用绑定目录时，确保挂载不是只读，并在宿主机为容器 UID/GID 授权，例如 `sudo chown -R 65532:65532 /你的/数据目录`。有用户命名空间映射时，按映射后的宿主机 UID/GID 授权。不要靠把 SMail 改为 root 来绕过权限。
- **Gmail 登录失败**：个人账户通常需要开启两步验证，并在 Google 账户中生成应用专用密码，用它替代普通密码。能否生成由账户或组织策略决定。
- **QQ 或 163 登录失败**：在邮箱网页版开启相应的 IMAP/SMTP 服务，使用服务商生成的授权码，而非网页登录密码。163 必须开启 IMAP，添加时选择 163 预设以应用其 IMAP 客户端兼容设置。
- **登录后仍显示未登录**：检查 `SMAIL_BASE_URL` 与浏览器的实际协议一致。配置为 HTTPS 时使用 Secure Cookie，不能再通过裸 HTTP 访问来验证登录。

## 配置 Outlook / Gmail OAuth

先将 `SMAIL_BASE_URL` 配置为浏览器实际访问的外部 HTTPS 地址。Google 和 Microsoft 均允许 `http://localhost` 回调，可通过 SSH 隧道测试，例如 `http://localhost:8080/api/v1/oauth/outlook/callback`。除本地回环例外外，部署回调使用 HTTPS。以下以 `https://mail.example.com` 为例，替换成自己的地址。授权期间使用同一个浏览器会话，不要退出 SMail 或切换部署主机；授权请求有效期为 10 分钟，服务重启后请重新发起。不要把 Client Secret 写入源码、截图或日志；反向代理也应避免在 OAuth 回调的访问日志中记录查询串（其中含一次性授权码）。

### Google Cloud Console

1. 创建项目，在 Google Auth Platform 中配置品牌信息与 OAuth 同意屏幕。个人自用可将受众设为「外部」、发布状态保持「测试」，并在「测试用户」中添加自己的 Google 账户。
2. 在客户端页面创建「Web 应用」OAuth 客户端。将 `https://mail.example.com/api/v1/oauth/gmail/callback` 加入「已获授权的重定向 URI」。
3. 在数据访问设置中添加 `https://mail.google.com/`，用于 IMAP/SMTP；此权限属于受限 scope，不适合未经验证就公开给其他用户使用。SMail 也请求 `openid email` 以识别授权邮箱。
4. 在 SMail 设置中保存 Client ID 和 Client Secret，或分别设为 `SMAIL_GMAIL_CLIENT_ID` 与 `SMAIL_GMAIL_CLIENT_SECRET`。外部应用在「测试」状态使用该邮件权限时，refresh token 会在 7 天后过期，届时需要重新授权。个人长期使用且账户允许时，建议改用 Google 应用专用密码。

### Microsoft Entra ID（Azure 应用注册）

1. 在 Microsoft Entra 管理中心进入「应用注册」→「新注册」。如需同时支持 Outlook.com/Hotmail 与工作或学校账户，选择组织目录账户和个人 Microsoft 账户，并使用 `SMAIL_OUTLOOK_TENANT=common`。仅个人账户用 `consumers`，仅组织账户用 `organizations`，单租户注册用租户 UUID。
2. 在「身份验证」中添加「Web」平台，登记 `https://mail.example.com/api/v1/oauth/outlook/callback`（不要登记为 SPA 回调）。在「证书和机密」中创建客户端密钥，保存其**值**，不要使用密钥 ID。
3. 在「API 权限」中添加 Office 365 Exchange Online 的**委托权限** `IMAP.AccessAsUser.All` 和 `SMTP.Send`（不是应用程序权限）。确认同意范围还包括 `offline_access`、`openid` 和 `email`（这些是 Microsoft 身份平台的 OpenID 权限，不是 Exchange 邮件权限）；SMail 发起授权时会请求这三项。组织的同意策略可能要求管理员批准；还要确保邮箱启用了 IMAP 及 SMTP AUTH。
4. 在 SMail 设置中保存应用程序（客户端）ID、客户端密钥值和租户，或用 `SMAIL_OUTLOOK_CLIENT_ID`、`SMAIL_OUTLOOK_CLIENT_SECRET` 和 `SMAIL_OUTLOOK_TENANT` 配置。如果 Microsoft 账户没有返回 `email` 声明，SMail 不会把 `preferred_username` 当作邮箱。组织应用可检查应用注册的「令牌配置」是否允许在 ID token 中返回 `email`。

在线保存后立即生效，无需重启；使用环境变量时，把配置写入 `.env` 后执行 `docker compose up -d`，该服务商会显示为只读。登录 SMail 后从账户页发起授权。如果部署的前端版本还没有授权按钮，可在同一个已登录浏览器中打开 `/api/v1/oauth/gmail/start` 或 `/api/v1/oauth/outlook/start`，重新授权时附加 `?accountId=<原账户 ID>`。授权失效时对原账户重新授权，不要另建账户；SMail 会核对邮箱及提供方签发的身份。OAuth 账户的 IMAP/SMTP 主机固定为服务商预设，只允许校验服务器证书的 TLS 或 STARTTLS；不允许切换到密码认证。


## 安全响应头与退出

SPA 只加载同源脚本和资源，不允许内联脚本；内联样式用于邮件和页面排版。当前生产包的 PWA 注册在同源脚本中，无需添加 CSP 脚本哈希。反向代理不要删除这些安全响应头，不要对带会话的 API 启用共享缓存，也不要在访问日志里记录 Cookie、Authorization 或带签名的媒体查询串。

仅在外部 `SMAIL_BASE_URL` 配为 `https://` 时启用 HSTS（一年，不包含子域）；部署时请先确认反代 HTTPS 可用。HTTP 请求头读取超时为 5 秒，HTTP 空闲超时为 60 秒，请求头限制为 32 KiB。退出先停止监听，随后关闭 SSE 并取消后台任务，最后关闭数据库；关闭流程共用 30 秒截止时间。
