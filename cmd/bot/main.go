package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	tu "github.com/mymmrac/telego/telegoutil"

	"telegram-house-view-bot/internal/config"
	"telegram-house-view-bot/internal/db"
	"telegram-house-view-bot/internal/logging"
	"telegram-house-view-bot/internal/telegram"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	logger := logging.NewWithFormat(cfg.LogLevel, cfg.LogFormat)
	logger.Info("starting bot", "listen_addr", cfg.HTTPListenAddr, "timezone", cfg.Timezone)
	logger.Info(
		"allowlist loaded",
		"users", len(cfg.AllowedUserIDs),
		"chats", len(cfg.AllowedChatIDs),
		"register_webhook", cfg.RegisterWebhook,
	)

	location, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		logger.Error("failed to load timezone", "error", err)
		fmt.Fprintf(os.Stderr, "timezone error: %v\n", err)
		os.Exit(1)
	}

	storeDB, err := db.Open(cfg.DatabasePath)
	if err != nil {
		logger.Error("failed to open database", "error", err)
		fmt.Fprintf(os.Stderr, "database error: %v\n", err)
		os.Exit(1)
	}
	defer storeDB.Close()

	if err := db.Migrate(ctx, storeDB); err != nil {
		logger.Error("migration error", "error", err)
		fmt.Fprintf(os.Stderr, "migration error: %v\n", err)
		os.Exit(1)
	}

	options := []telego.BotOption{
		telego.WithLogger(logging.NewTelegoAdapter(logger, cfg.BotToken)),
	}
	bot, err := telego.NewBot(cfg.BotToken, options...)
	if err != nil {
		logger.Error("bot init error", "error", err)
		fmt.Fprintf(os.Stderr, "bot init error: %v\n", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr: cfg.HTTPListenAddr,
	}

	webhookOptions := []telego.WebhookOption{}
	if cfg.RegisterWebhook {
		webhookURL := cfg.WebhookPublicURL + cfg.WebhookPath
		logger.Info("registering webhook", "url", webhookURL, "drop_pending", cfg.DropPendingUpdate)
		params := tu.Webhook(webhookURL)
		if cfg.WebhookSecret != "" {
			params.WithSecretToken(cfg.WebhookSecret)
		}
		if cfg.DropPendingUpdate {
			params.WithDropPendingUpdates()
		}
		webhookOptions = append(webhookOptions, telego.WithWebhookSet(ctx, params))
	}

	var registerHandler func(telego.WebhookHandler) error
	if cfg.WebhookSecret != "" {
		registerHandler = telego.WebhookHTTPServer(server, cfg.WebhookPath, cfg.WebhookSecret)
	} else {
		registerHandler = telego.WebhookHTTPServer(server, cfg.WebhookPath)
	}

	updates, err := bot.UpdatesViaWebhook(ctx, registerHandler, webhookOptions...)
	if err != nil {
		logger.Error("webhook error", "error", err)
		fmt.Fprintf(os.Stderr, "webhook error: %v\n", err)
		os.Exit(1)
	}

	handler, err := th.NewBotHandler(bot, updates)
	if err != nil {
		logger.Error("handler error", "error", err)
		fmt.Fprintf(os.Stderr, "handler error: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = handler.Stop() }()

	service := telegram.NewService(bot, db.NewStore(storeDB), cfg, location, logger)
	service.Register(handler)

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "error", err)
		}
	}()

	if err := handler.Start(); err != nil {
		logger.Error("handler stopped", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	logger.Info("shutdown complete")
}
