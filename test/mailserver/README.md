# 测试服务器上的邮件测试邮局

只能在测试服务器运行，不得在开发机上构建、启动或测试。采用 Dovecot + Postfix 而非 GreenMail：真实 Maildir 和 IMAP 实现适合测试同步、状态回写和扩展；IDLE、MOVE、CONDSTORE、SPECIAL-USE 以运行时 `CAPABILITY` 为准，不能取代真实服务商测试。

## 配置和隔离

- `test/scripts/*.sh` 在本地调用时经 `scripts/remote.sh sh` 同步并执行；在服务器内由 `SMAIL_REMOTE_EXEC=1` 标记，避免重复 SSH。不得用该标记绕开远程环境规定。
- 测试服务器项目 `smail-test`，容器 `smail-test-mail`，网络 `smail-test-net`，数据卷 `smail-test-maildata`；临时工具容器也以 `smail-test-` 命名。只清理本项目资源。
- 仅服务器 `127.0.0.1` 绑定：IMAP STARTTLS 3143、IMAPS 3993、SMTP 3025、SMTPS 3465、SMTP STARTTLS 3587。后端集成容器可加入 `smail-test-net`，使用 `mail.smail.test` 的 143/993/25/465/587 直连，不要把测试端口公开。
- 假账户 `alice@test.local` 和 `bob@test.local`，密码都是 `testpass`；仅本地测试，绝不可用于生产。
- 证书通过容器内 OpenSSL 在服务器 `test/mailserver/certs/` 生成和复用，不入库；SAN 包含 localhost、127.0.0.1、mail.smail.test。自签名证书用于测试默认校验失败和 `skipTlsVerify` 成功；生产禁止跳过校验。注意远程同步会覆盖同名文件，开发机不要保存证书副本。
- 运行时 Python/OpenSSL/curl 均来自测试镜像，不依赖服务器宿主安装这些软件；服务器仍需 Docker、Compose 和镜像仓库访问权限。
- 播种通过容器内 SMTPS，每账户按 Message-ID 去重；不会重置用户修改。并发播种或 SMTP 接收后中断未投递时不能保证严格去重。
- `mail-down.sh` 只删除测试项目容器、网络和数据卷；邮件丢失，证书保留。需要彻底清除证书应单独删除服务器本目录的 `certs/`。

## 使用（在本机项目根目录）

```sh
test/scripts/mail-up.sh
test/scripts/seed.sh
test/scripts/verify.sh  # 在 host-network 临时工具容器检查映射端口
test/scripts/seed.sh  # 已投递样本全部跳过
test/scripts/mail-down.sh
```

## 服务器验收示例

通过 `scripts/remote.sh sh '...'` 执行；以下示例使用运行中的 `smail-test-mail` 容器内工具直连容器端口。验证服务器绑定端口时，启动 `--network host` 的临时容器（名称必须以 `smail-test-` 开头），使用相同镜像和工具访问 `127.0.0.1:3143/3993/3465/3587`。以下自签名的 `-k` 仅用于测试。

```sh
scripts/remote.sh sh 'docker exec smail-test-mail sh -c "printf '\''a LOGIN alice@test.local testpass\\r\\nb SELECT INBOX\\r\\nc CAPABILITY\\r\\nd LOGOUT\\r\\n'\'' | openssl s_client -connect 127.0.0.1:993 -servername localhost -quiet 2>/dev/null"'
scripts/remote.sh sh 'docker exec smail-test-mail curl -sk --user bob@test.local:testpass imaps://127.0.0.1:993/INBOX -X "UID SEARCH ALL"'
scripts/remote.sh sh 'docker ps -a --filter name=smail-test; docker volume ls --filter name=smail-test; docker network ls --filter name=smail-test'
```

故障排查：`scripts/remote.sh sh 'docker compose -p smail-test -f test/mailserver/docker-compose.yml logs'`。实际结果以远程运行日志为准。
