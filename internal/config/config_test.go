package config

import "testing"

func TestLoadValid(t *testing.T) {
	t.Setenv("BOT_TOKEN", "token")
	t.Setenv("DATABASE_PATH", "/tmp/bot.sqlite")
	t.Setenv("WEBHOOK_PUBLIC_URL", "https://example.com")
	t.Setenv("WEBHOOK_PATH", "/telegram/webhook")
	t.Setenv("ALLOWED_USER_IDS", "123, 456")
	t.Setenv("ALLOWED_CHAT_IDS", "-1001")
	t.Setenv("REGISTER_WEBHOOK", "false")
	t.Setenv("DROP_PENDING_UPDATES", "true")
	t.Setenv("LOG_FORMAT", "text")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected config to load, got error: %v", err)
	}
	if cfg.HTTPListenAddr != ":8080" {
		t.Fatalf("expected default HTTP listen addr, got %q", cfg.HTTPListenAddr)
	}
	if cfg.Timezone != "Europe/London" {
		t.Fatalf("expected default timezone, got %q", cfg.Timezone)
	}
	if cfg.RegisterWebhook {
		t.Fatalf("expected RegisterWebhook false")
	}
	if !cfg.DropPendingUpdate {
		t.Fatalf("expected DropPendingUpdate true")
	}
	if cfg.LogFormat != "text" {
		t.Fatalf("expected LogFormat text, got %q", cfg.LogFormat)
	}
	if !cfg.IsAllowed(123, 0) {
		t.Fatalf("expected user to be allowed")
	}
	if !cfg.IsAllowed(0, -1001) {
		t.Fatalf("expected chat to be allowed")
	}
}

func TestLoadMissingRequired(t *testing.T) {
	t.Setenv("BOT_TOKEN", "")
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("WEBHOOK_PUBLIC_URL", "")
	t.Setenv("WEBHOOK_PATH", "")

	if _, err := Load(); err == nil {
		t.Fatalf("expected error when required env vars are missing")
	}
}
