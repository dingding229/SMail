# T-68 用 GitHub 账号身份重写提交并发布 Docker 镜像（Codex 开发）

**项目根目录：`/Volumes/SSD/项目/SMail`**。远程仓库 `origin` = https://github.com/dingding229/SMail（公开，已推送 main，本仓库刚建立、无其他协作者）。本任务**由用户授权你执行 git 写操作和推送**，仅限下述步骤。禁止在本机编译或运行测试；不要碰 `smail-smoke`；不要读取、打印或改动任何密钥（仓库 Secrets `DOCKERHUB_USERNAME`、`DOCKERHUB_TOKEN` 已由用户配好）。

## 步骤
1. 本仓库设置提交身份（只设本仓库，不改全局）：
   - `git config user.name dingding229`
   - `git config user.email 116505223+dingding229@users.noreply.github.com`
2. 把 main 上**全部历史提交**的作者和提交者改成上述身份（当前都是 `ding ding <dingding@DingDings-MacBook-Air.local>`）：
   - 优先 `git filter-repo`（若未安装可用 `git filter-branch --env-filter`，加 `-f`）；
   - 提交信息、时间、内容、`Co-Authored-By` 行保持不变；
   - 完成后核对：`git log --format='%an <%ae> | %cn <%ce>' | sort | uniq -c` 只剩一种身份；提交数仍为原来的数量；`git diff <旧HEAD> HEAD` 为空。
   - filter-repo 会删除 origin，需要重新 `git remote add origin https://github.com/dingding229/SMail.git`。
3. `git push --force-with-lease origin main`（或先 fetch 再 force-with-lease）。工作区里未提交的改动不要提交、不要丢弃。
4. 强推会触发 `.github/workflows/docker.yml`。用 `gh run list -R dingding229/SMail` 找到这次运行，`gh run watch <id> -R dingding229/SMail --exit-status` 等它结束（用长 yield_time_ms，不要频繁轮询）。若没有自动触发，执行 `gh workflow run docker.yml -R dingding229/SMail --ref main`。
5. 失败时：用 `gh run view <id> --log-failed` 取关键错误行。若是工作流文件本身的问题，可修改 `.github/workflows/docker.yml`，以同一身份提交（信息以 `ci:` 开头，结尾保留 `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` 之外再加 Codex 无妨）、推送、再观察；若是 Dockerfile 或代码问题，**停下报告**，不要改业务代码。最多重试 3 轮。
6. 成功后用 Docker Hub 公开 API 确认镜像标签（不需要登录）：先从运行日志读出镜像名（形如 `<用户名>/smail`），再 `curl -s https://hub.docker.com/v2/repositories/<镜像名>/tags?page_size=10`，确认有 `latest` 和 `sha-xxxxxxx`，且包含 amd64、arm64 两种架构。

## 报告
- 身份重写前后核对结果（提交数、身份统计、内容 diff 是否为空）；
- 推送结果；
- Actions 运行 id、耗时、结论；
- Docker Hub 镜像名、标签与架构列表；
- 如有失败，关键错误行与你做过的修改。
