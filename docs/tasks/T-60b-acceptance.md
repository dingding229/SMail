# T-60b 全量验收（Codex 测试会话）

项目根目录：/Volumes/SSD/项目/SMail。只运行、只报告，不修改任何文件，不执行 git 命令。禁止在本机编译或测试，全部通过下列脚本在测试服务器执行。不要碰 smail-smoke 容器和 smail-smoke-data 数据卷，不要读取任何真实邮箱数据或凭据。用中文回复。

本次改动：阅读页正文辅助文件的缓存版本号、静态文件缓存头、Safari 内核下的正文高度修复，以及对应的单测和端到端用例。

## 执行
1. COPYFILE_DISABLE=1 scripts/remote.sh sync
2. COPYFILE_DISABLE=1 scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'
3. COPYFILE_DISABLE=1 scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'
4. COPYFILE_DISABLE=1 test/scripts/contract.sh
5. COPYFILE_DISABLE=1 test/scripts/e2e.sh
6. COPYFILE_DISABLE=1 test/scripts/e2e.sh --image

命令输出很长时，只保留摘要（例如用 tail 取最后几十行，或用 grep 取 passed、failed、FAIL 行），不要把完整日志读进对话。

## 报告
- 每一步的通过、失败、跳过数量。
- 有失败时：用例名、断言错误的原文（截取关键几行）、失败产物所在目录。能判断的话，区分产品缺陷和测试环境偶发（例如后端启动时返回 502）。偶发的可以原样重跑一次，并注明重跑结果。
- 不要尝试修复。
