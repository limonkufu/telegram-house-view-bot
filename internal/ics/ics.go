package ics

import (
	"fmt"
	"strings"
	"time"

	ical "github.com/arran4/golang-ical"

	"telegram-house-view-bot/internal/db"
)

func BuildViewingICS(viewing db.Viewing) ([]byte, string, error) {
	if viewing.StartsAtUTC == nil || viewing.EndsAtUTC == nil {
		return nil, "", fmt.Errorf("missing start/end time")
	}
	uid := buildUID(viewing)
	cal := ical.NewCalendar()
	cal.SetProductId("-//telegram-house-view-bot//EN")
	cal.SetMethod(ical.MethodRequest)

	event := cal.AddEvent(uid)
	event.SetSummary(buildSummary(viewing))
	event.SetDescription(buildDescription(viewing))
	if viewing.Address != "" {
		event.SetLocation(viewing.Address)
	}
	event.SetStartAt(viewing.StartsAtUTC.UTC())
	event.SetEndAt(viewing.EndsAtUTC.UTC())

	filename := buildFilename(viewing)
	return []byte(cal.Serialize()), filename, nil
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

func buildDescription(viewing db.Viewing) string {
	lines := []string{
		fmt.Sprintf("Rightmove: %s", viewing.RightmoveURL),
	}
	return strings.Join(lines, "\n")
}

func buildUID(viewing db.Viewing) string {
	start := "unknown"
	if viewing.StartsAtUTC != nil {
		start = viewing.StartsAtUTC.UTC().Format(time.RFC3339)
	}
	if viewing.PropertyID != "" {
		return fmt.Sprintf("rightmove-%s-%s@telegram-house-view-bot", viewing.PropertyID, start)
	}
	return fmt.Sprintf("rightmove-%d-%s@telegram-house-view-bot", viewing.ID, start)
}

func buildFilename(viewing db.Viewing) string {
	if viewing.PropertyID != "" {
		return fmt.Sprintf("rightmove-%s.ics", viewing.PropertyID)
	}
	return fmt.Sprintf("viewing-%d.ics", viewing.ID)
}
