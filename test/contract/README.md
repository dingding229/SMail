# 黑盒契约测试

运行 `test/scripts/contract.sh`。脚本通过 `scripts/remote.sh go` 在测试服务器的 Go 容器内运行，绝不启动或停止测试邮局。测试先在临时目录构建 `./cmd/smail`（`-mod=readonly`），再为每组场景启动独立进程、临时 SQLite 数据目录和随机密钥；退出时停止进程并清理临时文件。无需真实邮箱或凭据。

使用独立模块，固定 `libopenapi-validator` v0.13.0 和 `libopenapi`，它们支持 OpenAPI 3.1；当前服务器 Go 1.25 无法使用需要 Go 1.26 的新版。每个契约内 HTTP 请求和响应均由校验器检查，认证场景额外检查 JSON Content-Type 与 Error；刻意构造的非法输入应被请求校验器拒绝。未定义路径的 404、SPA 回退不属于 OpenAPI operation，单独断言。覆盖率由实际请求触发，进程结束时列出所有未覆盖的 operation。

契约没有声明但实现返回的安全/边界错误只按具体 method/path/status 在测试中列为已知缺口；这些响应仍通过契约中的 Error schema 校验，不能以此隐藏其他状态或响应体不匹配。若契约补充了对应状态，测试会要求移除豁免。覆盖率不代表每个 operation 的所有状态或业务逻辑已测完。

`TestTOTP` 用临时 secret 计算当前及下一时间步的一次性密码，验证服务端接受、重放拒绝。测试只用虚构数据；真实密钥和令牌不得放进测试日志或仓库。后续如需测试非 JSON 响应（如附件、SSE），需扩展 `call` 的 Content-Type 检查及流读取方式，不能直接沿用当前认证场景的 JSON 假设。
