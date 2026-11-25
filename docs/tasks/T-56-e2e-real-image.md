# T-56 启用前端 E2E 用例 + 基于正式镜像的端到端测试（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。**禁止在本机编译、测试或运行浏览器**，一律使用 `scripts/remote.sh`。只改 `test/`。

## 背景
- T-55 已提交，我在服务器上复跑了 `contract.sh`，通过，覆盖 40/43。
- 已经完成并提交的部分：
  - T-21：前端的账户、列表、阅读页；
  - T-40：SSE；
  - T-42：Docker 单镜像（`Dockerfile`、`docker-compose.yml`、`docs/DEPLOY.md`）。
- 正在进行的部分：
  - agy 在做 T-32 写信页；
  - 开发会话在做 T-31 OAuth。

## 要做的事
1. **E2E 改为基于正式镜像运行**：
   - `test/scripts/e2e.sh` 增加 `--image` 模式：用仓库的 `Dockerfile` 构建 `smail:e2e`，再按 compose 中的安全选项（read_only、cap_drop、no-new-privileges、非 root）启动容器。容器加入 `smail-test-net`，设置 `SMAIL_ALLOW_LOOPBACK_MAIL=true`，数据目录用临时卷。Playwright 访问这个容器。
   - 默认仍保留现在的快速模式（源码构建）。
   - 结束后清理容器、卷和网络。`smail:e2e` 镜像可以保留，用于缓存。
2. **启用 T-53 中因等待 T-21 而标记为 fixme 的用例**（三个视口都要跑）：
   - 通过向导添加 alice 账户 → 列表出现样例邮件 → 打开一封邮件 → 服务器端 \Seen 已生效（用 `mail-helper.sh assert` 检查）；
   - bob 发一封新邮件后，**通过 SSE 在 15 秒内出现在列表顶部，不刷新页面**，侧栏未读数加 1；
   - 中文搜索（如“纯文本测试”）和英文搜索；
   - XSS：打开 `send-xss` 投递的邮件，确认 iframe 的 sandbox 属性正确，没有 dialog 弹出，console 中没有脚本执行的痕迹，iframe 内的 DOM 中没有 script 和事件属性；
   - 外部图片：默认显示“已拦截”提示条，点击“显示图片”后图片的 src 变为 `/api/v1/proxy/image?...`。由于没有可控的公网图片，只断言 URL 被正确改写和签名，不断言图片加载成功，并在报告中说明；
   - 手机视口：左滑后出现“归档 / 删除”，点击“归档”后，服务器端这封邮件已移到 Archive；如果测试邮局没有 Archive 文件夹，就断言失败提示是否合理。只操作自己新发的邮件；
   - 批量选择 2 封自己新发的邮件，标为已读，确认服务器端已生效。
3. **写信相关的用例**（依赖 T-32，**保留 fixme**，先把用例写好）：发信、回复、草稿自动保存后重新打开、撤销发送。
4. 所有写操作只针对测试中新发的邮件，结束后清理；需要独立邮局时，复用 T-54 的临时邮局方案。

## 验收标准
- 在服务器上，`test/scripts/e2e.sh` 和 `test/scripts/e2e.sh --image` 都通过（写信相关用例保持 fixme）；`contract.sh` 仍然通过。报告中贴出实际输出。
- 报告列出：发现的前端或后端缺陷（附严重程度和复现步骤）、仍处于 fixme 的用例清单。
- 服务器上没有残留的临时容器、卷或网络（报告中贴出检查结果）。注意不要碰 `smail-t32-*` 等其他会话的容器。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
