# T-57 写信 E2E、无障碍检查、WebKit 兼容（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译、测试或运行浏览器**，一律使用 `scripts/remote.sh`。只改 `test/`。

## 背景
- T-56 已提交（2d70025）。你发现的手机端账户向导 P2 缺陷已交给 agy，在 T-33 中修复。
- T-32（写信）和 T-41（PWA、SSE 实时列表）已提交。
- 开发会话正在做 T-15 加固（安全响应头 CSP 等），完成后 CSP 可能影响前端。

## 要做的事
1. **启用写信相关的 4 个 fixme 用例**（三种视口），并把 T-33 尚未完成的部分标为 fixme：
   - 写信发送 → bob 收到邮件，解析 MIME 后逐项比对：中文主题、附件、HTML 和纯文本两个版本。
   - 回复 → bob 收到的邮件带有 In-Reply-To 和 References，alice 那封原邮件被标记为 \Answered。
   - 草稿自动保存（停止输入 3 秒后）→ 离开页面再从草稿箱打开 → 正文和附件都能恢复；删除草稿后，服务器上的 Drafts 文件夹里也没有了。
   - 撤销发送 → 5 秒内点击撤销，bob 收不到邮件（等待 15 秒后确认）。
2. **无障碍检查**：引入 `@axe-core/playwright`，对 login、inbox、message、compose、accounts、settings 六个页面，在亮色和暗色两种模式下做扫描。`serious` 和 `critical` 级别的问题算失败；`moderate` 级别只在报告中列出。邮件正文 iframe 内部的内容不在扫描范围内。
3. **键盘可达性**：在桌面视口下，只用键盘（Tab、Enter、Esc、j、k 等快捷键）完成以下流程：登录 → 打开第一封邮件 → 回复 → 发送。检查焦点框始终可见，Dialog 内焦点被限制在 Dialog 里，按 Esc 能关闭 Dialog。
4. **WebKit 兼容**：新增一个 `webkit-mobile` project（iPhone 13 设备描述，用来近似 iOS Safari），只跑冒烟用例：登录、列表、阅读、写信发送、PWA manifest 加载。WebKit 不支持的能力（例如 Push）要跳过，并在报告中注明。
5. **CSP 回归**：所有用例运行时都监听 console 和 `securitypolicyviolation`，出现任何 CSP 违规都判为失败。这一项为 T-15 加上安全响应头后的回归检查做准备。

## 验收标准
- `test/scripts/e2e.sh` 和 `e2e.sh --image` 在服务器上运行，除 T-33 相关的 fixme 外全部通过，报告中贴出实际输出。
- 报告列出 axe 发现的问题，按页面和严重程度分组，给出可以直接交给前端的修复建议，以及 WebKit 上的差异。
- 只操作新建的邮件，结束后清理干净，服务器上不留临时资源。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
