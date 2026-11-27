# T-65 验收：翻译状态下“显示图片”无效的修复（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。禁止在本机编译或测试，一律通过 `scripts/remote.sh` 和 `test/scripts/*.sh` 在测试服务器执行。**不要改代码**，只验收并报告；不要执行 git 写操作；不要碰 `smail-smoke` 容器和 `smail-smoke-data` 数据卷；不要读取真实邮箱。耗时命令用长 yield_time_ms，输出只保留摘要。

## 问题
用户打开翻译后，点阅读页的“显示图片”，译文里的外部图片仍被拦截。原因：`POST /messages/{id}/translate` 只按全局“拦截外部图片”设置渲染，不知道本封邮件已允许显示图片。

## 改动（规划者已完成，未提交）
- `internal/api/language.go`：翻译请求新增可选 `allowRemoteImages`（省略时沿用全局设置），据此渲染译文 HTML。
- `api/openapi.yaml`：`TranslateRequest` 增加 `allowRemoteImages`。
- `test/contract/t19_test.go`：新增断言，false 时没有图片代理链接、true 时有，且不重复调用上游。
- `web/src/api/client.ts`、`MailReader.vue`、`MailTranslationCard.vue`：阅读页记录当前是否允许外部图片，传给翻译卡；变化时重新取译文（服务端缓存命中）。
- `web/src/components/mail/__tests__/T41Features.spec.ts`：新增单测。

## 验收
1. `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'`，报告 `GO_EXIT=$?`。
2. `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，报告退出码与单测数量。
3. `test/scripts/contract.sh` 全部通过。
4. 端到端两种模式按以往方式全量跑一遍，报告通过、失败、跳过数。
5. 报告：每项结果；如有失败，给出失败用例名和关键错误行，不要自行修改代码。
