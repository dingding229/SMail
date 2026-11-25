# SMail 部署

SMail 的容器同时提供 Web 界面和 API。容器以 UID/GID `65532:65532` 运行，只持久化 `/data`，容器内端口为 `8080`。

## 快速开始

在部署主机安装 Docker 与 Compose，在项目根目录执行：

1. 复制配置示例并限制权限：

   ```sh
   cp .env.example .env
   chmod 600 .env
   ```

2. 用 `openssl rand -hex 32` 生成 32 字节密钥，填入 `.env` 的 `SMAIL_SECRET_KEY`；不要把密钥提交到版本库。将 `SMAIL_BASE_URL` 填为浏览器实际访问的完整源地址。默认 `http://localhost:8080` 适用于同一台机器访问。
3. 首次设置前不要将服务直接暴露到公网。可先设 `SMAIL_BIND_IP=127.0.0.1` 并本机访问或通过 SSH 隧道访问，然后启动：

   ```sh
   docker compose up -d --build
   docker compose ps
   ```

   若使用已发布的镜像，先在 `.env` 中把 `SMAIL_IMAGE` 设为对应镜像及固定标签，再运行 `docker compose pull smail && docker compose up -d --no-build`。
4. 打开 `http://localhost:8080`，首次进入时设置管理员密码。完成初始化后再对外开放。`docker compose logs smail` 可查版本、监听地址和数据目录；不会打印密钥。

镜像内的 `/app/smail healthcheck` 直接访问本机 HTTP 接口，不依赖 `curl`、Shell 或管理员会话。可用 `docker compose exec -T smail /app/smail healthcheck` 查看退出状态。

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

- 备份完整的 `/data`，包括 SQLite 数据、缓存和尚未使用的上传。建议先停止 SMail，避免只复制主数据库而遗漏 WAL 或正在写入的文件。不要在备份期间执行 `docker compose down -v`。
- 单独、加密备份 `SMAIL_SECRET_KEY`，不要把含密钥的 `.env` 和数据归档放在一起。恢复需要原密钥，否则已有邮箱凭据和 VAPID 密钥无法解密。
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

升级前先做备份。预构建镜像通过更新 `.env` 的 `SMAIL_IMAGE` 固定到目标版本，执行 `docker compose pull smail && docker compose up -d --no-build`；源码部署则切换到目标源码后执行 `docker compose up -d --build`。容器启动时自动迁移数据库；如果新版本改了数据库结构，不要直接用旧二进制打开新数据库，必要时从升级前的备份恢复。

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
