# E2E（仅测试服务器）

- `test/scripts/e2e.sh`：服务器分别以 Go、Node 容器构建源码快照，Playwright 容器中每个用例启动独立后端进程。
- `test/scripts/e2e.sh --image`：服务器以仓库 Dockerfile 构建 `smail:e2e`，每个用例分配独立正式镜像容器和临时数据卷；后端采用非 root、只读根文件系统、`cap-drop=ALL`、`no-new-privileges` 和与 compose 相同的 `/tmp` tmpfs。每个视口结束清理本轮容器与卷；镜像可复用。

两种模式均通过 `scripts/remote.sh` 执行；后端和 Playwright 加入现有 `smail-test-net`，不发布端口。每次运行启动私有 tmpfs 测试邮局并播种，不操作共享邮局邮件；退出只清理本轮随机前缀资源，不删除共享网络或其他会话容器。已登录 fixture 在服务器设置中关闭自动已读，避免桌面预览修改播种邮件；向导用例只在自建最新邮件存在时启用。每条用例的数据、session、密钥隔离。

失败 trace 和截图在服务器 `test/e2e/results/`；可用 `scripts/remote.sh fetch test/e2e/results` 取回。trace 可能含固定测试凭据，不得提交或外传。单次调试可运行 `scripts/remote.sh sh 'SMAIL_E2E_PROJECT=mobile SMAIL_E2E_GREP="向导添加账户" bash test/e2e/run-remote.sh'`。

`compose.spec.ts` 中发信、回复、自动保存草稿和撤销发送仍为 `test.fixme`。外链图片使用 `example.invalid`，仅验证默认拦截及签名代理 URL，不断言公网图片加载成功。
