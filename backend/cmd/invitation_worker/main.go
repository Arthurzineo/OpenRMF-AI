package main

import (
	"context"
	"encoding/base64"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/platform"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("worker configuration invalid")
		os.Exit(1)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("PLATFORM_INVITE_KEY")))
	if err != nil || len(key) != 32 {
		slog.Error("invitation encryption key is missing or invalid")
		os.Exit(1)
	}
	port, err := strconv.Atoi(os.Getenv("PLATFORM_SMTP_PORT"))
	if err != nil || port < 1 || port > 65535 {
		slog.Error("SMTP port is invalid")
		os.Exit(1)
	}
	baseURL := strings.TrimSpace(os.Getenv("PLATFORM_PUBLIC_BASE_URL"))
	sender := platform.SMTPSender{
		Host: strings.TrimSpace(os.Getenv("PLATFORM_SMTP_HOST")), Port: port,
		Username: os.Getenv("PLATFORM_SMTP_USERNAME"), Password: os.Getenv("PLATFORM_SMTP_PASSWORD"),
		From: strings.TrimSpace(os.Getenv("PLATFORM_SMTP_FROM")),
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := database.New(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("worker database unavailable")
		os.Exit(1)
	}
	defer pool.Close()
	d := platform.Dispatcher{Pool: pool, Key: key, BaseURL: baseURL, Sender: sender}
	if err := sender.Validate(); err != nil {
		slog.Error("SMTP configuration invalid")
		os.Exit(1)
	}
	if err := d.Validate(); err != nil {
		slog.Error("invitation dispatcher configuration invalid")
		os.Exit(1)
	}
	if _, err := d.DispatchOne(ctx); err != nil {
		slog.Error("invitation dispatch attempt failed", "kind", "configuration_or_delivery")
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i := 0; i < 20; i++ {
				processed, err := d.DispatchOne(ctx)
				if err != nil {
					slog.Error("invitation dispatch attempt failed", "kind", "delivery")
					break
				}
				if !processed {
					break
				}
			}
		}
	}
}
