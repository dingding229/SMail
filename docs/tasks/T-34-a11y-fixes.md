# T-34 无障碍与键盘问题修复（agy）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机运行 npm、node 或浏览器**，一律通过 `scripts/remote.sh` 执行。只改 `web/`（如果确实需要调整设计令牌的颜色，也可以改 `design/tokens.css`，并同步更新 `design/DESIGN.md`）。

## 背景
- T-33 已审查并提交（654d1ff）。
- 测试会话在 T-57 中引入了 axe 无障碍扫描和键盘测试，用例在 `test/e2e/specs/accessibility.spec.ts` 和 `keyboard.spec.ts`。目前快速模式和镜像模式都因以下问题失败。

## 要修的问题
1. **Critical `label`**：写信页的附件上传 input（`.sr-only` 文件 input）没有无障碍名称。给它关联 `<label>`，或者加 `aria-label="添加附件"`。
2. **Serious `aria-hidden-focus`**（几乎所有登录后的页面都有）：抽屉 `.s-drawer-panel` 关闭时，里面的元素仍然可以聚焦。关闭时给面板加 `inert`，或者干脆卸载内容；打开时恢复。底部 Tab、对话框等其他隐藏容器也按同样方式检查一遍。
3. **Serious `nested-interactive`**（收件箱）：`.mail-wrap > article[role=option]` 内部嵌套了星标按钮等交互控件。重新设计列表的语义：
   - 列表用 `role="listbox"` + `option` 时，option 内部不能再有交互控件；
   - 或者改为 `role="list"`/`listitem`，用一个独立的主链接或按钮打开邮件，星标、复选框作为同级控件；
   - 同时保持 j/k 快捷键和焦点移动正常工作。
4. **Serious `color-contrast`**：
   - 范围：暗色主按钮、写信按钮、设置页选中的分段按钮、桌面收件箱计数徽标，以及 axe 报告的其他元素。
   - 标准：所有文字的对比度必须达到 WCAG AA，正文 4.5:1，大字号 3:1。
   - 方法：优先调整 tokens，不要逐个元素硬编码颜色。修改前后的颜色值写进报告。
5. **键盘：焦点可见**：写信页的发件人、收件人、主题和正文控件，以及全站所有可交互元素，都要有清晰的 `:focus-visible` 样式。使用统一的 focus ring token，亮色和暗色模式都要清晰可见。
6. **键盘：Dialog 焦点管理**：所有 Dialog 和 Drawer（账户向导、确认框、移动到…等）都要做到：
   - 打开时把初始焦点放在第一个输入框或标题上；
   - Tab 和 Shift+Tab 在 Dialog 内循环；
   - 按 Esc 关闭；
   - 关闭后焦点回到触发它的按钮上；
   - 背景内容设为 `inert`。
   - 写成一个可复用的 composable，比如 `useFocusTrap`。

## 验收
- 在服务器上运行 `scripts/remote.sh node 'npm ci && npm run typecheck && npm run lint && npm run test -- --run && npm run build'`，全部通过。
- 在服务器上运行 `test/scripts/e2e.sh`：accessibility 和 keyboard 用例在三个视口下都通过（**只运行，不要修改 `test/`**，如果认为用例本身有误，在报告中说明）。
- 补充 vitest 单测：`useFocusTrap`，以及抽屉关闭后的 `inert` 状态。
- 重新截图 inbox、compose、settings 三个页面在 1440 和 390 宽度下的亮色和暗色版本，确认调整颜色后视觉上仍与设计稿一致。
- 回复报告，不要执行 git 写操作。
