package ics

import (
	"strings"
	"testing"
	"time"

	"telegram-house-view-bot/internal/db"
)

func TestBuildViewingICS(t *testing.T) {
	start := time.Date(2026, 1, 10, 18, 30, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	viewing := db.Viewing{
		ID:           1,
		PropertyID:   "12345678",
		Address:      "4 Loman Way, Sandbach",
		Agency:       "StephenBrowne",
		Price:        "£530,000",
		RightmoveURL: "https://www.rightmove.co.uk/properties/12345678",
		StartsAtUTC:  &start,
		EndsAtUTC:    &end,
	}

	data, filename, err := BuildViewingICS(viewing)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if filename != "rightmove-12345678.ics" {
		t.Fatalf("unexpected filename: %q", filename)
	}
	content := string(data)
	if !strings.Contains(content, "SUMMARY:4 Loman Way\\, Sandbach - £530\\,000 - StephenBrowne") {
		t.Fatalf("summary missing from ICS: %s", content)
	}
	if !strings.Contains(content, "DTSTART:20260110T183000Z") {
		t.Fatalf("start time missing from ICS: %s", content)
	}
	if !strings.Contains(content, "Rightmove: https://www.rightmove.co.uk/properties/12345678") {
		t.Fatalf("description missing from ICS: %s", content)
	}
}

func TestBuildViewingICSMissingTimes(t *testing.T) {
	_, _, err := BuildViewingICS(db.Viewing{RightmoveURL: "https://example.com"})
	if err == nil {
		t.Fatalf("expected error for missing times")
	}
}
