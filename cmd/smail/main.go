package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"smail/internal/about"
	"smail/internal/account"
	"smail/internal/api"
	"smail/internal/auth"
	"smail/internal/backup"
	"smail/internal/compose"
	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/events"
	"smail/internal/mail/transport"
	"smail/internal/mailintel"
	"smail/internal/mailview"
	"smail/internal/oauth"
	"smail/internal/push"
	"smail/internal/settings"
	"smail/internal/store"
	"smail/internal/store/factory"
	mailsync "smail/internal/sync"
	"smail/internal/telegram"
)

// version 可由镜像构建使用 Go 链接参数注入。
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] == "reset-password" {
			if err := resetPassword(os.Args[2:]); err != nil {
				slog.Error("密码重置失败", "error", err)
				os.Exit(1)
			}
			return
		}
		if len(os.Args) != 2 || os.Args[1] != "healthcheck" {
			slog.Error("未知命令：用法为 smail [healthcheck|reset-password]")
			os.Exit(1)
		}
		if err := healthcheck(os.Getenv("SMAIL_LISTEN")); err != nil {
			slog.Error("健康检查失败", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("SMail 启动或运行失败", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancelRuntime := context.WithCancel(context.Background())
	defer cancelRuntime()

	if err := checkDataDir(cfg.DataDir); err != nil {
		return err
	}
	restored, err := backup.ApplyPending(cfg)
	if err != nil {
		return err
	}
	if restored {
		logger.Info("待恢复数据库与密钥已应用，旧会话已作废")
	}
	source, err := cfg.ResolveSecret()
	if err != nil {
		return err
	}
	logger.Info("实例密钥已就绪", "来源", source)
	if !cfg.BaseURLExplicit {
		logger.Info("使用默认访问地址；公网部署请设置 SMAIL_BASE_URL 为实际 HTTPS 地址")
	}

	repo, search, err := factory.Open(sigCtx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return errors.New("打开数据库失败；请检查数据库类型、文件权限和连接配置")
	}
	started := false
	defer func() {
		if !started {
			_ = repo.Close()
		}
	}()
	cipher, err := crypto.New(cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("初始化加密失败: %w", err)
	}
	aboutService, err := about.New(repo, cfg.UpdateRepo, cfg.UpdateCheck, about.Info{Version: version, Commit: commit, BuiltAt: builtAt, Changelog: about.Parse(changelog)})
	if err != nil {
		return err
	}
	authService := auth.New(repo, cipher, cfg.SecretKey, cfg.SessionTTL)
	installKey, err := authService.PrepareInstall(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	if installKey != "" {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Warn("首次安装：请用下列安装 Key 注册管理员，勿分享日志", "安装 Key", installKey)
	}
	backupRepo, ok := repo.(backup.Repository)
	if !ok {
		return errors.New("当前数据库不支持一致性备份")
	}
	backupService, err := backup.New(backupRepo, cfg, version)
	if err != nil {
		return err
	}
	backupCtx, cancelBackup := context.WithCancel(ctx)
	backupDone := make(chan struct{})
	go func() { defer close(backupDone); backupService.Run(backupCtx) }()
	defer func() {
		if !started {
			cancelBackup()
			<-backupDone
		}
	}()
	restart := make(chan struct{}, 1)

	providers, err := account.LoadProviders()
	if err != nil {
		return fmt.Errorf("加载服务商预设失败: %w", err)
	}
	accounts := account.NewService(repo, cipher, providers, transport.Dialer{AllowLoopback: cfg.AllowLoopbackMail}, version, logger)
	if cfg.IMAPTrace {
		accounts.SetIMAPTrace(logger)
	}
	cache, err := mailview.NewCache(filepath.Join(cfg.DataDir, "attachments"), cfg.AttachmentCacheBytes)
	if err != nil {
		return fmt.Errorf("初始化附件缓存失败: %w", err)
	}
	if !push.ValidateSubject(cfg.PushSubject) {
		return errors.New("SMAIL_PUSH_SUBJECT 必须是邮件地址或 HTTPS 联系地址")
	}
	pushService, err := push.New(ctx, repo, cipher, cfg.PushSubject, logger)
	if err != nil {
		return fmt.Errorf("初始化 Web Push 失败: %w", err)
	}
	pushCtx, cancelPush := context.WithCancel(ctx)
	pushDone := make(chan struct{})
	go func() { defer close(pushDone); pushService.Run(pushCtx) }()
	defer func() {
		if !started {
			cancelPush()
			<-pushDone
		}
	}()
	bus := events.New()
	defer bus.Close()
	language := mailintel.New(settings.NewLanguage(repo, cipher), repo)
	telegramService, err := telegram.New(ctx, repo, cipher, cfg.SecretKey, cfg.BaseURL, language)
	if err != nil {
		return errors.New("无法初始化 Telegram 设置")
	}
	notifier := events.Fanout{cache, events.NewNotifier(bus, repo), pushService, telegramService}
	oauthService := oauth.New(cfg)
	if err := oauthService.LoadClients(ctx, repo, cipher); err != nil {
		return errors.New("无法加载已保存的 OAuth 客户端配置，请检查数据库和加密密钥")
	}
	accounts.SetOAuth(oauthService, func(ctx context.Context, a store.Account) {
		notifier.Notify(ctx, mailsync.Event{Kind: mailsync.AccountStatusChanged, AccountID: a.ID, Status: a.Status, LastError: a.LastError})
	})
	manager := mailsync.New(ctx, repo, accounts.OpenIMAP, mailsync.Config{
		InitialLimit: cfg.SyncInitialLimit, WorkConnections: cfg.IMAPWorkConnections, DisableBodyPrefetch: cfg.DisableBodyPrefetch, InboxInterval: cfg.SyncInterval, HasQuirk: accounts.HasQuirk, ProviderID: accounts.ProviderID, Notifier: notifier,
	}, logger)
	accounts.SetSyncControl(manager)
	if err := manager.Start(); err != nil {
		return fmt.Errorf("启动邮箱同步失败: %w", err)
	}
	telegramService.SetBodyFetcher(manager.FetchBody)
	telegramCtx, cancelTelegram := context.WithCancel(ctx)
	telegramDone := make(chan struct{})
	go func() { defer close(telegramDone); telegramService.Run(telegramCtx, logger) }()
	defer func() {
		if !started {
			cancelTelegram()
			<-telegramDone
		}
	}()

	preferences := settings.New(repo, func(before, after settings.Values) {
		if before.SyncIntervalMinutes != after.SyncIntervalMinutes {
			manager.Reschedule()
		}
		if before.Notifications != after.Notifications {
			pushService.DiscardPending()
		}
	})
	defer func() {
		if !started {
			deadline, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = manager.Stop(deadline)
		}
	}()
	uploadDir := filepath.Join(cfg.DataDir, "uploads")
	uploads, err := compose.NewUploads(repo, uploadDir, cfg.UploadMaxBytes)
	if err != nil {
		return fmt.Errorf("初始化上传目录失败: %w", err)
	}
	composer, err := compose.NewService(repo, accounts, manager, uploads, cache, compose.Options{
		MaxMessageBytes: cfg.SendMaxBytes, MaxRecipients: cfg.SendMaxRecipients, PerMinute: cfg.SendPerMinute, SpoolDir: uploadDir,
	}, logger)
	if err != nil {
		return fmt.Errorf("初始化发信服务失败: %w", err)
	}
	cleanupCtx, cancelCleanup := context.WithCancel(ctx)
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); uploads.RunCleanup(cleanupCtx, logger) }()
	defer func() {
		if !started {
			cancelCleanup()
			<-cleanupDone
		}
	}()
	requestCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	srv := &http.Server{
		BaseContext: func(net.Listener) context.Context { return requestCtx },
		Handler: api.New(authService, providers, logger, api.Options{
			About: aboutService, PasswordMailer: accounts, WorkerContext: ctx, Backup: backupService, Restart: func() {
				select {
				case restart <- struct{}{}:
				default:
				}
			},
			Contacts:     repo,
			Language:     language,
			Telegram:     telegramService,
			SecureCookie: cfg.SecureCookie(), WebDir: cfg.WebDir, TrustedProxies: cfg.TrustedProxies, Accounts: accounts, OAuth: oauthService, Version: version,
			Realtime: &api.RealtimeOptions{Bus: bus, Push: pushService, Settings: preferences},
			Compose:  composer,
			Mail:     &api.MailOptions{Repo: repo, Search: search, Sync: manager, Signer: mailview.NewSigner(cfg.SecretKey), Cache: cache},
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      50 * time.Second, // 请求体读取后仍须容纳连接、登录两个阶段。
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(privateHTTPLog(logger), "", 0),
	}
	ln, err := (&net.ListenConfig{}).Listen(sigCtx, "tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("监听 HTTP 端口失败: %w", err)
	}
	logger.Info("SMail 开始监听", "version", version, "address", ln.Addr().String(), "data_dir", cfg.DataDir, "driver", cfg.DBDriver)
	result := make(chan error, 1)
	go func() { result <- srv.Serve(ln) }()
	started = true
	var serveErr error
	select {
	case err = <-result:
		if !errors.Is(err, http.ErrServerClosed) {
			serveErr = errors.New("HTTP 服务异常退出")
		}
	case <-sigCtx.Done():
		stop()
	case <-restart:
		logger.Info("已收到恢复请求，服务将退出并等待容器重启")
	}
	logger.Info("SMail 正在关闭")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownLimit)
	defer cancel()
	stopWorkers := func(ctx context.Context) error {
		cancelRuntime()
		cancelBackup()
		cancelPush()
		cancelCleanup()
		cancelTelegram()
		err := manager.Stop(ctx)
		for _, done := range []<-chan struct{}{pushDone, cleanupDone, telegramDone, backupDone} {
			select {
			case <-done:
			case <-ctx.Done():
				return errors.Join(err, ctx.Err())
			}
		}
		return err
	}
	return errors.Join(serveErr, drainServer(shutdownCtx, srv, ln, bus.Close, stopWorkers, repo.Close, cancelRequests))
}
