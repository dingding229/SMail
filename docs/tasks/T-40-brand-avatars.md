# T-40 黄页头像：内置品牌图标（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 在服务器执行。只改 `web/` 和 `design/`，不要改 `test/`，不要执行 git 写操作，不要碰 `smail-smoke`。全量验收由 Codex 负责，你只需跑前端流水线并确认通过。

## 目标
- 列表和阅读页的发件人头像，命中常见品牌时显示官方品牌图标，例如 Apple、Google、OpenAI、GitHub、招商银行、阿里云、QQ。
- 没有命中的发件人，继续使用现有的首字母头像，规则与列表 v2 一致。

## 参考（只读，GPL-2.0，**只参考思路，不要复制代码或数据文件**）
- PMail 的 `/Volumes/SSD/项目/pmail/src/web/scripts/brand-registry.mjs` 与 `build-brand-icons.mjs`：
  - 品牌注册表，每个品牌包括 id、名称、官方发信域名、品牌色，以及按优先级排列的图标候选；
  - 构建时从 npm 图标库中提取 SVG，清洗后生成 TS 文件；
  - 生成的 `src/generated/brandIcons.ts` 只用来理解输出结构。

## 要求
1. **注册表** `web/src/brand/registry.ts`：
   - 由你自行编写，约 150 个品牌，覆盖开发与云、AI、社交、购物、金融与支付、旅行、娱乐、系统通知等类别；
   - **必须包含常见中文品牌**：QQ 和 QQ 邮箱、微信、腾讯云、阿里云、支付宝、淘宝和天猫、京东、招商银行、工商银行、建设银行、中国银行、网易、哔哩哔哩、小红书、美团、携程、12306、顺丰、菜鸟；
   - 每个品牌只列**已核实的官方发信域名**，不要猜。
2. **构建脚本** `web/scripts/build-brand-icons.mjs`：
   - 从 devDependencies 中的 `@iconify-json/logos`、`@iconify-json/simple-icons`、`@lobehub/icons-static-svg` 提取 SVG。版本要锁定，`npm install` 在服务器上执行。
   - **在构建期清洗 SVG**：只保留安全的元素和属性，去掉 `script`、`foreignObject`、`on*`、外部引用（`href`、`url(`）和 `style`，输出 `web/src/generated/brandIcons.ts`。
   - 单色图标要分别生成亮色和暗色两种填充。
   - 找不到图标的品牌，用“品牌色 + 白色首字母”兜底。
   - 生成文件要提交进仓库，避免每次构建都依赖网络。
   - **不要使用需要署名的 CC-BY 图标库**（例如 fa6-brands）。
3. **域名匹配**：
   - 取发件地址的域名，**逐级向上匹配父域名**，例如 `tm.openai.com` 匹配 `openai.com`、`email.apple.com` 匹配 `apple.com`；
   - 不能匹配到公共后缀，例如 `com.cn`；
   - 免费邮箱域名（`gmail.com`、`qq.com`、`163.com`、`outlook.com` 等）**不算品牌**，这些发件人仍显示首字母头像。只有发件人确实是 Google 或腾讯官方时才显示品牌，例如 `no-reply@accounts.google.com`、`noreply@qq.com` 这类系统地址可以单独列出。
4. **渲染**：
   - 用 `<img src="data:image/svg+xml;…">` 渲染，**不要用 v-html**；
   - 头像尺寸和圆角与现有头像一致；
   - 品牌图标放在白色或浅色底上，暗色主题下使用暗色版本；
   - `alt` 设为品牌名，`title` 显示品牌名。
5. **应用位置**：列表 v2 的头像、阅读页头部头像。如果写信页的联系人建议里有头像，也一并替换。
6. **体积**：生成文件 gzip 后不超过 120KB。品牌图标模块要按需加载（动态 import），首屏加载后再解析，不阻塞首屏。
7. **许可证**：在 `web/THIRD_PARTY_ICONS.md` 中列出用到的图标库及其许可证。
8. **单测（vitest）**：
   - 父域名匹配；
   - 免费邮箱不算品牌；
   - 不匹配公共后缀；
   - SVG 清洗会去掉 `script`、`onload`、`href`；
   - 未命中时回退到首字母头像。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- 截图 `brand-avatars-list-1440`（亮色和暗色），列表中至少出现 5 个不同的品牌头像。可以在隔离环境中自造邮件，**不要访问真实邮箱**。
- 在报告中列出品牌数量、生成文件体积，以及安全清洗规则。
