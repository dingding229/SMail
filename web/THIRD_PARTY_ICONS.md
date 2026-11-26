# 第三方品牌图标许可说明（Third-Party Brand Icons）

SMail 在构建期通过 `web/scripts/build-brand-icons.mjs` 从以下 npm 图标包提取品牌 SVG，经严格白名单清洗后打包生成 `web/src/generated/brandIcons.ts`（不包含任何需署名的 CC-BY 图标库）：

| 包名 | 锁定版本 | 许可证 | 用途说明 |
| --- | --- | --- | --- |
| `@iconify-json/logos` | `1.2.21` | CC0-1.0 | 彩色科技与互联网品牌矢量图标 |
| `@iconify-json/simple-icons` | `1.2.104` | CC0-1.0 | 常见互联网与中文品牌单色矢量图标（构建期按品牌色/暗色主题生成亮暗双版本） |
| `@lobehub/icons-static-svg` | `1.106.0` | MIT | AI 模型与云服务品牌矢量图标 |

- 所有内置图标均在构建期剥离 `<script>`、`<foreignObject>`、`<style>`、`<defs>`、`<use>`、`<image>`、`on*` 事件属性及 `href`/`url()` 外部引用，并以 `<img src="data:image/svg+xml;utf8,...">` 渲染，绝不使用 `v-html`。
- 各品牌商标归对应品牌所有者所有，仅用于邮件发件人视觉辨识。
