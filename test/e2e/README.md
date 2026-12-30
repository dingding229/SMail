# E2E（仅测试服务器）

- `test/scripts/e2e.sh`：服务器分别以 Go、Node 容器构建源码快照，Playwright 容器中每个用例启动独立后端进程。
- `test/scripts/e2e.sh --image`：服务器以仓库 Dockerfile 构建 `smail:e2e`，每个用例分配独立正式镜像容器和临时数据卷；后端采用非 root、只读根文件系统、`cap-drop=ALL`、`no-new-privileges` 和与 compose 相同的 `/tmp` tmpfs。每个视口结束清理本轮容器与卷；镜像可复用。

两种模式均通过 `scripts/remote.sh` 执行；后端和 Playwright 加入现有 `smail-test-net`，不发布端口。每次运行启动私有 tmpfs 测试邮局并播种，不操作共享邮局邮件；退出只清理本轮随机前缀资源，不删除共享网络或其他会话容器。已登录 fixture 在服务器设置中关闭自动已读，避免桌面预览修改播种邮件；向导用例只在自建最新邮件存在时启用。每条用例的数据、session、密钥隔离。

失败 trace 和截图在服务器 `test/e2e/results/`；可用 `scripts/remote.sh fetch test/e2e/results` 取回。trace 可能含固定测试凭据，不得提交或外传。单次调试可运行 `scripts/remote.sh sh 'SMAIL_E2E_PROJECT=mobile SMAIL_E2E_GREP="向导添加账户" bash test/e2e/run-remote.sh'`。

`compose.spec.ts` 中发信、回复、自动保存草稿和撤销发送已启用。外链图片使用 `example.invalid`，仅验证默认拦截及签名代理 URL，不断言公网图片加载成功。

## T-57 可访问性、键盘和 WebKit

三种 Chromium 视口运行已启用的写信、回复、草稿和撤销发送用例；T-33 手机账户向导已在三种 Chromium 视口启用。`accessibility.spec.ts` 使用 axe-core 扫描六页面的亮色/暗色，排除邮件正文 iframe；serious/critical 使测试失败，moderate 以 `AXE` 行输出。桌面键盘测试检查焦点指示、对话框焦点限制和 Esc。

`webkit-mobile` 仅运行 iPhone 13 描述符的登录、列表、阅读、发信和 manifest 冒烟；Linux Playwright WebKit 不代表真实 iOS 安装态，不验证原生 Web Push。所有使用公共 fixture 的页面均监听 CSP 控制台消息和 `securitypolicyviolation`，发现违规会失败。真实公网图片、系统通知权限仍需另行验证。

联系人补全用例使用隔离邮局中新投递邮件建立联系人；内联图片用例模拟图片粘贴，验证 Bob 收到的 multipart/related、Content-ID、HTML 引用及图片字节。

## T-59 列表、验证码与布局

邮件用例统一在本次运行的临时邮局执行；验证码用例使用唯一标记，完成后按标记删除。正式镜像通过 Playwright 容器内的 loopback 代理访问，使浏览器处于可信上下文以检查真实剪贴板；不映射宿主机端口。测试结果按运行 ID 隔离，避免并发互相覆盖。

### T-46 界面验收夹具

- `t46-ui.spec.ts` 在 1440 和 390 两个 Chromium 项目运行。涉及已读的用例显式启用 `markReadOnOpen`；测试邮件通过本次隔离邮局追加并按专属标记清理。SW 用例的第二个产物来自加入专用静态资源后的独立前端构建。
- 数值截图对比是独立诊断，不计入常规 E2E。先在同一远端工作区把基线前端构建到 `.t46-baseline-dist/`，再通过 `scripts/remote.sh sh` 在该工作区运行 `SMAIL_E2E_VISUAL=1 SMAIL_E2E_PROJECT=desktop SMAIL_E2E_GREP='对照三个页面' bash test/e2e/run-remote.sh`。共比较 18 对截图，仅列变化像素超过 1% 的组合；截图留在远端临时结果目录，不提交。
