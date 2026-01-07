package telegram

import "testing"

func TestExtractRightmoveURL(t *testing.T) {
	text := "Check https://www.rightmove.co.uk/properties/12345678 for details"
	got := extractRightmoveURL(text)
	if got != "https://www.rightmove.co.uk/properties/12345678" {
		t.Fatalf("unexpected url: %q", got)
	}

	if extractRightmoveURL("no links here") != "" {
		t.Fatalf("expected empty url when none present")
	}
}

func TestParseLimit(t *testing.T) {
	if got := parseLimit("/upcoming 5", 10); got != 5 {
		t.Fatalf("expected limit 5, got %d", got)
	}
	if got := parseLimit("/upcoming", 10); got != 10 {
		t.Fatalf("expected fallback limit, got %d", got)
	}
	if got := parseLimit("/upcoming abc", 10); got != 10 {
		t.Fatalf("expected fallback limit for invalid input, got %d", got)
	}
	if got := parseLimit("/upcoming 999", 10); got != 50 {
		t.Fatalf("expected max limit 50, got %d", got)
	}
}
