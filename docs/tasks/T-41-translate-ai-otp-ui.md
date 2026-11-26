# T-41 翻译、AI 总结与验证码 v2 界面（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 在服务器执行。只改 `web/` 和 `design/`，不要改 `test/`，不要执行 git 写操作，不要碰 `smail-smoke`。全量验收由 Codex 负责，你只需跑前端流水线并确认通过。

## 背景
- 后端 T-19 已完成，接口契约见 `api/openapi.yaml`：
  - `/messages/{id}/translate`、`/messages/{id}/ai/summary`、`/messages/{id}/ai/extract`；
  - `/settings/translation`、`/settings/ai`、`/settings/ai/test`；
  - `Otp` 新增 `confidence`。
- 用户要求这些功能参考 PMail 的做法。PMail 是 GPL-2.0，**只参考交互和布局，不要复制代码**：
  - `/Volumes/SSD/项目/pmail/src/web/src/features/mail/MailTranslationCard.tsx`
  - `/Volumes/SSD/项目/pmail/src/web/src/features/mail/MailAIPanel.tsx`
  - `/Volumes/SSD/项目/pmail/src/web/src/features/settings/sections/TranslationAISection.tsx`
  - `/Volumes/SSD/项目/pmail/src/web/src/features/mail/ReadingPane.tsx`（验证码卡片，大约在第 860–900 行）
  - `/Volumes/SSD/项目/pmail/src/web/src/features/mail/EmailListItem.tsx`（列表中的验证码，大约在第 330–365 行）

## 要求

### 1. 验证码 v2（用户选择“一直显示”）
- 列表与阅读页**始终显示**已识别的验证码，不再因为过期而隐藏。
- 超过 `expiresAt` 的验证码置灰，并标注“可能已过期”；仍然可以复制。
- `confidence < 0.6` 时，显示一个小提示“识别置信度较低，请核对”。
- 列表行中的验证码徽标可以点击复制，点击后不能打开这封邮件。
- 顶部浮条继续使用 `/messages/otp/latest`，只显示有效期内的验证码。

### 2. 翻译
- 阅读页工具栏的“更多”里加入“翻译”，宽屏时也可以放一个独立按钮。点击后，在正文上方显示翻译卡片：
  - 包含目标语言选择、引擎选择（只列出设置中已启用的引擎）、译文主题和译文正文；
  - 可以在“显示原文”和“显示译文”之间切换；
  - 提示 `cached` 和 `truncated` 状态。
- 译文 HTML 使用现有的 `SafeHtmlFrame`（PMail 方式）渲染；纯文本译文使用 `PlainTextBody` 渲染。
- 错误码对应的中文提示，以契约为准：未启用、超出每日上限、上游限流、鉴权失败、连接失败、超时、响应格式错误。
- 默认目标语言跟随设置；传 `auto` 表示使用设置中的默认值。

### 3. AI 总结与信息提取
- 阅读页加入“AI 总结”按钮。点击后，在正文上方显示 AI 面板：
  - **总结卡**：3 到 5 句摘要、要点列表、模型名，以及“已缓存”“已截断”的徽标，还有刷新和关闭按钮；
  - **提取卡**：分组显示待办、日期、金额、链接、验证码和联系人，空的分组不显示；
    - 链接用 `<a target="_blank" rel="noopener noreferrer">`，并且只允许 http 或 https；
    - 验证码可以一键复制；
    - 联系人的邮箱可以点击，点击后打开写信页并带上收件人。
- AI 输出一律**按纯文本渲染**，不要用 `v-html`。
- 正在生成时显示骨架屏。收到 `429 ai_busy` 时提示“AI 正忙，请稍后再试”。AI 未配置时提示“请先在设置中配置 AI”，并给出跳转到设置的链接。
- AI 未启用时隐藏这个按钮。如果需要判断，读取 `/settings/ai` 的 `enabled` 和 `apiKeySet`，结果缓存在 store 中。

### 4. 设置新增“翻译与 AI”模块
- 路由为 `/settings/translation`，加入设置侧栏，排在“阅读”之后。
- **翻译部分**：
  - 选择启用哪些引擎，包括 Google、Bing、MyMemory、DeepL 和 AI；
  - 默认引擎、默认目标语言；
  - DeepL Key（输入框只写不回显，已设置时显示“已设置 · 替换 / 清除”）和 Free/Pro 档位；
  - MyMemory 邮箱；
  - 单次字符上限、每日字符上限、超时时间。
- **AI 部分**：
  - 启用开关、Base URL、模型、API Key（处理方式同 DeepL Key）、允许访问内网（勾选时显示风险提示）、超时时间；
  - “测试连接”按钮，结果显示延迟或错误原因。
- 密钥的语义：省略表示保留，传空字符串表示清除。
- 中英文案都要补齐。

### 5. 其他
- 窄屏（390px）下：翻译和 AI 入口放进底部操作栏的“更多”中，翻译卡和 AI 面板占满整个宽度。
- 亮色和暗色两种主题都要验证。

## 单测（vitest）
- 过期验证码仍然显示并置灰；低置信度时显示提示。
- 翻译卡：原文与译文切换，以及各错误码对应的提示。
- AI 面板：按纯文本渲染（注入 `<img onerror>` 字符串时，只显示为文字）；非 http(s) 的链接不渲染成链接。
- 设置页：密钥的保留、替换、清除三种语义；测试连接成功与失败。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- 截图（可以在隔离环境中用假上游或模拟接口，**不要访问真实邮箱或真实 AI**）：
  - `otp-v2-list-reader-1440`；
  - `translate-card-1440`；
  - `ai-panel-1440`（亮色和暗色）；
  - `settings-translation-1440`；
  - `reader-ai-390`。
- 报告中列出改动的文件和安全自检结论：AI 和翻译结果没有使用 `v-html`，链接协议有白名单。
