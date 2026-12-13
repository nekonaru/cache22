// Command cache22 runs the Cache22 one-time secret sharing server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nekonaru/cache22/internal/config"
	"github.com/nekonaru/cache22/internal/notify"
	"github.com/nekonaru/cache22/internal/server"
	"github.com/nekonaru/cache22/internal/store"
	"github.com/nekonaru/cache22/internal/telegram"
	"github.com/nekonaru/cache22/internal/webhook"
)

var version = "dev" // stamped via -ldflags "-X main.version=…"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version" || os.Args[1] == "version") {
		fmt.Printf("cache22 %s\n", version)
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "check", "backup", "restore", "verify":
			if err := runStorageCommand(os.Args[1], os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "cache22:", err)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cache22:", err)
		os.Exit(1)
	}
}

func makeWebhook(cfg config.Config, logger *slog.Logger) (*webhook.Client, error) {
	if cfg.WebhookURL == "" {
		return nil, nil
	}
	c, err := webhook.New(cfg.WebhookURL)
	if err != nil {
		return nil, fmt.Errorf("webhook: %w", err)
	}
	if cfg.NotifySecret != "" {
		c.SetSigningSecret(cfg.NotifySecret)
		logger.Info("webhook signatures enabled")
	}
	c.SetFormat(cfg.WebhookFormat)
	c.SetRetries(cfg.WebhookRetries)
	logger.Info("webhook notifications enabled", "format", cfg.WebhookFormat)
	return c, nil
}

func run() error {
	cfg, err := config.Parse(flag.CommandLine, os.Args[1:])
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	var st store.Store
	var closer func() error
	backupPath := os.Getenv("CACHE22_BACKUP_OUT")
	if cfg.Data == "" || cfg.Data == "-" {
		if backupPath != "" {
			return errors.New("backup requires a persistent -data path")
		}
		st = store.NewMemory(cfg.MaxTotalBytes)
		logger.Info("storage: in-memory (data is lost on restart; set -data/CACHE22_DATA for persistence)")
	} else {
		bs, err := store.NewBolt(cfg.Data, cfg.MaxTotalBytes)
		if err != nil {
			return err
		}
		if backupPath != "" {
			defer func() { _ = bs.Close() }()
			return bs.Backup(backupPath)
		}
		st = bs
		closer = bs.Close
		logger.Info("storage: bbolt", "path", cfg.Data)
	}

	hook, err := makeWebhook(cfg, logger)
	if err != nil {
		return err
	}

	tg := telegram.New(cfg.TelegramToken, cfg.TelegramChatID)
	if tg != nil {
		logger.Info("telegram notifications enabled")
	}

	server.BuildVersion = version
	srv := server.New(cfg, st, logger, time.Now)
	if hook != nil {
		srv.Webhook = hook
	}
	if tg != nil {
		srv.Telegram = tg
	}
	if cfg.SMTPHost != "" && cfg.SMTPTo != "" {
		srv.SMTP = &notify.SMTP{Host: cfg.SMTPHost, Port: cfg.SMTPPort, From: cfg.SMTPFrom, To: cfg.SMTPTo, User: cfg.SMTPUser, Pass: cfg.SMTPPass, TLS: cfg.SMTPTLS}
		logger.Info("smtp notifications enabled")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Expired-drop sweeper; interval fixed per PRD.
	sweeperDone := make(chan struct{})
	go func() {
		defer close(sweeperDone)
		srv.Sweeper(ctx.Done(), time.Minute)
	}()

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr, "base_url", cfg.BaseURL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var shutdownErr error
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		// Keep draining and closing even when HTTP shutdown failed, so
		// queued notifications and the store are not abandoned.
		shutdownErr = fmt.Errorf("graceful shutdown: %w", err)
		logger.Error("http shutdown", "err", err)
	}
	<-sweeperDone
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 4*time.Second)
	if !srv.ShutdownNotify(drainCtx) {
		logger.Warn("notification drain timed out")
	}
	drainCancel()
	if closer != nil {
		if err := closer(); err != nil {
			logger.Error("store close", "err", err)
		}
	}
	return shutdownErr
}

// runStorageCommand implements config preflight and bbolt backup/restore.
func runStorageCommand(cmd string, args []string) error {
	switch cmd {
	case "check":
		cfg, err := config.Parse(flag.NewFlagSet("check", flag.ContinueOnError), nil)
		if err != nil {
			return err
		}
		if cfg.WebhookURL != "" {
			if _, err := webhook.New(cfg.WebhookURL); err != nil {
				return err
			}
		}
		fmt.Println("config ok")
		return nil
	case "backup":
		if len(args) < 2 {
			return fmt.Errorf("usage: cache22 backup <db-path> <out-path>")
		}
		b, err := store.NewBolt(args[0], 0)
		if err != nil {
			return err
		}
		defer func() { _ = b.Close() }()
		return b.Backup(args[1])
	case "verify":
		if len(args) < 1 {
			return fmt.Errorf("usage: cache22 verify <db-path>")
		}
		n, err := verifyDatabase(args[0])
		if err != nil {
			return err
		}
		fmt.Printf("ok: %d drops\n", n)
		return nil
	case "restore":
		if len(args) < 2 {
			return fmt.Errorf("usage: cache22 restore <src> <dst>")
		}
		// Refuse a source that is not a readable database before replacing dst.
		if _, err := verifyDatabase(args[0]); err != nil {
			return fmt.Errorf("source: %w", err)
		}
		in, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer in.Close()
		tmp := args[1] + ".tmp"
		renamed := false
		defer func() {
			if !renamed {
				_ = os.Remove(tmp)
			}
		}()
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		// Verify the exact bytes being moved before replacing dst, so a
		// damaged copy can never destroy a good destination.
		if _, err := verifyDatabase(tmp); err != nil {
			return fmt.Errorf("copied database failed verification: %w", err)
		}
		if err := os.Rename(tmp, args[1]); err != nil {
			return err
		}
		renamed = true
		return nil
	}
	return fmt.Errorf("unknown command %q", cmd)
}

// verifyDatabase opens a bbolt file read-only and proves every record
// decodes. It never creates buckets or writes to the file.
func verifyDatabase(path string) (int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.Size() == 0 {
		return 0, fmt.Errorf("%s is empty", path)
	}
	return store.VerifyFile(path)
}
