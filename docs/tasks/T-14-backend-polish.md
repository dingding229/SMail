# T-14 后端收尾：联系人补全、内联图片、安全的 `<style>`、OAuth 契约对齐、测试清理（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。
可改：`internal/`、`cmd/`、`go.mod`、`go.sum`、`docs/CONFIG.md`。不改：`api/openapi.yaml`、`test/`、`web/`。

## 背景
T-31 已审查并提交（2b453f0）。我已按你的建议更新了契约，并且契约先行，新增了以下接口和字段：
- `GET /contacts?q=&limit=`：地址补全
- `ComposeInput.inlineImages[{uploadId, contentId}]`：正文内联图片
- OAuth 回调的 `reason` 固定枚举：`access_denied`、`invalid_state`、`exchange_failed`、`identity_failed`、`email_mismatch`、`connection_failed`、`unavailable`；`start` 跨站访问返回 403；更新了 422 的描述

## 要做的事
1. **OAuth 对齐契约**：回调的 reason 只能取上面枚举中的值，把实现中现有的代码映射过来；单测要覆盖每个值。
2. **`GET /contacts`**：
   - 数据来源：从已同步邮件的 From/To/Cc 聚合，同时包括“已发送”中的收件人，而且发出去的邮件权重更高。
   - 排除用户自己的所有账户地址。
   - 按名称或地址做前缀和子串匹配，不区分大小写，支持中文名。
   - 排序：先按最近往来时间，再按次数。
   - 用一张物化表 `contacts`，在同步和发信时增量更新，新建迁移。查询要走索引，不能每次全表扫描。
   - 删除账户时，清理只来自该账户的联系人。
3. **内联图片**：
   - `/send` 和 `/drafts` 支持 `inlineImages`：
     - 上传文件必须是图片；
     - html 里必须真的引用了对应的 `cid:`，没有被引用的内联图片按普通附件处理，或者忽略并在报告中说明。
   - MIME 结构：`multipart/related` 包住 `alternative` 和各个内联图片部件，每个部件带 `Content-ID: <contentId>` 和 `Content-Disposition: inline`。
   - 草稿重新打开时，要能还原内联图片：把 html 中的 cid 改写回带签名的附件 URL，并在草稿详情中返回 contentId 的对应关系。如果这需要契约字段，在报告中提出。
4. **安全地保留 `<style>`**：现在 `<style>` 被整段删除，营销类邮件的排版会被打乱。改为：
   - 用 CSS 解析器（如 `tdewolff/parse/css` 或同类库）解析 `<style>` 的内容，只保留白名单中的属性。**禁止**以下内容：`@import`、`@font-face`、`url()`（外部图片按现有的签名代理规则改写，或者直接删除）、`expression`、`behavior`、`-moz-binding`、`position: fixed`。
   - 选择器加作用域，避免影响页面外框：正文本来就在 sandbox iframe 中，独立渲染，影响有限，但仍要去掉 `:root`、`html`、`body` 上可能撑破布局的属性。
   - `@media` 只保留宽度相关的查询。
   - 限制总大小，例如 64KB。
   - 补充 XSS 和 CSS 注入的测试向量，并确保测试会话已有的 `xss.eml` 系列仍然被拦截。
5. **修复测试清理遗漏**：T-40 的 `TestSSEMailIntegration` 结束后，共享测试邮局 alice 的 INBOX 里留下了 2 封 `smail-t40-*` 邮件（我已经手动删掉）。请检查清理逻辑（是否在失败或超时路径上漏删，是否按 Message-ID 查找时找错了文件夹），修好后连续运行 3 次，确认邮件数恢复为 12。所有集成测试的清理都要放进 `t.Cleanup`。

## 验收标准
- `scripts/remote.sh go 'go build ./... && go vet ./... && test -z "$(gofmt -l cmd internal)" && go test -count=1 ./...'` 全部通过。
- 在服务器上把所有集成测试（Mail、IMAPSync、MailAPI、Compose、SSE）各跑一遍，全部通过，最后 alice 和 bob 的 INBOX 都是 12 封，Sent 和 Drafts 为空。报告中贴出检查输出。
- `test/scripts/contract.sh` 不出现新的失败。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
