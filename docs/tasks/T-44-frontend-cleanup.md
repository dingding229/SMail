# T-44 前端代码整理与无用代码清理（agy · 前端）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 在服务器执行。只改 `web/` 和 `design/`；不要改后端、`api/`、`test/`、文档；不要执行 git 写操作；不要碰 `smail-smoke`。后端由 Codex 同时整理，接口契约不变。

## 目标
在**不改变任何用户可见行为和界面**的前提下，删除无用代码、合并重复实现、让代码更易读。纯重构：路由、文案、样式效果、交互、PWA/Service Worker 行为都保持不变。

## 要做的事
1. **找出无用代码**（用工具确认）：在服务器上跑 `npx knip`（或 `npx ts-prune` + `npx depcheck`），结合 `grep` 人工确认。删除：
   - 未被引用的组件、视图、composable、工具函数、store 字段/动作、类型；
   - `package.json` 中未使用的依赖，并更新 `package-lock.json`（在服务器上 `npm install` 生成）；
   - 未使用的 i18n 键（中英文同时删）、未使用的 CSS 类/变量、未使用的图片/图标资源；
   - 注释掉的代码、遗留调试输出（`console.log` 等）、过时 TODO；
   - `web/src/mocks/` 若只被开发/截图使用则保留，但确认没有进入生产打包。
   - `design/` 下已无用的原型或截图可清理，但保留 `DESIGN.md`、`tokens.css` 和最近任务（T-43）引用的截图。
2. **合并重复**：重复的格式化、校验、错误处理、请求封装、对话框/表单样板收敛为共用函数或组件；不要引入新的第三方库。
3. **简化**：过大的组件可按需拆分；去掉多余的响应式包装和 watch；保持 `v-html` 零使用（品牌 SVG 现有的净化路径除外，不要扩大）。
4. **不要动**：`web/src/api/schema.d.ts`（生成文件）、`web/src/generated/`（生成文件，除非生成脚本本身有无用项）。
5. 删掉代码后，仅针对被删代码的单测一并删除；其余测试保留并通过。

## 验收
- `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'` 全部通过。
- `knip`（或等价工具）无未使用文件/导出/依赖告警，或逐条说明保留理由。
- 报告构建产物体积变化（`dist` 总大小与主要 chunk，前后对比）。
- 报告：删除/合并清单（文件与符号）、删除的依赖、删除的 i18n 键数量、保留但看似无用的项及理由。
