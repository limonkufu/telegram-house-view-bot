package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	tu "github.com/mymmrac/telego/telegoutil"

	"telegram-house-view-bot/internal/config"
	"telegram-house-view-bot/internal/db"
	"telegram-house-view-bot/internal/ics"
	"telegram-house-view-bot/internal/rightmove"
)

const defaultUpcomingLimit = 10

type Service struct {
	bot *telego.Bot
	db  *db.Store
	cfg config.Config
	tz  *time.Location
	log *slog.Logger
}

func NewService(bot *telego.Bot, store *db.Store, cfg config.Config, tz *time.Location, log *slog.Logger) *Service {
	return &Service{
		bot: bot,
		db:  store,
		cfg: cfg,
		tz:  tz,
		log: log,
	}
}

func (s *Service) Register(handler *th.BotHandler) {
	handler.HandleMessage(s.handleHelp, th.CommandEqual("help"))
	handler.HandleMessage(s.handleUpcoming, th.CommandEqual("upcoming"))
	handler.HandleMessage(s.handleSearch, th.CommandEqual("search"))
	handler.HandleMessage(s.handleCancel, th.CommandEqual("cancel"))
	handler.HandleMessage(s.handleRightmoveLink, th.AnyMessageWithText())
	handler.HandleCallbackQuery(s.handleCallback, th.AnyCallbackQueryWithMessage())
}

func (s *Service) handleHelp(ctx *th.Context, message telego.Message) error {
	if !s.isAllowedMessage(message) {
		s.logMessage(ctx, message).Debug("help denied by allowlist")
		return nil
	}
	s.logMessage(ctx, message).Debug("help requested")
	text := strings.Join([]string{
		"Send a Rightmove link to start a draft viewing.",
		"Commands:",
		"/upcoming [n] - list next n viewings",
		"/search <query> - search by URL or address",
		"/cancel - cancel your active draft",
	}, "\n")
	_, err := s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), text))
	return err
}

func (s *Service) handleUpcoming(ctx *th.Context, message telego.Message) error {
	if !s.isAllowedMessage(message) {
		s.logMessage(ctx, message).Debug("upcoming denied by allowlist")
		return nil
	}
	limit := parseLimit(message.Text, defaultUpcomingLimit)
	s.logMessage(ctx, message).Info("list upcoming", "limit", limit)
	viewings, err := s.db.ListUpcoming(ctx, message.From.ID, limit)
	if err != nil {
		s.logMessage(ctx, message).Error("list upcoming failed", "error", err)
		return s.sendError(ctx, message.Chat.ID, "Could not load upcoming viewings.")
	}
	if len(viewings) == 0 {
		_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), "No upcoming viewings."))
		return err
	}
	for _, viewing := range viewings {
		if err := s.sendViewingCard(ctx, message.Chat.ID, viewing); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handleCancel(ctx *th.Context, message telego.Message) error {
	if !s.isAllowedMessage(message) {
		s.logMessage(ctx, message).Debug("cancel denied by allowlist")
		return nil
	}
	s.logMessage(ctx, message).Info("cancel requested")
	count, err := s.db.CancelDrafts(ctx, message.From.ID)
	if err != nil {
		s.logMessage(ctx, message).Error("cancel drafts failed", "error", err)
		return s.sendError(ctx, message.Chat.ID, "Could not cancel draft.")
	}
	if count == 0 {
		_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), "No active draft to cancel."))
		return err
	}
	_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), "Draft cancelled."))
	return err
}

