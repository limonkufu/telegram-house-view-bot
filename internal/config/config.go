package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BotToken          string
	DatabasePath      string
	HTTPListenAddr    string
	WebhookPublicURL  string
	WebhookPath       string
	WebhookSecret     string
	Timezone          string
	LogLevel          string
	LogFormat         string
	AllowedUserIDs    []int64
	AllowedChatIDs    []int64
	RegisterWebhook   bool
	DropPendingUpdate bool
}

func Load() (Config, error) {
	if err := loadDotEnvFiles(".env", ".env.local"); err != nil {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}

	cfg := Config{
		HTTPListenAddr:  ":8080",
		Timezone:        "Europe/London",
		RegisterWebhook: true,
	}

	cfg.BotToken = strings.TrimSpace(os.Getenv("BOT_TOKEN"))
	cfg.DatabasePath = strings.TrimSpace(os.Getenv("DATABASE_PATH"))
	cfg.WebhookPublicURL = strings.TrimSpace(os.Getenv("WEBHOOK_PUBLIC_URL"))
	cfg.WebhookPath = strings.TrimSpace(os.Getenv("WEBHOOK_PATH"))
	cfg.WebhookSecret = strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_TOKEN"))
	cfg.LogLevel = strings.TrimSpace(os.Getenv("LOG_LEVEL"))
	cfg.LogFormat = strings.TrimSpace(os.Getenv("LOG_FORMAT"))
	cfg.HTTPListenAddr = envOrDefault("HTTP_LISTEN_ADDR", cfg.HTTPListenAddr)
	cfg.Timezone = envOrDefault("TIMEZONE", cfg.Timezone)
	cfg.RegisterWebhook = parseBoolEnv("REGISTER_WEBHOOK", cfg.RegisterWebhook)
	cfg.DropPendingUpdate = parseBoolEnv("DROP_PENDING_UPDATES", false)

	var err error
	cfg.AllowedUserIDs, err = parseIDListEnv("ALLOWED_USER_IDS")
	if err != nil {
		return Config{}, fmt.Errorf("parse ALLOWED_USER_IDS: %w", err)
	}
	cfg.AllowedChatIDs, err = parseIDListEnv("ALLOWED_CHAT_IDS")
	if err != nil {
		return Config{}, fmt.Errorf("parse ALLOWED_CHAT_IDS: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	var missing []string
	if c.BotToken == "" {
		missing = append(missing, "BOT_TOKEN")
	}
	if c.DatabasePath == "" {
		missing = append(missing, "DATABASE_PATH")
	}
	if c.WebhookPublicURL == "" {
		missing = append(missing, "WEBHOOK_PUBLIC_URL")
	}
	if c.WebhookPath == "" {
		missing = append(missing, "WEBHOOK_PATH")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required env vars: %s", strings.Join(missing, ", "))
	}
	if !strings.HasPrefix(c.WebhookPath, "/") {
		return errors.New("WEBHOOK_PATH must start with '/'")
	}
	return nil
}

func (c Config) IsAllowed(userID, chatID int64) bool {
	if len(c.AllowedUserIDs) == 0 && len(c.AllowedChatIDs) == 0 {
		return false
	}
	if containsID(c.AllowedUserIDs, userID) {
		return true
	}
	return containsID(c.AllowedChatIDs, chatID)
}

func parseIDListEnv(key string) ([]int64, error) {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid id %q", part)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func parseBoolEnv(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "1", "true", "yes", "y":
		return true
	case "0", "false", "no", "n":
		return false
	default:
		return fallback
	}
}

func envOrDefault(key, fallback string) string {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	return strings.TrimSpace(raw)
}

func containsID(list []int64, target int64) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
