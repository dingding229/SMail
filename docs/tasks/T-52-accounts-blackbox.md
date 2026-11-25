# T-52 账户接口契约测试 + 真实邮局黑盒测试（Codex 测试）

**项目根目录：`/Volumes/SSD/项目/SMail`**。先阅读 `docs/CONVENTIONS.md`（“测试服务器（强制）”一节）、`api/openapi.yaml` 中 accounts 和 providers 相关部分、`test/contract/README.md`。
**禁止在本机编译或测试**，一律使用 `scripts/remote.sh`。

## 背景
- T-11 账户管理已提交（7dfbdd3）。
- T-51 已提交，你报告的 5 个认证契约缺口我已补进契约，`allowed` 豁免表已清空（d5f0917），`contract.sh` 全部通过。
- accounts 的 POST、PATCH、test 三个接口已在契约中补充 422 响应。
- 开发会话正在做 T-12（同步引擎），会改动 `internal/`。本任务**只改 `test/`**。

## 要做的事
1. **扩展契约测试，覆盖账户和服务商接口**
   - 服务端启动时设置 `SMAIL_ALLOW_LOOPBACK_MAIL=true`，让它能连接测试邮局。
   - 测试进程所在的 Go 容器加入 `smail-test-net`，以便解析 `mail.smail.test`。请相应调整 `contract.sh`，不要给宿主机映射端口。
   - 覆盖以下接口：
     - `GET /providers`；
     - `GET /providers/detect`：分别用 gmail.com、qq.com、163.com、一个未知域名测试；
     - `POST /accounts/test`：成功、密码错误、端口不通；
     - `POST /accounts`：成功 201、连通失败 422 TestResult、`authType=oauth2` 返回 422 Error、各类校验失败（邮箱格式、端口、host、颜色）；
     - `GET /accounts`、`GET /accounts/{id}`，以及不存在的 id 返回 404；
     - `PATCH`：只改 label 和 color 时不做连通测试；改密码为错误值时返回 422，且原配置保留；
     - `DELETE` 返回 204，之后 GET 返回 404；
     - `POST /accounts/{id}/sync` 返回 202。
   - **安全断言**：任何账户响应、任何错误响应、以及服务端日志（捕获 stdout 和 stderr）中，都不得出现测试密码 `testpass`，也不得出现密文。
   - **SSRF**：在不开放环回的另一组服务实例上，host 填 `127.0.0.1`、`[::1]` 或 `169.254.169.254` 时，必须失败且不发起连接。开放环回时，`169.254.169.254` 仍要被拦截。
2. **整理覆盖率输出**：把“未覆盖 operation”分为“未实现（服务端 404 或 501）”和“已实现但无测试”两类。判断方法自定，在 README 中说明。
3. **为 T-12 预备的测试辅助**（不写依赖 T-12 的用例）：
   - 在 `test/` 下提供一个辅助工具，可以用 bob 通过 SMTP 给 alice 发一封带唯一标记的邮件，并能按这个标记清理。实现方式可以是 Python 脚本或 Go 包。
   - 提供一个 IMAP 断言工具，用于检查服务器端某封邮件的 \Seen 状态以及所在文件夹。
   - T-12 验收时会用到这两个工具。

## 约束
- 不能破坏测试邮局里的 12 封样例邮件。自己新建的数据要自己清理。
- 不修改 `test/` 以外的文件。发现契约与实现不一致时写在报告里，不要为了让测试通过而放宽断言。

## 验收标准
- `test/scripts/contract.sh` 在服务器上全部通过，报告中贴出实际输出。
- 报告列出：契约与实现的差异（如有）、分好类的覆盖率，以及新辅助工具的用法。

## 完成后
按 CONVENTIONS 第 5 条回复报告。**不要执行 git 写操作。**