func (s *Service) handleSearch(ctx *th.Context, message telego.Message) error {
	if !s.isAllowedMessage(message) {
		s.logMessage(ctx, message).Debug("search denied by allowlist")
		return nil
	}
	_, _, args := tu.ParseCommand(message.Text)
	query := strings.TrimSpace(strings.Join(args, " "))
	if query == "" {
		return s.sendError(ctx, message.Chat.ID, "Provide a search query or Rightmove URL.")
	}
	s.logMessage(ctx, message).Info("search viewings", "query", query)
	results, err := s.db.SearchViewings(ctx, message.From.ID, query, 10)
	if err != nil {
		s.logMessage(ctx, message).Error("search failed", "error", err)
		return s.sendError(ctx, message.Chat.ID, "Search failed.")
	}
	if len(results) == 0 {
		_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), "No matches found."))
		return err
	}
	for _, viewing := range results {
		if err := s.sendViewingCard(ctx, message.Chat.ID, viewing); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handleRightmoveLink(ctx *th.Context, message telego.Message) error {
	if !s.isAllowedMessage(message) {
		s.logMessage(ctx, message).Debug("rightmove denied by allowlist")
		return nil
	}
	url := extractRightmoveURL(message.Text)
	if url == "" {
		return s.sendError(ctx, message.Chat.ID, "Send a Rightmove link like https://www.rightmove.co.uk/properties/12345678")
	}

	propertyID := rightmove.ExtractPropertyID(url)
	s.logMessage(ctx, message).Info("rightmove link received", "url", url, "property_id", propertyID)
	details, err := rightmove.FetchAndParse(ctx, url)
	if err != nil {
		s.logMessage(ctx, message).Warn("rightmove parse failed", "error", err)
		details = rightmove.PropertyDetails{}
	}
	if details.Address != "" || details.Price != "" || details.Agency != "" {
		s.logMessage(ctx, message).Debug(
			"rightmove parsed",
			"address", details.Address,
			"price", details.Price,
			"agency", details.Agency,
		)
	}

	if err := s.db.AbandonDrafts(ctx, message.From.ID); err != nil {
		s.logMessage(ctx, message).Error("abandon drafts failed", "error", err)
		return s.sendError(ctx, message.Chat.ID, "Could not start a new draft.")
	}

	viewing, err := s.db.CreateDraftViewing(ctx, db.Viewing{
		UserID:       message.From.ID,
		ChatID:       message.Chat.ID,
		RightmoveURL: url,
		PropertyID:   propertyID,
		Address:      details.Address,
		Agency:       details.Agency,
		Price:        details.Price,
		Timezone:     s.cfg.Timezone,
	})
	if err != nil {
		s.logMessage(ctx, message).Error("create draft failed", "error", err)
		return s.sendError(ctx, message.Chat.ID, "Could not create a draft viewing.")
	}

	s.logMessage(ctx, message).Info("draft created", "viewing_id", viewing.ID)
	preview := fmt.Sprintf("Draft created: %s\nPick a date:", buildSummary(viewing))
	keyboard := buildDateKeyboard(viewing.ID, time.Now().In(s.tz))
	_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(message.Chat.ID), preview).WithReplyMarkup(keyboard))
	return err
}

func (s *Service) handleCallback(ctx *th.Context, query telego.CallbackQuery) error {
	chatID := query.Message.GetChat().ID
	if !s.cfg.IsAllowed(query.From.ID, chatID) {
		s.logCallback(ctx, query).Debug("callback denied by allowlist")
		return nil
	}
	if query.Data == "" {
		s.logCallback(ctx, query).Debug("callback ignored (empty data)")
		return nil
	}
	s.logCallback(ctx, query).Debug("callback received", "data", query.Data)

	parts := strings.Split(query.Data, ":")
	switch parts[0] {
	case "date":
		if len(parts) != 3 {
			return s.answerCallback(ctx, query.ID, "Invalid date selection.")
		}
		viewingID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		date := parts[2]
		s.logCallback(ctx, query).Info("date selected", "viewing_id", viewingID, "date", date)
		keyboard := buildTimeKeyboard(viewingID, date)
		_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), "Pick a time:").WithReplyMarkup(keyboard))
		if err != nil {
			return err
		}
		return s.answerCallback(ctx, query.ID, "")
	case "hour":
		if len(parts) != 4 {
			return s.answerCallback(ctx, query.ID, "Invalid hour selection.")
		}
		viewingID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		date := parts[2]
		hour := parts[3]
		keyboard := buildMinuteKeyboard(viewingID, date, hour)
		_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), "Pick minutes:").WithReplyMarkup(keyboard))
		if err != nil {
			return err
		}
		return s.answerCallback(ctx, query.ID, "")
	case "time":
		if len(parts) != 5 {
			return s.answerCallback(ctx, query.ID, "Invalid time selection.")
		}
		viewingID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		date := parts[2]
		hour := parts[3]
		minute := parts[4]
		s.logCallback(ctx, query).Info("time selected", "viewing_id", viewingID, "date", date, "hour", hour, "minute", minute)
		if err := s.finalizeViewing(ctx, viewingID, date, hour, minute, chatID); err != nil {
			return err
		}
		return s.answerCallback(ctx, query.ID, "Viewing booked.")
	case "details":
		if len(parts) != 2 {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		viewingID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		s.logCallback(ctx, query).Info("details requested", "viewing_id", viewingID)
		if err := s.sendDetails(ctx, chatID, viewingID); err != nil {
			return err
		}
		return s.answerCallback(ctx, query.ID, "")
	case "ics":
		if len(parts) != 2 {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		viewingID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return s.answerCallback(ctx, query.ID, "Invalid selection.")
		}
		s.logCallback(ctx, query).Info("ics requested", "viewing_id", viewingID)
		if err := s.sendICS(ctx, chatID, viewingID); err != nil {
			return err
		}
		return s.answerCallback(ctx, query.ID, "")
	default:
		s.logCallback(ctx, query).Debug("callback ignored (unknown prefix)", "data", query.Data)
		return s.answerCallback(ctx, query.ID, "")
	}
}

