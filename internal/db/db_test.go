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

func TestDeleteViewing(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	viewing, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/123",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}

	other, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       2,
		ChatID:       20,
		RightmoveURL: "https://www.rightmove.co.uk/properties/456",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create other draft: %v", err)
	}

	deleted, err := store.DeleteViewing(ctx, 1, viewing.ID)
	if err != nil {
		t.Fatalf("delete viewing: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 row deleted, got %d", deleted)
	}

	if _, err := store.GetViewing(ctx, viewing.ID); err == nil {
		t.Fatalf("expected missing viewing to error")
	}

	stillThere, err := store.GetViewing(ctx, other.ID)
	if err != nil {
		t.Fatalf("load other viewing: %v", err)
	}
	if stillThere.ID != other.ID {
		t.Fatalf("unexpected viewing loaded")
	}
}

func TestDeletePropertyViewings(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	viewingA, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/123",
		PropertyID:   "123",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create viewing A: %v", err)
	}
	viewingB, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/123#/?channel=RES_BUY",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create viewing B: %v", err)
	}
	other, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/456",
		PropertyID:   "456",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create other viewing: %v", err)
	}

	count, err := store.CountPropertyViewings(ctx, 1, "123", viewingA.RightmoveURL)
	if err != nil {
		t.Fatalf("count property viewings: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 viewings, got %d", count)
	}

	deleted, err := store.DeletePropertyViewings(ctx, 1, "123", viewingA.RightmoveURL)
	if err != nil {
		t.Fatalf("delete property viewings: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 viewings deleted, got %d", deleted)
	}

	if _, err := store.GetViewing(ctx, viewingA.ID); err == nil {
		t.Fatalf("expected viewing A deleted")
	}
	if _, err := store.GetViewing(ctx, viewingB.ID); err == nil {
		t.Fatalf("expected viewing B deleted")
	}

	remaining, err := store.GetViewing(ctx, other.ID)
	if err != nil {
		t.Fatalf("expected other viewing to remain: %v", err)
	}
	if remaining.ID != other.ID {
		t.Fatalf("unexpected remaining viewing")
	}
}

func TestListAllViewings(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	first, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/111",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/222",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}

	start := time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	if err := store.FinalizeViewing(ctx, second.ID, start, end); err != nil {
		t.Fatalf("finalize second: %v", err)
	}

	viewings, err := store.ListAllViewings(ctx, 1, 0)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(viewings) != 2 {
		t.Fatalf("expected 2 viewings, got %d", len(viewings))
	}
	if viewings[0].ID != first.ID {
		t.Fatalf("expected first viewing first, got %d", viewings[0].ID)
	}
}

func TestListAllViewingsPage(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	first, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/111",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/222",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}

	viewings, err := store.ListAllViewingsPage(ctx, 1, 1, 0)
	if err != nil {
		t.Fatalf("list page: %v", err)
	}
	if len(viewings) != 1 {
		t.Fatalf("expected 1 viewing, got %d", len(viewings))
	}
	if viewings[0].ID != first.ID {
		t.Fatalf("expected first viewing, got %d", viewings[0].ID)
	}

	next, err := store.ListAllViewingsPage(ctx, 1, 1, 1)
	if err != nil {
		t.Fatalf("list next page: %v", err)
	}
	if len(next) != 1 || next[0].ID != second.ID {
		t.Fatalf("expected second viewing, got %+v", next)
	}
}

func TestListUpcomingPage(t *testing.T) {
	ctx := context.Background()
	store, cleanup := newTestStore(t)
	defer cleanup()

	first, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/111",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := store.CreateDraftViewing(ctx, Viewing{
		UserID:       1,
		ChatID:       10,
		RightmoveURL: "https://www.rightmove.co.uk/properties/222",
		Timezone:     "Europe/London",
	})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}

	start := time.Now().Add(2 * time.Hour).UTC()
	end := start.Add(30 * time.Minute)
	if err := store.FinalizeViewing(ctx, first.ID, start, end); err != nil {
		t.Fatalf("finalize first: %v", err)
	}
	if err := store.FinalizeViewing(ctx, second.ID, start.Add(2*time.Hour), end.Add(2*time.Hour)); err != nil {
		t.Fatalf("finalize second: %v", err)
	}

	viewings, err := store.ListUpcomingPage(ctx, 1, 1, 0)
	if err != nil {
		t.Fatalf("list upcoming: %v", err)
	}
	if len(viewings) != 1 || viewings[0].ID != first.ID {
		t.Fatalf("expected first upcoming, got %+v", viewings)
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
