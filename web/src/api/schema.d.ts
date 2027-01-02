/**
 * Generated declarations consumed by the frontend API client.
 */

export interface paths {
    "/health": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 健康检查 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            /** @example ok */
                            status?: string;
                            version?: string;
                        };
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/setup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 是否已完成首次设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            initialized: boolean;
                            /** @constant */
                            installKeyRequired: true;
                        };
                    };
                };
            };
        };
        put?: never;
        /** 凭一次性安装 Key 设置管理员（仅未初始化时可用，否则 409） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        installKey: string;
                        username: components["schemas"]["Username"];
                        password: string;
                        /** Format: email */
                        email: string;
                    };
                };
            };
            responses: {
                200: components["responses"]["Session"];
                400: components["responses"]["Error"];
                /** @description install_key_invalid（安装 Key 无效）或 csrf_failed */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                409: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
                500: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 用户名和密码登录（统一凭据错误，失败限流） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        /** @description 用户名不区分大小写 */
                        username: string;
                        password: string;
                        /** @description 开启 TOTP 后必填 */
                        totpCode?: string;
                    };
                };
            };
            responses: {
                200: components["responses"]["Session"];
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 用户名登录（/auth/login 的别名） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        /** @description 用户名不区分大小写 */
                        username: string;
                        password: string;
                        /** @description 开启 TOTP 后必填 */
                        totpCode?: string;
                    };
                };
            };
            responses: {
                200: components["responses"]["Session"];
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/password-reset/request": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 请求邮件验证码；无论账号是否匹配、是否可发送或已限流，均返回 202 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ResetIdentity"];
                };
            };
            responses: {
                /** @description 请求已接收 */
                202: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                400: components["responses"]["Error"];
                403: components["responses"]["Error"];
                413: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/password-reset/confirm": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 确认验证码并重置密码，注销全部会话，保留 TOTP */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ResetIdentity"] & {
                        code: string;
                        newPassword: string;
                    };
                };
            };
            responses: {
                /** @description 已修改密码 */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                /** @description reset_code_invalid（错误、已过期或尝试次数耗尽）或 invalid_input */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                403: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
                500: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 退出登录 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 当前会话（前端启动时调用，未登录 401） */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                200: components["responses"]["Session"];
                401: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/password": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** 修改密码 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        oldPassword: string;
                        newPassword: string;
                    };
                };
            };
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                403: components["responses"]["CurrentPasswordForbidden"];
                409: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
                500: components["responses"]["Error"];
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/totp": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 生成 TOTP 密钥（返回 otpauth URI，需 /auth/totp/enable 确认） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            secret?: string;
                            otpauthUri?: string;
                        };
                    };
                };
            };
        };
        /** 关闭 TOTP（须提交当前密码） */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        password: string;
                    };
                };
            };
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                403: components["responses"]["CurrentPasswordForbidden"];
                409: components["responses"]["Error"];
                413: components["responses"]["Error"];
                429: components["responses"]["Error"];
                500: components["responses"]["Error"];
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/auth/totp/enable": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 用一次验证码确认开启 TOTP */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        code: string;
                    };
                };
            };
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                422: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/providers": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 服务商预设列表 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Provider"][];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/providers/detect": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 根据邮箱地址识别服务商（域名匹配 + MX 推断），识别不到返回 provider=null 和猜测的服务器 */
        get: {
            parameters: {
                query: {
                    email: string;
                };
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            provider?: components["schemas"]["Provider"] | null;
                            imap?: components["schemas"]["ServerConfig"];
                            smtp?: components["schemas"]["ServerConfig"];
                        };
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 账户列表 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Account"][];
                    };
                };
            };
        };
        put?: never;
        /** 添加账户（会先做连通性测试，失败返回 422 及 TestResult） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AccountInput"];
                };
            };
            responses: {
                /** @description Created */
                201: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Account"];
                    };
                };
                400: components["responses"]["Error"];
                /** @description 连接失败（TestResult）或输入不合法，例如 authType=oauth2 须通过 /oauth/{provider}/start 添加（Error） */
                422: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TestResult"] | components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 仅测试连通性，不保存 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AccountInput"];
                };
            };
            responses: {
                /** @description 测试结果（ok 字段表示成功与否） */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TestResult"];
                    };
                };
                400: components["responses"]["Error"];
                /** @description 输入不合法（例如 authType=oauth2 须通过授权入口添加） */
                422: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: components["parameters"]["AccountId"];
            };
            cookie?: never;
        };
        /** 账户详情 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    accountId: components["parameters"]["AccountId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Account"];
                    };
                };
                404: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        /** 删除账户及其本地缓存（不影响服务器上的邮件） */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    accountId: components["parameters"]["AccountId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        options?: never;
        head?: never;
        /** 修改账户（名称、颜色、签名、服务器、凭据、启用状态；凭据字段为空表示不修改） */
        patch: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    accountId: components["parameters"]["AccountId"];
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AccountPatch"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Account"];
                    };
                };
                400: components["responses"]["Error"];
                404: components["responses"]["Error"];
                /** @description 修改服务器或凭据后连通性测试失败（TestResult，未保存），或输入不合法（Error） */
                422: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TestResult"] | components["schemas"]["Error"];
                    };
                };
            };
        };
        trace?: never;
    };
    "/accounts/{accountId}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 立即触发同步 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    accountId: components["parameters"]["AccountId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description Accepted */
                202: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/{provider}/start": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 开始 OAuth 授权，302 跳转到服务商。provider=gmail|outlook。accountId 可选（重新授权已有账户） */
        get: {
            parameters: {
                query?: {
                    accountId?: string;
                };
                header?: never;
                path: {
                    provider: "gmail" | "outlook";
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description Redirect */
                302: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                /** @description 跨站发起授权被拒绝 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/{provider}/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * OAuth 回调，完成后 302 跳到前端 /accounts?oauth=success&accountId=...；失败时 /accounts?oauth=error&reason=<代码>。
         *     reason 为固定枚举，不含服务商原文：access_denied、invalid_state、exchange_failed、identity_failed、email_mismatch、connection_failed、unavailable。
         *     本接口豁免跨站检查（服务商跳转回来），但严格校验会话绑定的一次性 state。
         */
        get: {
            parameters: {
                query?: {
                    code?: string;
                    state?: string;
                };
                header?: never;
                path: {
                    provider: "gmail" | "outlook";
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description Redirect */
                302: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 哪些 OAuth 服务商已配置（环境变量或设置页保存的客户端） */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            gmail?: boolean;
                            outlook?: boolean;
                        };
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/clients": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * 各 OAuth 服务商的客户端配置（不返回 Client Secret）
         * @description 环境变量优先：服务商在环境变量中配置时 `source=env`，只读；否则可在设置页保存（`source=settings`）。
         *     `redirectUri` 由 `SMAIL_BASE_URL` 推导，管理员需原样填入 Google Cloud / Microsoft Entra 的应用注册。
         */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["OAuthClient"][];
                    };
                };
                401: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/clients/{provider}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                provider: "gmail" | "outlook";
            };
            cookie?: never;
        };
        get?: never;
        /** 保存 OAuth 客户端（Client Secret 加密保存，保存后立即生效，无需重启） */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    provider: "gmail" | "outlook";
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["OAuthClientInput"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["OAuthClient"];
                    };
                };
                400: components["responses"]["Error"];
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
                /** @description 该服务商由环境变量配置，不能在界面修改 */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        /** 删除界面保存的 OAuth 客户端。已授权的账户保留，但令牌刷新失败后会变为 auth_error */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    provider: "gmail" | "outlook";
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description 已删除 */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
                /** @description 该服务商由环境变量配置，不能在界面删除 */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 地址自动补全。从已同步邮件的发件人/收件人中聚合，按最近往来与频次排序 */
        get: {
            parameters: {
                query: {
                    q: string;
                    limit?: number;
                };
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            name?: string;
                            address: string;
                            /** Format: date-time */
                            lastSeenAt?: string;
                            count?: number;
                        }[];
                    };
                };
                400: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/folders": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 文件夹列表（可按账户过滤；含统一视图用的 role） */
        get: {
            parameters: {
                query?: {
                    accountId?: string;
                };
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Folder"][];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * 邮件列表（按 date 倒序）。统一视图：不传 accountId/folderId，传 role（默认 inbox）即合并所有账户同 role 文件夹。
         *     q 为全文搜索（主题/发件人/收件人/正文），可与其他过滤叠加。
         */
        get: {
            parameters: {
                query?: {
                    accountId?: string;
                    folderId?: string;
                    role?: components["schemas"]["FolderRole"];
                    q?: string;
                    unread?: boolean;
                    starred?: boolean;
                    hasAttachments?: boolean;
                    cursor?: string;
                    limit?: number;
                };
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            items: components["schemas"]["MessageSummary"][];
                            nextCursor?: string | null;
                        };
                    };
                };
                400: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/otp/latest": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 所有账户收件箱中最新一条未过期的验证码（供收件箱顶部浮条使用） */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            messageId: string;
                            accountId: string;
                            from: components["schemas"]["Address"];
                            subject?: string;
                            /** Format: date-time */
                            receivedAt: string;
                            otp: components["schemas"]["Otp"];
                        };
                    };
                };
                /** @description 没有未过期的验证码，或已关闭验证码提取 */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                401: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        /** 邮件详情（正文按需从服务器拉取并缓存；读取不会自动标记已读，由前端调用 PATCH） */
        get: {
            parameters: {
                query?: {
                    /** @description true 时 html 中保留外部图片（经 /proxy/image 代理）；默认拦截 */
                    allowRemoteImages?: boolean;
                };
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MessageDetail"];
                    };
                };
                401: components["responses"]["Error"];
                404: components["responses"]["Error"];
                502: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        /** 删除（移动到该账户回收站；已在回收站中则彻底删除） */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        options?: never;
        head?: never;
        /** 修改单封邮件标记 */
        patch: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["FlagPatch"];
                };
            };
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        trace?: never;
    };
    "/messages/{messageId}/translate": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 翻译邮件主题和正文 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["TranslateRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MailTranslation"];
                    };
                };
                /** @description invalid_input：参数无效；upstream_blocked：目标地址不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description ai_busy：AI 请求正在运行；translation_quota_exceeded：达到每日字符上限；upstream_rate_limited：上游限流或额度不足 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_auth_failed：上游鉴权失败；upstream_connection_failed：上游连接或服务失败；upstream_format_error：上游响应无效；upstream_error：无法读取上游邮件 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/ai/summary": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 生成邮件摘要 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: {
                content: {
                    "application/json": components["schemas"]["MailAIRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MailSummaryAI"];
                    };
                };
                /** @description invalid_input：参数无效；upstream_blocked：目标地址不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description ai_busy：AI 请求正在运行；translation_quota_exceeded：达到每日字符上限；upstream_rate_limited：上游限流或额度不足 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_auth_failed：上游鉴权失败；upstream_connection_failed：上游连接或服务失败；upstream_format_error：上游响应无效；upstream_error：无法读取上游邮件 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/ai/extract": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 提取邮件结构化信息 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: {
                content: {
                    "application/json": components["schemas"]["MailAIRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MailExtractionAI"];
                    };
                };
                /** @description invalid_input：参数无效；upstream_blocked：目标地址不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description ai_busy：AI 请求正在运行；translation_quota_exceeded：达到每日字符上限；upstream_rate_limited：上游限流或额度不足 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_auth_failed：上游鉴权失败；upstream_connection_failed：上游连接或服务失败；upstream_format_error：上游响应无效；upstream_error：无法读取上游邮件 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/raw": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 下载原始 .eml */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description message/rfc822 */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "message/rfc822": unknown;
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/attachments/{attachmentId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 下载附件（inline=true 时 Content-Disposition 为 inline，用于预览图片/PDF） */
        get: {
            parameters: {
                query?: {
                    inline?: boolean;
                    /** @description 签名过期时间（Unix 秒）；与 sig 一起使用 */
                    exp?: number;
                    /** @description 服务端 HMAC 签名。带有效 sig+exp 时无需会话 Cookie（供 sandbox iframe 内的 cid 图片使用） */
                    sig?: string;
                };
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                    attachmentId: string;
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description 附件二进制，Content-Type 为附件自身的 MIME 类型 */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "*/*": string;
                    };
                };
                401: components["responses"]["Error"];
                403: components["responses"]["Error"];
                404: components["responses"]["Error"];
                502: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/thread": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 同会话的其他邮件（按 References/In-Reply-To/主题归并，同账户内） */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MessageSummary"][];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/batch": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 批量操作 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        ids: string[];
                        /** @enum {string} */
                        action: "markRead" | "markUnread" | "star" | "unstar" | "delete" | "move" | "archive" | "markSpam";
                        /** @description action=move 时必填，且须与邮件同账户 */
                        targetFolderId?: string;
                    };
                };
            };
            responses: {
                /** @description 每项结果 */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            succeeded?: string[];
                            failed?: {
                                id?: string;
                                error?: string;
                            }[];
                        };
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/proxy/image": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 外链图片代理（防追踪、防混合内容；只允许 http/https 图片，限制大小，禁止内网地址） */
        get: {
            parameters: {
                query: {
                    url: string;
                    /** @description 签名过期时间（Unix 秒） */
                    exp: number;
                    /** @description 服务端 HMAC 签名（覆盖 url+exp），防止被当作开放代理；带有效签名时无需会话 Cookie */
                    sig: string;
                };
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description image/* */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                400: components["responses"]["Error"];
                403: components["responses"]["Error"];
                502: components["responses"]["Error"];
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/drafts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 保存草稿（存到账户的草稿箱） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ComposeInput"];
                };
            };
            responses: {
                /** @description Created */
                201: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            /** @description 草稿对应的 messageId */
                            draftId?: string;
                        };
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/drafts/{draftId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** 更新草稿（替换旧草稿） */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    draftId: string;
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ComposeInput"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            draftId?: string;
                        };
                    };
                };
            };
        };
        post?: never;
        /** 删除草稿 */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    draftId: string;
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/uploads": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 上传写信附件（临时存储 24h），返回 uploadId 供 send/draft 引用 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "multipart/form-data": {
                        /** Format: binary */
                        file?: string;
                    };
                };
            };
            responses: {
                /** @description Created */
                201: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            uploadId?: string;
                            filename?: string;
                            size?: number;
                            contentType?: string;
                        };
                    };
                };
                400: components["responses"]["Error"];
                413: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/send": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 发送邮件（成功后追加到该账户“已发送”，若有 draftId 则删除草稿；Gmail/Outlook 服务器自动保存已发送的不重复追加） */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ComposeInput"];
                };
            };
            responses: {
                /** @description Accepted */
                202: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            /** @description RFC5322 Message-ID */
                            messageId: string;
                            /** @description SMTP 已接收，但后续步骤（追加到已发送、删除草稿、设置 Answered）失败时的说明。有 warning 也表示已发出，客户端不得据此重发 */
                            warning?: string | null;
                        };
                    };
                };
                400: components["responses"]["Error"];
                422: components["responses"]["Error"];
                /** @description 发件过于频繁 */
                429: {
                    headers: {
                        "Retry-After"?: number;
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                502: components["responses"]["Error"];
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * SSE 事件流（text/event-stream）。事件类型（event 字段）：
         *     - message.new      data: MessageSummary（含 otp，可直接更新顶部浮条）
         *     - message.updated  data: { id, flags?: Flags, snippet?: string, otp?: Otp|null }（后台补取摘要或识别出验证码后也会发送）
         *     - message.deleted  data: { id }
         *     - folder.updated   data: Folder（未读数变化）
         *     - account.status   data: { id, status, lastError }
         *     - sync.progress    data: { accountId, folderId, done, total }
         *     - reset            data: {}  Last-Event-ID 太旧、已不在服务端缓存时发送；客户端应重新拉取列表、文件夹和计数
         *     每 25s 发送注释行心跳。断线重连支持 Last-Event-ID。
         */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description text/event-stream */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "text/event-stream": unknown;
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/push/vapid-key": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 获取 Web Push VAPID 公钥（服务端首次启动自动生成并持久化） */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": {
                            publicKey?: string;
                        };
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/push/subscriptions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 注册浏览器推送订阅 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        endpoint: string;
                        keys: {
                            p256dh?: string;
                            auth?: string;
                        };
                        deviceName?: string;
                    };
                };
            };
            responses: {
                /** @description Created */
                201: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        /** 取消推送订阅 */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": {
                        endpoint: string;
                    };
                };
            };
            responses: {
                /** @description No Content */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 应用设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Settings"];
                    };
                };
            };
        };
        /** 更新应用设置 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["Settings"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Settings"];
                    };
                };
                400: components["responses"]["Error"];
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/translation": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取邮件翻译设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TranslationSettings"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 更新邮件翻译设置（仅更新提交字段） */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["TranslationSettingsUpdate"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TranslationSettings"];
                    };
                };
                /** @description invalid_input：参数无效；upstream_blocked：目标地址不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/ai": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取邮件 AI设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AISettings"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 更新邮件 AI设置（仅更新提交字段） */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AISettingsUpdate"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AISettings"];
                    };
                };
                /** @description invalid_input：参数无效；upstream_blocked：目标地址不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/ai/test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 测试 AI 配置；上游失败在 HTTP 200 的 error 字段返回 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AITestResult"];
                    };
                };
                /** @description unauthorized：需要登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：CSRF 校验失败；ai_disabled：AI 未启用或未配置；translation_disabled：引擎未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求体过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description ai_busy：AI 请求正在运行；translation_quota_exceeded：达到每日字符上限；upstream_rate_limited：上游限流或额度不足 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/telegram": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 Telegram 设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TelegramSettings"];
                    };
                };
                /** @description unauthorized：未登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 更新 Telegram 设置 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["TelegramSettingsUpdate"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TelegramSettings"];
                    };
                };
                /** @description invalid_input：无效参数；telegram_blocked：代理或跳转被阻止 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：未登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/telegram/test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 使用 getMe 测试；Bot API 错误通常在 HTTP 200 的 error 返回 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TelegramTest"];
                    };
                };
                /** @description unauthorized：未登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_unconfigured：缺少 Bot Token；telegram_disabled：未启用；telegram_changed：设置已变更 */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/telegram/bind-code": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 签发 10 分钟有效的一次性私聊绑定码 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TelegramBindCode"];
                    };
                };
                /** @description invalid_input：无效参数；telegram_blocked：代理或跳转被阻止 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized：未登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_unconfigured：缺少 Bot Token；telegram_disabled：未启用；telegram_changed：设置已变更 */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_rate_limited / ai_busy / translation_quota_exceeded / upstream_rate_limited：请按错误码处理 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_auth_failed / telegram_connection_failed / telegram_rejected / telegram_poll_conflict / telegram_format_error：Bot API 错误；upstream_error / upstream_auth_failed / upstream_connection_failed / upstream_format_error：邮件或语言上游错误 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_timeout / upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/telegram/binding": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** 撤销 Telegram 私聊绑定、按钮及待发队列 */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description 已解绑 */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                /** @description unauthorized：未登录 */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/telegram/webapp/session": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 验证 Telegram initData 并签发单邮件票据 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["TelegramWebAppSession"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["TelegramWebAppTicket"];
                    };
                };
                /** @description invalid_input：无效参数；telegram_blocked：代理或跳转被阻止 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/telegram/webapp/messages/{messageId}": {
        parameters: {
            query: {
                /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                ticket: components["parameters"]["TelegramTicket"];
                allowRemoteImages?: boolean;
            };
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        /** 凭票据查看单封邮件，无需登录 Cookie */
        get: {
            parameters: {
                query: {
                    /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                    ticket: components["parameters"]["TelegramTicket"];
                    allowRemoteImages?: boolean;
                };
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MessageDetail"];
                    };
                };
                /** @description invalid_input：无效参数；telegram_blocked：代理或跳转被阻止 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_auth_failed / telegram_connection_failed / telegram_rejected / telegram_poll_conflict / telegram_format_error：Bot API 错误；upstream_error / upstream_auth_failed / upstream_connection_failed / upstream_format_error：邮件或语言上游错误 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/telegram/webapp/messages/{messageId}/translate": {
        parameters: {
            query: {
                /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                ticket: components["parameters"]["TelegramTicket"];
            };
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 凭票据翻译单封邮件 */
        post: {
            parameters: {
                query: {
                    /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                    ticket: components["parameters"]["TelegramTicket"];
                };
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["TranslateRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MailTranslation"];
                    };
                };
                /** @description invalid_input：无效参数；upstream_blocked：语言上游目标或跳转不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_rate_limited / ai_busy / translation_quota_exceeded / upstream_rate_limited：请按错误码处理 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_auth_failed / telegram_connection_failed / telegram_rejected / telegram_poll_conflict / telegram_format_error：Bot API 错误；upstream_error / upstream_auth_failed / upstream_connection_failed / upstream_format_error：邮件或语言上游错误 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_timeout / upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/telegram/webapp/messages/{messageId}/ai/summary": {
        parameters: {
            query: {
                /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                ticket: components["parameters"]["TelegramTicket"];
            };
            header?: never;
            path: {
                messageId: components["parameters"]["MessageId"];
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 凭票据总结单封邮件 */
        post: {
            parameters: {
                query: {
                    /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
                    ticket: components["parameters"]["TelegramTicket"];
                };
                header?: never;
                path: {
                    messageId: components["parameters"]["MessageId"];
                };
                cookie?: never;
            };
            requestBody?: {
                content: {
                    "application/json": components["schemas"]["MailAIRequest"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["MailSummaryAI"];
                    };
                };
                /** @description invalid_input：无效参数；upstream_blocked：语言上游目标或跳转不允许访问 */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed：表单令牌无效；telegram_unavailable：未开放小程序；telegram_init_invalid：Telegram 身份无效或未绑定；telegram_ticket_invalid：票据无效；translation_disabled / ai_disabled：所需功能未启用 */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found：邮件不存在或已移动 */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description invalid_input：请求或正文过大 */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_rate_limited / ai_busy / translation_quota_exceeded / upstream_rate_limited：请按错误码处理 */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal：服务内部错误 */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_auth_failed / telegram_connection_failed / telegram_rejected / telegram_poll_conflict / telegram_format_error：Bot API 错误；upstream_error / upstream_auth_failed / upstream_connection_failed / upstream_format_error：邮件或语言上游错误 */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description telegram_timeout / upstream_timeout：上游请求超时 */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/profile": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取管理员资料和邮件找回能力 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Profile"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 验证当前密码后修改管理员资料 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["ProfileUpdate"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Profile"];
                    };
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized（会话无效或已过期） */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                403: components["responses"]["CurrentPasswordForbidden"];
                /** @description conflict / backup_busy / backup_key_mismatch / backup_schema_newer */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description rate_limited */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/backup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取备份设置 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["BackupSettings"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 更新备份计划或口令 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["BackupSettingsUpdate"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["BackupSettings"];
                    };
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized（会话无效或已过期） */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                403: components["responses"]["CurrentPasswordForbidden"];
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description rate_limited */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/backups": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出本地加密备份 */
        get: {
            parameters: {
                query?: never;
                header: {
                    "X-CSRF-Token": components["parameters"]["BackupCSRF"];
                };
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["BackupInfo"][];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        /** 从一致性快照生成加密备份 */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                201: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["BackupInfo"];
                    };
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description conflict / backup_busy / backup_key_mismatch / backup_schema_newer */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/backups/{name}/download": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: string;
            };
            cookie?: never;
        };
        /** 下载指定加密备份 */
        get: {
            parameters: {
                query?: never;
                header: {
                    "X-CSRF-Token": components["parameters"]["BackupCSRF"];
                };
                path: {
                    name: string;
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/octet-stream": string;
                    };
                };
                /** @description 部分下载 */
                206: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/octet-stream": string;
                    };
                };
                /** @description 未修改 */
                304: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description Range 不可满足 */
                416: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/backups/{name}": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: string;
            };
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** 删除指定加密备份 */
        delete: {
            parameters: {
                query?: never;
                header?: never;
                path: {
                    name: string;
                };
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                204: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content?: never;
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description not_found */
                404: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/backups/restore": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 上传加密备份；先提交 currentPassword 与 passphrase，再提交 file */
        post: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "multipart/form-data": {
                        currentPassword: string;
                        passphrase: string;
                        /** Format: binary */
                        file: string;
                    };
                };
            };
            responses: {
                /** @description OK */
                202: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["BackupRestoreResult"];
                    };
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized（会话无效或已过期） */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                403: components["responses"]["CurrentPasswordForbidden"];
                /** @description conflict / backup_busy / backup_key_mismatch / backup_schema_newer */
                409: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description rate_limited */
                429: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/about": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取构建版本与内置更新日志 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AboutInfo"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/about/update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 检查 GitHub 更新并缓存成功结果 6 小时 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AboutUpdate"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description update_check_failed */
                502: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description update_check_timeout */
                504: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/settings/about": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取更新检查的生效状态 */
        get: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody?: never;
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AboutSettings"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        /** 设置更新检查；环境变量强制关闭优先 */
        put: {
            parameters: {
                query?: never;
                header?: never;
                path?: never;
                cookie?: never;
            };
            requestBody: {
                content: {
                    "application/json": components["schemas"]["AboutSettings"];
                };
            };
            responses: {
                /** @description OK */
                200: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["AboutSettings"];
                    };
                };
                /** @description invalid_input / backup_invalid / backup_passphrase_invalid */
                400: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description unauthorized / auth_failed */
                401: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description csrf_failed / update_check_disabled */
                403: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description backup_too_large / invalid_input */
                413: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
                /** @description internal */
                500: {
                    headers: {
                        [name: string]: unknown;
                    };
                    content: {
                        "application/json": components["schemas"]["Error"];
                    };
                };
            };
        };
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        Username: string;
        ResetIdentity: {
            username?: string;
            email?: string;
        } & (unknown | unknown);
        Profile: {
            username: components["schemas"]["Username"];
            /** @description 已迁移但未设置的老实例为空 */
            email: string;
            notifyAccountId?: string;
            resetAvailable: boolean;
        };
        ProfileUpdate: {
            username: components["schemas"]["Username"];
            /** @description 空字符串表示清除 */
            email: string;
            /** @description 省略则保留；空字符串自动选择账户 */
            notifyAccountId?: string;
            currentPassword: string;
        };
        BackupSchedule: {
            enabled: boolean;
            /** @enum {string} */
            interval: "daily" | "weekly";
            /** @description UTC 时间；每周计划在周一执行 */
            time: string;
            keep: number;
        };
        BackupInfo: {
            name: string;
            size: number;
            /** Format: date-time */
            createdAt: string;
            /** @enum {string} */
            source: "manual" | "scheduled" | "pre-restore";
        };
        BackupSettings: {
            passphraseSet: boolean;
            schedule: components["schemas"]["BackupSchedule"];
            lastBackup?: components["schemas"]["BackupInfo"];
            lastError?: string;
        };
        BackupSettingsUpdate: {
            schedule?: components["schemas"]["BackupSchedule"];
            /** @description 至少 12 个字符；空字符串表示清除 */
            passphrase?: string;
            currentPassword?: string;
        };
        BackupRestoreResult: {
            /** @constant */
            restartRequired: true;
            preRestoreBackup: components["schemas"]["BackupInfo"];
        };
        AboutSettings: {
            updateCheck: boolean;
        };
        AboutInfo: {
            version: string;
            /** @description 开发构建可能为空 */
            commit: string;
            /** @description RFC3339 UTC；开发构建可能为空 */
            builtAt: string;
            changelog: {
                version: string;
                /** @description ISO 日期；未发布时为空 */
                date: string;
                sections: {
                    title: string;
                    items: string[];
                }[];
            }[];
        };
        AboutUpdate: {
            /** Format: date-time */
            checkedAt: string;
            latestVersion?: string;
            latestCommit?: string;
            releaseUrl?: string;
            /** @description 纯文本；不得作为 HTML 渲染 */
            notes?: string;
            updateAvailable: boolean;
        };
        Error: {
            /** @description 机器可读错误码，如 unauthorized, invalid_input, not_found, conflict, rate_limited, auth_failed, connect_failed, tls_failed, upstream_error, internal */
            code: string;
            /** @description 面向用户的中文说明 */
            message: string;
            details?: {
                [key: string]: unknown;
            };
        };
        /** @enum {string} */
        Security: "tls" | "starttls" | "none";
        /** @enum {string} */
        AuthType: "password" | "oauth2";
        ServerConfig: {
            host: string;
            port: number;
            security: components["schemas"]["Security"];
            /**
             * @description 仅自建邮局使用
             * @default false
             */
            skipTlsVerify: boolean;
        };
        Provider: {
            /** @example qq */
            id?: string;
            /** @example QQ 邮箱 */
            name?: string;
            domains?: string[];
            imap?: components["schemas"]["ServerConfig"];
            smtp?: components["schemas"]["ServerConfig"];
            authTypes?: components["schemas"]["AuthType"][];
            /** @enum {string|null} */
            oauthProvider?: "gmail" | "outlook" | null;
            /** @description 如何开启 IMAP / 获取授权码的说明链接 */
            helpUrl?: string;
            helpText?: string;
        };
        AccountInput: {
            /** Format: email */
            email: string;
            /** @description 发件人显示名 */
            displayName?: string;
            /** @description 账户备注名，默认等于 email */
            label?: string;
            /** @description 十六进制颜色，如 #3B82F6 */
            color?: string;
            providerId?: string | null;
            authType: components["schemas"]["AuthType"];
            /** @description 默认等于 email */
            username?: string;
            /** @description authType=password 时必填（密码/授权码/应用专用密码） */
            password?: string;
            imap: components["schemas"]["ServerConfig"];
            smtp: components["schemas"]["ServerConfig"];
        };
        AccountPatch: {
            displayName?: string;
            label?: string;
            color?: string;
            /** @description HTML 签名 */
            signature?: string;
            enabled?: boolean;
            username?: string;
            password?: string;
            imap?: components["schemas"]["ServerConfig"];
            smtp?: components["schemas"]["ServerConfig"];
        };
        Account: {
            id: string;
            email: string;
            displayName?: string;
            label: string;
            color?: string;
            signature?: string;
            providerId?: string | null;
            authType: components["schemas"]["AuthType"];
            username?: string;
            imap?: components["schemas"]["ServerConfig"];
            smtp?: components["schemas"]["ServerConfig"];
            enabled?: boolean;
            /** @enum {string} */
            status: "ok" | "syncing" | "auth_error" | "connect_error" | "disabled" | "needs_reauth";
            lastError?: string | null;
            /** Format: date-time */
            lastSyncAt?: string | null;
            unreadCount?: number;
            /** Format: date-time */
            createdAt?: string;
        };
        TestResult: {
            ok: boolean;
            imap?: {
                ok?: boolean;
                error?: string | null;
                /** @description auth_failed / connect_failed / tls_failed / timeout */
                code?: string | null;
            };
            smtp?: {
                ok?: boolean;
                error?: string | null;
                code?: string | null;
            };
        };
        /** @enum {string} */
        FolderRole: "inbox" | "sent" | "drafts" | "trash" | "spam" | "archive" | "starred" | "all" | "other";
        Folder: {
            id: string;
            accountId: string;
            /** @description 已解码（Modified UTF-7）的显示名 */
            name: string;
            /** @description 服务器原始路径 */
            path: string;
            delimiter?: string;
            role: components["schemas"]["FolderRole"];
            unreadCount?: number;
            totalCount?: number;
            selectable?: boolean;
            parentId?: string | null;
        };
        Address: {
            name?: string;
            address: string;
        };
        Flags: {
            seen?: boolean;
            flagged?: boolean;
            answered?: boolean;
            draft?: boolean;
        };
        FlagPatch: {
            seen?: boolean;
            flagged?: boolean;
            /** @description 设置则移动到该文件夹（同账户） */
            folderId?: string;
        };
        MessageSummary: {
            id: string;
            accountId: string;
            folderId: string;
            threadId?: string;
            subject: string;
            from: components["schemas"]["Address"];
            to?: components["schemas"]["Address"][];
            /** Format: date-time */
            date: string;
            /** @description 正文前 200 字纯文本，未拉取正文时可为空 */
            snippet?: string;
            flags: components["schemas"]["Flags"];
            hasAttachments?: boolean;
            size?: number;
            /** @description 从主题或正文提取的验证码；即使过期仍返回，由 expiresAt 决定展示状态。未识别、已关闭提取或邮件不在收件箱/垃圾箱时为 null */
            otp?: components["schemas"]["Otp"] | null;
        };
        TelegramAccountPolicy: {
            accountId: string;
            enabled: boolean;
        };
        TelegramQuietHours: {
            start: string;
            end: string;
            /** @description IANA 时区，支持跨午夜；起止不能相同 */
            timezone: string;
        };
        TelegramBinding: {
            /** @description 使用字符串避免数字精度问题 */
            chatId: string;
            title: string;
            /** Format: date-time */
            boundAt: string;
        };
        TelegramSettings: {
            /** @default false */
            enabled: boolean;
            botTokenSet: boolean;
            botUsername?: string;
            /** @description 只返回去除协议和凭据的 host:port；不要原样提交 */
            proxyUrl?: string;
            proxySet: boolean;
            accounts: components["schemas"]["TelegramAccountPolicy"][];
            quietHours?: components["schemas"]["TelegramQuietHours"];
            binding?: components["schemas"]["TelegramBinding"];
            /** @description 仅在 SMAIL_BASE_URL 使用 HTTPS 时为真 */
            webAppAvailable: boolean;
        };
        TelegramSettingsUpdate: {
            enabled?: boolean;
            /** @description 省略保留，空字符串清除；更换或清除会撤销旧绑定与队列 */
            botToken?: string;
            /** @description 完整 http:// 或 socks5:// 地址；可含认证。省略保留，空字符串直连 */
            proxyUrl?: string;
            /** @description 替换逐邮箱配置；未列出的新邮箱默认启用 */
            accounts?: components["schemas"]["TelegramAccountPolicy"][];
            /** @description 省略保留，null 清除 */
            quietHours?: components["schemas"]["TelegramQuietHours"] | null;
        };
        TelegramTest: {
            ok: boolean;
            botUsername: string;
            latencyMs: number;
            error?: {
                /** @enum {string} */
                code: "telegram_unconfigured" | "telegram_blocked" | "telegram_auth_failed" | "telegram_connection_failed" | "telegram_timeout" | "telegram_format_error" | "telegram_rejected" | "telegram_poll_conflict" | "telegram_rate_limited";
                message: string;
                /** @description 上游要求的退避秒数 */
                retryAfter?: number;
            };
        };
        TelegramBindCode: {
            code: string;
            /** Format: uri */
            deepLink: string;
            /** Format: date-time */
            expiresAt: string;
        };
        TelegramWebAppSession: {
            /** @description Telegram.WebApp.initData 原始字符串 */
            initData: string;
            messageId: string;
        };
        TelegramWebAppTicket: {
            ticket: string;
            /** Format: date-time */
            expiresAt: string;
        };
        /** @enum {string} */
        TranslationEngine: "google" | "bing" | "mymemory" | "deepl" | "ai";
        /** @description BCP 47 语言标签；auto 使用配置中的默认值，设置中的 auto 表示跟随界面语言 */
        TranslationLanguage: string;
        TranslateRequest: {
            targetLang: components["schemas"]["TranslationLanguage"];
            engine?: components["schemas"]["TranslationEngine"];
            /** @description 与 GET /messages/{messageId} 的同名参数一致；省略时按全局拦截外部图片设置 */
            allowRemoteImages?: boolean;
        };
        MailTranslation: {
            /** @description 纯文本主题 */
            subject: string;
            /** @description HTML 邮件译文，经同一套邮件 HTML 过滤 */
            html?: string;
            /** @description 纯文本邮件译文，保留行分隔符 */
            text?: string;
            engine: components["schemas"]["TranslationEngine"];
            /** @description 上游提供或本地推断时返回 */
            sourceLang?: string;
            targetLang: components["schemas"]["TranslationLanguage"];
            cached: boolean;
            /** @description 已达到单次字符或执行预算，结果可能含原文或只保留正文前缀 */
            truncated: boolean;
        };
        TranslationSettings: {
            enabledEngines: components["schemas"]["TranslationEngine"][];
            defaultEngine: components["schemas"]["TranslationEngine"];
            defaultTargetLang: components["schemas"]["TranslationLanguage"];
            /**
             * @default free
             * @enum {string}
             */
            deeplTier: "free" | "pro";
            /** @description 可选；为空时不发送邮箱 */
            myMemoryEmail: string;
            /** @default 20000 */
            maxChars: number;
            /** @default 200000 */
            dailyMaxChars: number;
            /**
             * @description 上游总超时，单位秒
             * @default 30
             */
            timeout: number;
            deeplKeySet: boolean;
        };
        TranslationSettingsUpdate: {
            enabledEngines?: components["schemas"]["TranslationEngine"][];
            defaultEngine?: components["schemas"]["TranslationEngine"];
            defaultTargetLang?: components["schemas"]["TranslationLanguage"];
            /**
             * @default free
             * @enum {string}
             */
            deeplTier: "free" | "pro";
            /** @description 可选；为空时不发送邮箱 */
            myMemoryEmail?: string;
            /** @default 20000 */
            maxChars: number;
            /** @default 200000 */
            dailyMaxChars: number;
            /**
             * @description 上游总超时，单位秒
             * @default 30
             */
            timeout: number;
            /** @description 省略保留，空字符串清除 */
            deeplKey?: string;
        };
        AISettings: {
            /** @default false */
            enabled: boolean;
            /** @description 绝对地址；回显规范化的 /chat/completions 地址。默认仅允许 HTTPS 公网 */
            baseUrl: string;
            model: string;
            /**
             * @description 显式开启才允许私网；HTTP 仅限允许的私网地址，始终禁止云元数据地址
             * @default false
             */
            allowPrivateNetwork: boolean;
            /**
             * @description 上游总超时，单位秒
             * @default 30
             */
            timeout: number;
            apiKeySet: boolean;
        };
        AISettingsUpdate: {
            /** @default false */
            enabled: boolean;
            /** @description 绝对地址；回显规范化的 /chat/completions 地址。默认仅允许 HTTPS 公网 */
            baseUrl?: string;
            model?: string;
            /**
             * @description 显式开启才允许私网；HTTP 仅限允许的私网地址，始终禁止云元数据地址
             * @default false
             */
            allowPrivateNetwork: boolean;
            /**
             * @description 上游总超时，单位秒
             * @default 30
             */
            timeout: number;
            /** @description 省略保留，空字符串清除 */
            apiKey?: string;
        };
        AITestResult: {
            ok: boolean;
            model: string;
            latencyMs: number;
            error?: {
                /** @enum {string} */
                code: "ai_disabled" | "upstream_blocked" | "upstream_rate_limited" | "upstream_auth_failed" | "upstream_connection_failed" | "upstream_format_error" | "upstream_timeout";
                message: string;
            };
        };
        MailAIRequest: {
            /** @description BCP 47 标签；省略时跟随界面语言 */
            lang?: string;
            /**
             * @description 绕过现有缓存并更新结果
             * @default false
             */
            refresh: boolean;
        };
        MailSummaryAI: {
            /** @description 3 至 5 句纯文本 */
            summary: string;
            keyPoints: string[];
            model: string;
            cached: boolean;
            /** @description 邮件输入已截断 */
            truncated: boolean;
        };
        MailExtractionAI: {
            actionItems: {
                text: string;
                /** @description ISO 日期或 RFC3339 时间 */
                due?: string;
            }[];
            dates: {
                text: string;
                /** @description ISO 日期或 RFC3339 时间 */
                iso?: string;
            }[];
            amounts: {
                text: string;
                value?: number;
                currency?: string;
            }[];
            links: {
                text: string;
                /** @description 必须出现在原文中的 HTTP(S) URL；不由服务端访问 */
                url: string;
            }[];
            codes: {
                /** @enum {string} */
                type: "verification" | "tracking" | "order" | "other";
                /** @description 必须原样出现在原文中 */
                value: string;
            }[];
            contacts: {
                name?: string;
                email?: string;
                phone?: string;
            }[];
            model: string;
            cached: boolean;
            /** @description 邮件输入已截断 */
            truncated: boolean;
        };
        Otp: {
            /** @description 原样展示的验证码，仅含字母、数字和连字符 */
            code: string;
            /**
             * Format: date-time
             * @description 正文写明有效期时按其计算，否则为收信时间 + 10 分钟
             */
            expiresAt: string;
            /** @description v2 最低接受 0.56；未回填的历史验证码为 0 */
            confidence: number;
        };
        Attachment: {
            id?: string;
            filename?: string;
            contentType?: string;
            size?: number;
            inline?: boolean;
            contentId?: string | null;
            /** @description TMA 返回的短期签名下载地址 */
            downloadUrl?: string;
            /** @description TMA 可安全预览附件的短期签名地址 */
            inlineUrl?: string;
        };
        MessageDetail: components["schemas"]["MessageSummary"] & {
            cc?: components["schemas"]["Address"][];
            bcc?: components["schemas"]["Address"][];
            replyTo?: components["schemas"]["Address"][];
            messageIdHeader?: string;
            inReplyTo?: string | null;
            references?: string[];
            /** @description 已清洗的 HTML；cid 图片已改写为附件 URL */
            html?: string | null;
            text?: string | null;
            /** @description 原文是否含被拦截的外部图片 */
            hasRemoteImages?: boolean;
            attachments?: components["schemas"]["Attachment"][];
            listUnsubscribe?: string | null;
        };
        ComposeInput: {
            /** @description 发件账户 */
            accountId: string;
            draftId?: string | null;
            to: components["schemas"]["Address"][];
            cc?: components["schemas"]["Address"][];
            bcc?: components["schemas"]["Address"][];
            subject: string;
            html?: string;
            /** @description 不提供则由 html 自动生成 */
            text?: string;
            uploadIds?: string[];
            /** @description 正文内联图片。html 中以 src="cid:<contentId>" 引用，对应上传文件作为 multipart/related 部件发送 */
            inlineImages?: {
                uploadId: string;
                contentId: string;
            }[];
            /** @description 转发时引用原邮件附件 */
            forwardAttachments?: {
                messageId?: string;
                attachmentId?: string;
            }[];
            /** @description 回复/转发的原邮件 id（SMail 内部 id），用于设置 In-Reply-To/References 和 answered 标记 */
            inReplyToMessageId?: string | null;
            /**
             * @default new
             * @enum {string}
             */
            mode: "new" | "reply" | "replyAll" | "forward";
        };
        OAuthClient: {
            /** @enum {string} */
            provider: "gmail" | "outlook";
            /** @enum {string} */
            source: "env" | "settings" | "none";
            configured: boolean;
            /** @description Client ID 不是机密，原样返回；未配置时为空 */
            clientId?: string;
            hasSecret?: boolean;
            /** @description 仅 outlook：common、organizations、consumers 或租户 UUID */
            tenant?: string;
            /** Format: uri */
            redirectUri: string;
            /** Format: date-time */
            updatedAt?: string;
        };
        OAuthClientInput: {
            clientId: string;
            /** @description 留空或省略表示保留已保存的 Secret；首次保存必填 */
            clientSecret?: string;
            /** @description 仅 outlook，默认 common */
            tenant?: string;
        };
        Settings: {
            /**
             * @default system
             * @enum {string}
             */
            theme: "system" | "light" | "dark";
            /**
             * @default zh-CN
             * @enum {string}
             */
            language: "zh-CN" | "en";
            /** @default true */
            blockRemoteImages: boolean;
            /** @default true */
            markReadOnOpen: boolean;
            /** @default 50 */
            pageSize: number;
            /** @default 5 */
            syncIntervalMinutes: number;
            /** @default true */
            notifications: boolean;
            /**
             * @default comfortable
             * @enum {string}
             */
            listDensity: "comfortable" | "compact";
            /** @default true */
            showSnippet: boolean;
            /**
             * @description 关闭后 MessageSummary.otp 恒为 null，且不再计算
             * @default true
             */
            otpExtraction: boolean;
            /**
             * @description 推送通知正文中显示验证码；锁屏状态下可能被他人看到
             * @default true
             */
            otpInNotifications: boolean;
            /**
             * @description 暗色主题下 HTML 邮件的显示方式：smart 自动转暗色，original 保留原样白纸
             * @default smart
             * @enum {string}
             */
            htmlDarkMode: "smart" | "original";
        };
    };
    responses: {
        /** @description 当前密码错误（current_password_invalid），或 CSRF 验证失败（csrf_failed）；不注销会话 */
        CurrentPasswordForbidden: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"] & {
                    /** @enum {string} */
                    code?: "current_password_invalid" | "csrf_failed";
                };
            };
        };
        /** @description 错误 */
        Error: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description 会话信息（同时 Set-Cookie） */
        Session: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/json": {
                    csrfToken: string;
                    totpEnabled?: boolean;
                    /** Format: date-time */
                    expiresAt?: string;
                };
            };
        };
    };
    parameters: {
        AccountId: string;
        MessageId: string;
        /** @description 只允许本路由中的邮件，15 分钟有效；不作主站认证凭据 */
        TelegramTicket: string;
        BackupCSRF: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export type operations = Record<string, never>;