func (s *Service) finalizeViewing(ctx context.Context, viewingID int64, date, hour, minute string, chatID int64) error {
	viewing, err := s.db.GetViewing(ctx, viewingID)
	if err != nil {
		s.log.Error("load viewing failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Could not find that viewing.")
	}

	if viewing.Status == "booked" {
		s.log.Info("viewing already booked", "viewing_id", viewingID)
		return s.sendICS(ctx, chatID, viewingID)
	}

	localStart, err := time.ParseInLocation("2006-01-02 15:04", fmt.Sprintf("%s %s:%s", date, hour, minute), s.tz)
	if err != nil {
		s.log.Error("parse time failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Invalid time selection.")
	}
	localEnd := localStart.Add(30 * time.Minute)
	if err := s.db.FinalizeViewing(ctx, viewingID, localStart.UTC(), localEnd.UTC()); err != nil {
		s.log.Error("finalize viewing failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Failed to book viewing.")
	}
	s.log.Info("viewing booked", "viewing_id", viewingID, "start_utc", localStart.UTC().Format(time.RFC3339))
	return s.sendConfirmation(ctx, chatID, viewingID)
}

func (s *Service) sendConfirmation(ctx context.Context, chatID, viewingID int64) error {
	viewing, err := s.db.GetViewing(ctx, viewingID)
	if err != nil {
		return err
	}
	if err := s.sendICS(ctx, chatID, viewingID); err != nil {
		return err
	}
	localStart := ""
	if viewing.StartsAtUTC != nil {
		localStart = viewing.StartsAtUTC.In(s.tz).Format("Mon 02 Jan 15:04")
	}
	note := fmt.Sprintf("Viewing: %s\nWhen: %s\nRightmove: %s",
		buildSummary(viewing), localStart, viewing.RightmoveURL,
	)
	_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), note))
	return err
}

func (s *Service) sendICS(ctx context.Context, chatID, viewingID int64) error {
	viewing, err := s.db.GetViewing(ctx, viewingID)
	if err != nil {
		s.log.Error("load viewing for ics failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Could not load viewing.")
	}
	data, filename, err := ics.BuildViewingICS(viewing)
	if err != nil {
		s.log.Error("ics build failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Could not generate ICS.")
	}
	document := tu.File(tu.NameBytes(data, filename))
	_, err = s.bot.SendDocument(ctx, tu.Document(tu.ID(chatID), document))
	return err
}

func (s *Service) sendDetails(ctx context.Context, chatID, viewingID int64) error {
	viewing, err := s.db.GetViewing(ctx, viewingID)
	if err != nil {
		s.log.Error("load viewing for details failed", "viewing_id", viewingID, "error", err)
		return s.sendError(ctx, chatID, "Could not load viewing.")
	}
	var start string
	if viewing.StartsAtUTC != nil {
		start = viewing.StartsAtUTC.In(s.tz).Format("Mon 02 Jan 15:04")
	} else {
		start = "Not scheduled"
	}
	text := fmt.Sprintf("%s\nWhen: %s\nRightmove: %s",
		buildSummary(viewing),
		start,
		viewing.RightmoveURL,
	)
	_, err = s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), text))
	return err
}

func (s *Service) sendViewingCard(ctx context.Context, chatID int64, viewing db.Viewing) error {
	start := "TBD"
	if viewing.StartsAtUTC != nil {
		start = viewing.StartsAtUTC.In(s.tz).Format("Mon 02 Jan 15:04")
	}
	text := fmt.Sprintf("%s — %s", start, buildSummary(viewing))
	keyboard := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("Details").WithCallbackData(fmt.Sprintf("details:%d", viewing.ID)),
			tu.InlineKeyboardButton("ICS").WithCallbackData(fmt.Sprintf("ics:%d", viewing.ID)),
		),
	)
	_, err := s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), text).WithReplyMarkup(keyboard))
	return err
}

func (s *Service) sendError(ctx context.Context, chatID int64, message string) error {
	s.log.Warn("user-facing error", "chat_id", chatID, "message", message)
	_, err := s.bot.SendMessage(ctx, tu.Message(tu.ID(chatID), message))
	return err
}

