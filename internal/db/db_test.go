package db

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestCancelDrafts(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	draft, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/123",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}

	booked, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/456",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create second draft: %v", err)
	}

	other, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       2,
		ChatID:       20,
		RightmoveURL: "https://www.rightmove.co.uk/properties/789",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create other draft: %v", err)
	}

	start := time.Date(2026, 1, 10, 18, 30, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	if err := store.FinalizeViewing(ctx, booked.ID, start, end); err != nil {
		t.Fatalf("finalize viewing: %v", err)
	}

	updated, err := store.CancelDrafts(ctx, 1)
	if err != nil {
		t.Fatalf("cancel drafts: %v", err)
	}
	if updated != 1 {
		t.Fatalf("expected 1 draft cancelled, got %d", updated)
	}

	view1, err := store.GetViewing(ctx, draft.ID)
	if err != nil {
		t.Fatalf("load draft: %v", err)
	}
	if view1.Status != statusCancelled {
		t.Fatalf("expected draft cancelled, got %q", view1.Status)
	}

	view2, err := store.GetViewing(ctx, booked.ID)
	if err != nil {
		t.Fatalf("load booked: %v", err)
	}
	if view2.Status != statusBooked {
		t.Fatalf("expected booked status, got %q", view2.Status)
	}

	view3, err := store.GetViewing(ctx, other.ID)
	if err != nil {
		t.Fatalf("load other: %v", err)
	}
	if view3.Status != statusDraft {
		t.Fatalf("expected other draft unchanged, got %q", view3.Status)
	}
}

func newTestStore(t *testing.T) (*Store, func()) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.sqlite")
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := Migrate(context.Background(), conn); err != nil {
		_ = conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	return NewStore(conn), func() { _ = conn.Close() }
}
