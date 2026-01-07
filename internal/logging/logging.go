package logging

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

type TelegoAdapter struct {
	logger   *slog.Logger
	replacer *strings.Replacer
}

func New(level string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(level)}
	handler := slog.NewJSONHandler(os.Stdout, opts)
	return slog.New(handler).With("app", "telegram-house-view-bot")
}

func NewWithFormat(level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(level)}
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "text", "console":
		return slog.New(slog.NewTextHandler(os.Stdout, opts)).With("app", "telegram-house-view-bot")
	default:
		return slog.New(slog.NewJSONHandler(os.Stdout, opts)).With("app", "telegram-house-view-bot")
	}
}

func NewTelegoAdapter(logger *slog.Logger, botToken string) *TelegoAdapter {
	replacer := strings.NewReplacer(botToken, "[redacted]")
	return &TelegoAdapter{logger: logger, replacer: replacer}
}

func (t *TelegoAdapter) Debugf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	message = t.replacer.Replace(message)
	t.logger.Debug(message)
}

func (t *TelegoAdapter) Errorf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	message = t.replacer.Replace(message)
	t.logger.Error(message)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
