// Command bugflow runs the BugFlow control-plane server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bugflow/internal/agent"
	"bugflow/internal/api"
	"bugflow/internal/auth"
	"bugflow/internal/config"
	"bugflow/internal/container"
	"bugflow/internal/events"
	"bugflow/internal/lease"
	"bugflow/internal/runner"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/syncer"
	"bugflow/internal/ticket"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "runtime" {
		runRuntimeCommand(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		if len(os.Args) < 3 || len(os.Args[2]) < 8 {
			fmt.Fprintln(os.Stderr, "用法: bugflow hash-password <至少8位密码>")
			os.Exit(2)
		}
		h, err := bcrypt.GenerateFromPassword([]byte(os.Args[2]), bcrypt.DefaultCost)
		if err != nil {
			fmt.Fprintln(os.Stderr, "生成散列失败:", err)
			os.Exit(1)
		}
		fmt.Println(string(h))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		runResetPassword(os.Args[2:])
		return
	}
	configPath := ""
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-config", "--config":
			if i+1 < len(args) {
				configPath = args[i+1]
				i++
			}
		case "-h", "--help":
			fmt.Println("用法: bugflow [-config config.yaml] | bugflow hash-password <密码> | bugflow reset-password [-config config.yaml]")
			return
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载启动配置失败:", err)
		os.Exit(1)
	}
	logger := newLogger(cfg.LogLevel)

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		logger.Error("create data dir failed", "error", err)
		os.Exit(1)
	}
	lockFile, err := acquireLock(filepath.Join(cfg.DataDir, "bugflow.lock"))
	if err != nil {
		logger.Error("无法获取单实例锁（可能已有 BugFlow 实例在运行）", "error", err)
		os.Exit(1)
	}
	defer lockFile.Close()

	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		logger.Error("open database failed", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	bus := events.New()
	sm, err := settings.New(st, bus)
	if err != nil {
		logger.Error("load settings failed", "error", err)
		os.Exit(1)
	}
	tk := ticket.New(st, bus)
	profiles := agent.NewService(st, cfg, bus)
	if err := profiles.SeedDefaults(); err != nil {
		logger.Error("seed default profiles failed", "error", err)
		os.Exit(1)
	}
	ls := lease.New(st, sm, bus, tk, logger)
	if err := ls.SyncSlotsFromSettings(); err != nil {
		logger.Error("sync slots failed", "error", err)
		os.Exit(1)
	}
	if err := ls.SyncPreviewSlotsFromSettings(); err != nil {
		logger.Error("sync preview slots failed", "error", err)
		os.Exit(1)
	}
	au := auth.New(st, cfg)
	sy := syncer.New(st, cfg, sm, bus, tk, logger)
	rn := runner.New(st, cfg, sm, bus, profiles, tk, ls, logger)
	cs := container.New(st, cfg, sm, bus, logger)
	rn.SetContainer(cs)
	ls.SetContainerStopper(cs.StopTicketContainers)

	rootCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ls.ReconcileOnStartup(rootCtx)
	rn.Start(rootCtx)
	sy.Start(rootCtx)
	go ls.PeriodicHealthLoop(rootCtx)
	go func() {
		// Periodic session cleanup.
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-rootCtx.Done():
				return
			case <-ticker.C:
				_ = st.CleanupExpiredSessions()
			}
		}
	}()

	srv := api.NewServer(st, cfg, sm, bus, au, tk, rn, profiles, ls, sy, logger)
	httpServer := &http.Server{
		Addr:              cfg.Server.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("bugflow listening", "addr", cfg.Server.Listen, "data_dir", cfg.DataDir, "db", cfg.DatabasePath,
			"zentao_cred", cfg.ZentaoCredFile, "pi_bin", cfg.PiBin, "admin", cfg.Admin.Username)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-errCh:
		logger.Error("http server error", "error", err)
	}
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer shutdownCancel()
	_ = httpServer.Shutdown(shutdownCtx)
	sy.Stop()
	rn.Stop()
	// Do not wait forever for cleanup goroutines on shutdown.
	done := make(chan struct{})
	go func() { ls.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	logger.Info("bugflow stopped")
}

func newLogger(level string) *slog.Logger {
	lv := slog.LevelInfo
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	}
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lv})
	return slog.New(h)
}

func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	_ = f.Truncate(0)
	_, _ = f.WriteString(fmt.Sprintf("%d\n", os.Getpid()))
	_, _ = f.Seek(0, 0)
	return f, nil
}

// runResetPassword clears the custom admin password stored in SQLite so login
// falls back to config.yaml / password_file (recovery when the custom password
// is forgotten).
func runResetPassword(args []string) {
	configPath := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-config", "--config":
			if i+1 < len(args) {
				configPath = args[i+1]
				i++
			}
		case "-h", "--help":
			fmt.Println("用法: bugflow reset-password [-config config.yaml]")
			return
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开数据库失败:", err)
		os.Exit(1)
	}
	defer st.Close()
	au := auth.New(st, cfg)
	deleted, err := au.ResetCustomPassword(cfg.Admin.Username, "cli")
	if err != nil {
		fmt.Fprintln(os.Stderr, "重置管理员密码失败:", err)
		os.Exit(1)
	}
	if deleted {
		fmt.Println("已清除自定义管理员密码，并吊销全部登录会话；请使用 config.yaml / password_file 中的默认管理员密码重新登录。")
	} else {
		fmt.Println("当前没有自定义管理员密码，默认密码保持不变。")
	}
}

// runRuntimeCommand is a host-side helper for Worker Pi to start/restart/stop
// the execution container for its ticket without going through HTTP auth.
func runRuntimeCommand(args []string) {
	configPath := ""
	var ticketID int64
	action := "restart"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-config", "--config":
			if i+1 < len(args) {
				configPath = args[i+1]
				i++
			}
		case "-ticket", "--ticket":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &ticketID)
				i++
			}
		default:
			if args[i] == "up" || args[i] == "restart" || args[i] == "down" || args[i] == "stop" {
				action = args[i]
			}
		}
	}
	if ticketID <= 0 {
		fmt.Fprintln(os.Stderr, "用法: bugflow runtime [-config config.yaml] -ticket <id> up|restart|down")
		os.Exit(2)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载配置失败:", err)
		os.Exit(1)
	}
	st, err := store.Open(cfg.DatabasePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "打开数据库失败:", err)
		os.Exit(1)
	}
	defer st.Close()
	bus := events.New()
	sm, err := settings.New(st, bus)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载设置失败:", err)
		os.Exit(1)
	}
	cs := container.New(st, cfg, sm, bus, slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if action == "down" || action == "stop" {
		if err := cs.StopExecution(ticketID); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("execution container stopped")
		return
	}
	if err := cs.StartExecution(ticketID); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("execution container ready")
}