func (s *Service) answerCallback(ctx context.Context, queryID, text string) error {
	params := tu.CallbackQuery(queryID)
	if text != "" {
		params.WithText(text)
	}
	return s.bot.AnswerCallbackQuery(ctx, params)
}

func (s *Service) isAllowedMessage(message telego.Message) bool {
	if message.From == nil {
		return false
	}
	return s.cfg.IsAllowed(message.From.ID, message.Chat.ID)
}

func (s *Service) logMessage(ctx *th.Context, message telego.Message) *slog.Logger {
	userID := int64(0)
	if message.From != nil {
		userID = message.From.ID
	}
	return s.log.With(
		"update_id", ctx.UpdateID(),
		"user_id", userID,
		"chat_id", message.Chat.ID,
	)
}

func (s *Service) logCallback(ctx *th.Context, query telego.CallbackQuery) *slog.Logger {
	return s.log.With(
		"update_id", ctx.UpdateID(),
		"user_id", query.From.ID,
		"chat_id", query.Message.GetChat().ID,
	)
}

func buildSummary(viewing db.Viewing) string {
	base := viewing.Address
	if base == "" && viewing.PropertyID != "" {
		base = fmt.Sprintf("Rightmove viewing %s", viewing.PropertyID)
	}
	if base == "" {
		base = "Rightmove viewing"
	}
	if viewing.Price != "" && viewing.Address != "" {
		base = fmt.Sprintf("%s - %s", viewing.Address, viewing.Price)
	}
	if viewing.Address != "" && viewing.Agency != "" {
		return fmt.Sprintf("%s - %s", base, viewing.Agency)
	}
	return base
}

func buildDateKeyboard(viewingID int64, now time.Time) *telego.InlineKeyboardMarkup {
	buttons := make([]telego.InlineKeyboardButton, 0, 14)
	for i := 0; i < 14; i++ {
		date := now.AddDate(0, 0, i)
		label := date.Format("Mon 02 Jan")
		data := fmt.Sprintf("date:%d:%s", viewingID, date.Format("2006-01-02"))
		buttons = append(buttons, tu.InlineKeyboardButton(label).WithCallbackData(data))
	}
	return tu.InlineKeyboardGrid(tu.InlineKeyboardCols(2, buttons...))
}

func buildTimeKeyboard(viewingID int64, date string) *telego.InlineKeyboardMarkup {
	var buttons []telego.InlineKeyboardButton
	for hour := 9; hour <= 19; hour++ {
		for _, minute := range []int{0, 30} {
			label := fmt.Sprintf("%02d:%02d", hour, minute)
			data := fmt.Sprintf("time:%d:%s:%02d:%02d", viewingID, date, hour, minute)
			buttons = append(buttons, tu.InlineKeyboardButton(label).WithCallbackData(data))
		}
	}
	return tu.InlineKeyboardGrid(tu.InlineKeyboardCols(4, buttons...))
}

func buildHourKeyboard(viewingID int64, date string) *telego.InlineKeyboardMarkup {
	var buttons []telego.InlineKeyboardButton
	for hour := 9; hour <= 19; hour++ {
		label := fmt.Sprintf("%02d:00", hour)
		data := fmt.Sprintf("hour:%d:%s:%02d", viewingID, date, hour)
		buttons = append(buttons, tu.InlineKeyboardButton(label).WithCallbackData(data))
	}
	return tu.InlineKeyboardGrid(tu.InlineKeyboardCols(4, buttons...))
}

func buildMinuteKeyboard(viewingID int64, date, hour string) *telego.InlineKeyboardMarkup {
	minutes := []string{"00", "10", "20", "30", "40", "50"}
	var buttons []telego.InlineKeyboardButton
	for _, minute := range minutes {
		label := fmt.Sprintf("%s:%s", hour, minute)
		data := fmt.Sprintf("time:%d:%s:%s:%s", viewingID, date, hour, minute)
		buttons = append(buttons, tu.InlineKeyboardButton(label).WithCallbackData(data))
	}
	return tu.InlineKeyboardGrid(tu.InlineKeyboardCols(3, buttons...))
}

func extractRightmoveURL(text string) string {
	parts := strings.Fields(text)
	for _, part := range parts {
		if strings.Contains(part, "rightmove.co.uk") {
			return strings.TrimSpace(part)
		}
	}
	return ""
}

func parseLimit(text string, fallback int) int {
	_, _, args := tu.ParseCommand(text)
	if len(args) == 0 {
		return fallback
	}
	limit, err := strconv.Atoi(args[0])
	if err != nil || limit <= 0 {
		return fallback
	}
	if limit > 50 {
		return 50
	}
	return limit
}
