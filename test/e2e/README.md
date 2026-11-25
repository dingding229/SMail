# E2E（仅测试服务器）

运行 `test/scripts/e2e.sh`。脚本先通过 `scripts/remote.sh` 同步，再在服务器上使用独立临时目录，依次在 Go 和 Node 容器构建后端、前端副本；最后在 `smail-test-net` 内的 `mcr.microsoft.com/playwright:v1.49.1-noble` 容器执行 Playwright Test。每条用例由 fixture 在该容器内启动独立后端进程，临时 SQLite 和随机密钥互不共享，不映射宿主机端口。脚本退出清理唯一命名的临时容器和临时目录，不停止共享邮局、不删除共享网络。

需要已运行 `smail-test-mail`。`authenticated` fixture 完成 setup 并取得 session 和 CSRF；`mailbox` fixture 通过 API 创建 Alice 并等待账户 `lastSyncAt`（首次同步完成）。登录、限流测试各自使用独立进程，不互相污染限流状态。三个 Chromium project 分别为 1440×900、1024×768、390×844（触摸）。

失败 trace 和截图保存在服务器 `test/e2e/results/`（已忽略）；需要带回时执行 `scripts/remote.sh fetch test/e2e/results`。trace 可能包含固定测试凭据和邮件，请不要提交或外传。下一次 Playwright 运行可能清理此前结果，需先保存。

`future.spec.ts` 的 `test.fixme` 保留 T-13/T-21 合入后的场景，当前不计为通过。远程图片测试目前使用 `example.invalid`，启用前必须提供 SSRF 策略允许访问的可控公网图片源；签名测试需与最终签名实现和接口对齐，过期案例须使用 MAC 正确但已过期的签名。邮件辅助工具可通过 `test/scripts/mail-helper.sh send-xss` 投递 `test/seed/xss.eml`，按输出的唯一标记用既有 `assert` / `clean` 操作；清理只做 UID EXPUNGE，不改变 12 封样例邮件。
