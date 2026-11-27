# T-66 验收：放开图片后拦截横幅不再显示（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。禁止在本机编译或测试，一律通过 `scripts/remote.sh` 和 `test/scripts/*.sh` 在测试服务器执行。**不要改代码**，只验收并报告；不要执行 git 写操作；不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷；不要读取真实邮箱。耗时命令用长 yield_time_ms，输出只保留摘要。

## 问题与改动（规划者已完成，未提交）
- 问题：点“显示图片”或全局关闭“默认拦截外部图片”后，阅读页的“已拦截外部图片”横幅仍一直显示。原因是详情接口的 `hasRemoteImages` 表示“原文含外部图片”，放开后仍为 true。
- `web/src/components/mail/MailReader.vue`：横幅改为 `hasRemoteImages && !remoteImagesAllowed` 才显示，加 `data-testid="remote-images-banner"`。
- `test/e2e/specs/future.spec.ts`：“外部图片默认拦截并在允许后使用签名代理”用例新增断言：点“显示图片”后横幅消失。

## 验收
1. `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，报告退出码与单测数量。
2. 端到端两种模式全量跑一遍，报告通过、失败、跳过数，特别确认上述用例通过。
3. 后端未改动，无需跑 Go 和契约测试。
4. 如有失败，给出失败用例名和关键错误行，不要自行修改代码。
