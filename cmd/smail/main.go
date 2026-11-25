package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"smail/internal/account"
	"smail/internal/api"
	"smail/internal/auth"
	"smail/internal/compose"
	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/events"
	"smail/internal/mail/transport"
	"smail/internal/mailview"
	"smail/internal/oauth"
	"smail/internal/push"
	"smail/internal/settings"
	"smail/internal/store"
	"smail/internal/store/factory"
	mailsync "smail/internal/sync"
)

// version 可由镜像构建使用 Go 链接参数注入。
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "healthcheck" {
			slog.Error("未知命令：用法为 smail [healthcheck]")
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := checkDataDir(cfg.DataDir); err != nil {
		return err
	}
	repo, search, err := factory.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return fmt.Errorf("打开数据库失败: %w", err)
	}
	defer repo.Close()
	cipher, err := crypto.New(cfg.SecretKey)
	if err != nil {
		return fmt.Errorf("初始化加密失败: %w", err)
	}
	providers, err := account.LoadProviders()
	if err != nil {
		return fmt.Errorf("加载服务商预设失败: %w", err)
	}
	accounts := account.NewService(repo, cipher, providers, transport.Dialer{AllowLoopback: cfg.AllowLoopbackMail}, version, logger)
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
	defer func() { cancelPush(); <-pushDone }()
	bus := events.New()
	defer bus.Close()
	notifier := events.Fanout{cache, events.NewNotifier(bus, repo), pushService}
	oauthService := oauth.New(cfg)
	accounts.SetOAuth(oauthService, func(ctx context.Context, a store.Account) {
		notifier.Notify(ctx, mailsync.Event{Kind: mailsync.AccountStatusChanged, AccountID: a.ID, Status: a.Status, LastError: a.LastError})
	})
	manager := mailsync.New(ctx, repo, accounts.OpenIMAP, mailsync.Config{
		InitialLimit: cfg.SyncInitialLimit, InboxInterval: cfg.SyncInterval, HasQuirk: accounts.HasQuirk, Notifier: notifier,
	}, logger)
	if err := manager.Start(); err != nil {
		return fmt.Errorf("启动邮箱同步失败: %w", err)
	}
	preferences := settings.New(repo, func(before, after settings.Values) {
		if before.SyncIntervalMinutes != after.SyncIntervalMinutes {
			manager.Reschedule()
		}
		if before.Notifications != after.Notifications {
			pushService.DiscardPending()
		}
	})
	accounts.SetSyncControl(manager)
	stopped := false
	defer func() {
		if !stopped {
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
	defer func() { cancelCleanup(); <-cleanupDone }()
	srv := &http.Server{
		Handler: api.New(auth.New(repo, cipher, cfg.SecretKey, cfg.SessionTTL), providers, logger, api.Options{
			Contacts:     repo,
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
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("监听 HTTP 端口失败: %w", err)
	}
	logger.Info("SMail 开始监听", "version", version, "address", ln.Addr().String(), "data_dir", cfg.DataDir, "driver", cfg.DBDriver)
	result := make(chan error, 1)
	go func() { result <- srv.Serve(ln) }()
	select {
	case err = <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP 服务异常退出: %w", err)
	case <-ctx.Done():
		stop()
		bus.Close()
		logger.Info("SMail 正在关闭")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		httpCtx, cancelHTTP := context.WithTimeout(shutdownCtx, 10*time.Second)
		defer cancelHTTP()
		err = srv.Shutdown(httpCtx)
		if err != nil {
			_ = srv.Close()
			err = fmt.Errorf("HTTP 服务未能在期限内关闭: %w", err)
		}
		syncErr := manager.Stop(shutdownCtx)
		stopped = true
		if syncErr != nil {
			syncErr = fmt.Errorf("邮箱同步未能在 30 秒内停止: %w", syncErr)
		}
		return errors.Join(err, syncErr)
	}
}
