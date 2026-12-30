# SMail 邮箱聚合 — 开发计划（v0.1 待确认）

## 1. 目标与范围

一个自托管的多邮箱聚合 Web 应用：把 Gmail、Outlook、QQ、163/126、自建邮局等多个账户的邮件统一收、看、搜、发。

- 后端 Go，前端独立工程，**一个 Docker 镜像**同时提供 API 和静态前端
- 桌面 / 平板 / 手机自适应，可安装为 PWA，支持新邮件推送通知

**MVP（v1.0）功能**
1. 应用登录（单用户：首次启动设置管理员密码，可选 TOTP 二步验证）
2. 添加邮箱账户：选服务商预设自动填 IMAP/SMTP；自建邮局手填主机/端口/加密方式；保存前连通性测试
3. 统一收件箱（所有账户合并）+ 按账户 / 文件夹浏览
4. 邮件阅读：HTML 安全渲染、默认拦截外链图片、附件下载
5. 操作：已读/未读、星标、删除、移动、批量操作（回写到服务器）
6. 写信：选发件账户、回复/全部回复/转发、附件、草稿
7. 搜索：本地全文检索（主题/发件人/正文）
8. 实时：IMAP IDLE + 轮询，SSE 推送到前端，Web Push 推送到 PWA

**不在 v1.0**：日历/联系人同步、邮件规则过滤、多语言以外的主题系统、POP3（视需要再加）。

## 2. 服务商接入方案

| 服务商 | 收 | 发 | 认证 | 注意点 |
|---|---|---|---|---|
| Gmail | imap.gmail.com:993 | smtp.gmail.com:465 | OAuth2 (XOAUTH2) 或 应用专用密码 | OAuth 需用户自建 Google Cloud 客户端；标签映射为文件夹 |
| Outlook / Hotmail / M365 | outlook.office365.com:993 | smtp.office365.com:587 STARTTLS | **只能 OAuth2**（微软已关闭基本认证） | 需用户在 Azure 注册应用 |
| QQ / Foxmail | imap.qq.com:993 | smtp.qq.com:465 | 授权码 | 需在 QQ 邮箱设置里开启 IMAP |
| 163 / 126 / yeah | imap.163.com:993 | smtp.163.com:465 | 授权码 | **必须发送 IMAP ID 命令**，否则报 “Unsafe Login” |
| 阿里/腾讯企业邮等 | 预设 | 预设 | 密码/授权码 | 作为预设项 |
| 自建邮局 | 自定义 | 自定义 | 密码 | 支持 SSL/STARTTLS/明文、可选忽略证书校验 |

服务商预设放在一份 `providers.yaml`，便于后续扩充；另外按邮箱域名做自动识别（含 MX 推断）。

## 3. 技术选型

**后端（Go 1.27.5+）**
- HTTP：`chi` 路由，`/api/*` 为接口，其余路径回落到前端静态文件（SPA fallback）
- IMAP：`emersion/go-imap/v2`（IDLE、UID、ID 扩展）
- SMTP：`emersion/go-smtp` + `go-sasl`（PLAIN / LOGIN / XOAUTH2）
- MIME 解析与组装：`emersion/go-message`，字符集兼容 GBK/GB2312/Big5
- HTML 清洗：`microcosm-cc/bluemonday`
- OAuth2：`golang.org/x/oauth2`
- 存储：**SQLite（`modernc.org/sqlite`，纯 Go 无 CGO）+ FTS5 全文检索**，通过 Repository 接口预留 PostgreSQL（`pgx`）；附件/原文缓存在数据卷
- 凭据：AES-256-GCM 加密存库，主密钥来自环境变量 `SMAIL_SECRET_KEY`
- 认证：Session Cookie（HttpOnly + SameSite）+ CSRF；密码 argon2id
- 推送：SSE（在线）+ Web Push / VAPID（`SherClockHolmes/webpush-go`）
- 同步模型：每个账户一个 worker；INBOX 走 IDLE，其他文件夹定时增量（UIDVALIDITY + UIDNEXT / CONDSTORE）；正文按需拉取并缓存

**前端（独立工程 `web/`）**
- Vue 3 + TypeScript + Vite + Pinia + Vue Router
- UI：自研设计系统（由 agy 设计），可基于 Tailwind CSS
- PWA：`vite-plugin-pwa`（manifest、Service Worker、离线壳、推送）
- 布局：桌面三栏（账户/文件夹 · 列表 · 阅读），平板两栏，手机单栏堆叠导航；支持暗色模式
- 邮件正文在 `sandbox` iframe 中渲染

**部署**
- 多阶段 Dockerfile：`node` 构建前端 → `golang` 构建后端（前端产物 `embed` 进二进制或拷入 `/app/web`）→ `distroless/static` 运行
- 单镜像、单端口（默认 8080），数据卷 `/data`
- `docker-compose.yml` 示例；HTTPS 交给反向代理（PWA 需 HTTPS）
- 开发时前后端可分别启动（Vite dev server 代理 `/api`）

## 4. 目录结构

