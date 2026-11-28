# T-70 验收：零配置启动、用户名登录、找回密码、备份恢复、关于与更新日志（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。

## 规则
- **禁止本机编译或测试**，一律用 `scripts/remote.sh`、`test/scripts/*.sh` 在测试服务器执行。
- 不要执行 git 写操作；不要碰 `smail-smoke` 容器、`smail-smoke-data` 卷和 `/root/docker/smail-smoke.env`；只使用 `smail-` 前缀资源与端口 25030–25039（25030 被 smoke 占用，不要用）。
- 不访问真实邮箱、真实 SMTP、真实 GitHub；需要时用本地假服务。报告中不得出现服务器地址、密钥、安装 Key、口令。
- 发现问题：**测试代码问题你自己修**（只改 `test/`）；**产品代码问题只报告**，写清复现步骤、期望与实际、涉及文件，不要改 `internal/`、`web/`。

## 背景
后端 T-21（`docs/tasks/T-21-account-backup-changelog.md`）与前端 T-43（`docs/tasks/T-43-account-backup-about-frontend.md`）已完成。另外规划者把 compose 默认绑定改成了 `0.0.0.0`（`SMAIL_BIND_IP` 默认值），文档已同步。

## 验收内容
1. **全量流水线**：Go（build/vet/gofmt/test）、契约测试、前端（typecheck/lint/vitest/build）、现有 e2e 全部通过。
2. **新增 e2e（Playwright，放 `test/e2e/specs/`）**，基于真实后端容器（测试用临时容器，不复用 smoke）：
   - 首次启动无环境变量：从容器日志读取安装 Key → 初始化页注册（用户名/密码/邮箱）→ 用户名登录成功；错误 Key 被拒；初始化后日志与 `install-key.txt` 不再有 Key。
   - 登录：用户名大小写不敏感；错误凭据统一提示。
   - 找回密码：配置一个指向本地假 SMTP 的发信账户 → 请求重置 → 从假 SMTP 取验证码 → 重置成功、旧会话失效、新密码可登录；不存在的用户同样显示统一提示；`/app/smail reset-password` 命令可用。
   - 设置·账户资料：修改用户名/邮箱需当前密码；`resetAvailable` 提示正确。
   - 备份：设置口令 → 立即备份 → 下载文件（校验非空且不是明文 SQLite）→ 制造数据变化 → 上传恢复（错误口令被拒）→ 服务重启后需重新登录 → 数据回到备份时状态，且恢复前自动生成了保护备份；定时备份轮转可在契约层覆盖则说明。
   - 关于：版本/commit 显示；更新检查用假 GitHub 服务（通过 `SMAIL_UPDATE_REPO` 或等效方式指向本地）显示新版本与侧栏红点；关闭开关后不再请求。
   - 老实例升级：用当前 `main`（升级前代码，可从 git 取上一提交构建）创建并初始化一个实例，再换新镜像启动，`admin` + 原密码可登录。
3. **零配置 compose**：空目录只放仓库的 `docker-compose.yml`（项目名 `smail-t70`，端口用 `SMAIL_HOST_PORT=25033`，镜像用本次构建的本地标签），`docker compose up -d` 能启动、健康检查通过、默认绑定为 `0.0.0.0`。
4. 截图检查前端在 390 与 1440 宽度、亮暗主题下初始化页、登录页、找回密码、备份、关于页无明显布局问题（附截图路径）。

## 收尾
- 删除本任务创建的全部临时容器、数据卷、镜像、compose 项目，并确认不存在。
- 报告：每项结果（通过/失败）、新增测试文件、发现的产品问题清单（按严重程度）、清理确认。