```
SMail/
├── cmd/smail/            # main 入口
├── internal/
│   ├── api/              # HTTP handlers、中间件
│   ├── auth/             # 应用登录、session
│   ├── account/          # 账户管理、providers 预设
│   ├── mail/imap/        # IMAP 客户端、同步 worker
│   ├── mail/smtp/        # 发信
│   ├── mail/mime/        # 解析/组装/清洗
│   ├── oauth/            # Gmail/Outlook OAuth
│   ├── store/            # SQLite、迁移、FTS
│   ├── push/             # SSE、Web Push
│   └── crypto/           # 凭据加密
├── api/openapi.yaml      # 前后端契约（由我编写）
├── web/                  # 前端工程（agy 负责）
├── test/                 # 集成/E2E 测试（codex-测试负责）
├── deploy/               # Dockerfile、compose
└── docs/                 # 计划、任务卡、评审记录
```

## 5. 分工与协作流程

| 角色 | 承担者 | 职责 |
|---|---|---|
| 规划 / 派单 / 审核 | Claude（我） | 写 OpenAPI 契约、任务卡、代码评审、验收、合并 |
| 后端开发 | Codex 会话 `01a21333-…` | Go 后端、Dockerfile |
| 前端 + UI 设计 | agy 会话 `d9884d0f-…`（computer use 操作） | 设计稿/设计规范、前端实现、PWA |
| 测试 | Codex 会话 `01a21332-…` | 单元/集成/E2E 测试、测试报告 |

**流程**
1. 项目 `git init`，主分支 `main`；每个任务一个分支 `feat/<id>`
2. 我把任务卡写到 `docs/tasks/T-xx.md`（目标、接口、验收标准），再派发给对应会话
3. 完成后我审 diff：契约一致性、安全、错误处理、代码质量；不合格打回并附意见
4. 审核通过 → 派测试任务 → 测试通过后合入 `main`
5. 契约先行：后端和前端都对照 `api/openapi.yaml`，前端可用 mock 并行开发

## 6. 里程碑与任务拆分

| 阶段 | 任务 | 负责 | 依赖 |
|---|---|---|---|
| **M0 基础** | T-00 仓库骨架、OpenAPI 契约、providers.yaml | 我 | — |
| | T-01 UI 设计规范与三种尺寸的关键页面设计 | agy | T-00 |
| | T-02 测试基建：docker 化 IMAP/SMTP 测试服务器（GreenMail 或 Dovecot+Postfix）、CI 脚本 | 测试 | T-00 |
| **M1 后端核心** | T-10 配置、SQLite 迁移、凭据加密、应用登录 | 开发 | T-00 |
| | T-11 账户管理 + 连通性测试 + 预设/自动识别（含 163 IMAP ID） | 开发 | T-10 |
| | T-12 IMAP 同步引擎（文件夹、增量、IDLE、正文按需拉取、FTS） | 开发 | T-11 |
| | T-13 邮件查询/操作 API（列表、统一收件箱、标记、移动、删除、搜索） | 开发 | T-12 |
| **M2 前端** | T-20 前端工程骨架、设计系统组件、响应式布局、登录 | agy | T-01 |
| | T-21 账户管理页、邮件列表、阅读页、搜索 | agy | T-20 |
| **M3 发信与 OAuth** | T-30 SMTP 发信、回复/转发、附件、草稿 | 开发 | T-13 |
| | T-31 Gmail/Outlook OAuth2 流程 | 开发 | T-11 |
| | T-32 写信编辑器、OAuth 授权页 | agy | T-21 |
| **M4 实时与交付** | T-40 SSE + Web Push 后端 | 开发 | T-12 |
| | T-41 PWA（安装、离线壳、通知） | agy | T-21 |
| | T-42 多阶段 Dockerfile、compose、健康检查 | 开发 | 全部 |
| **测试（贯穿）** | T-5x 每个模块完成后的单元/集成测试；最终 E2E（Playwright，桌面/平板/手机三视口）+ 真实账户冒烟清单 | 测试 | 各模块 |

M1 与 T-01/T-20 并行推进；预计顺序：M0 → (M1 ∥ M2) → M3 → M4 → 总体验收。

## 7. 安全要点
- 邮箱凭据/OAuth token 加密存储，日志脱敏
- 邮件 HTML 后端清洗 + 前端 sandbox iframe + CSP；外链图片默认代理/拦截（防追踪）
- 登录限流、session 过期、CSRF 防护
- 容器非 root 运行

## 8. 已确认的决定（2026-11-25）
1. 前端：Vue 3 + TypeScript + Vite
2. 单用户（首次启动设置密码，可选 TOTP）
3. 数据库：先用 SQLite；`internal/store` 定义 Repository 接口，SQL 方言隔离，**预留 PostgreSQL 实现**（`SMAIL_DB_DRIVER=sqlite|postgres`），全文检索也走接口（SQLite FTS5 / PG tsvector）
4. Gmail：应用专用密码为默认，OAuth2 可选；Outlook：OAuth2
5. 不做 POP3
6. **UI 设计稿完成后需用户确认，才能进入前端实现（T-20）**
