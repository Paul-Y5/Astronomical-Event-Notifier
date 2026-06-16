package store

import (
	"context"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

func TestEventFromNotification(t *testing.T) {
	ts := time.Date(2026, 6, 16, 22, 0, 0, 0, time.UTC)
	n := models.Notification{Title: "ISS", Source: "open-notify", Message: "overhead"}
	got := EventFromNotification(n, ts)
	if got.Title != n.Title || got.Source != n.Source || got.Message != n.Message {
		t.Errorf("mapping lost fields: %+v", got)
	}
	if !got.Timestamp.Equal(ts) {
		t.Errorf("timestamp = %v, want %v", got.Timestamp, ts)
	}
	if got.ID != 0 {
		t.Errorf("ID should be unset before Save, got %d", got.ID)
	}
}

func TestMemorySaveAssignsIncrementingIDs(t *testing.T) {
	m := NewMemory()
	id1, _ := m.Save(context.Background(), Event{Title: "a"})
	id2, _ := m.Save(context.Background(), Event{Title: "b"})
	if id1 != 1 || id2 != 2 {
		t.Fatalf("ids = %d, %d; want 1, 2", id1, id2)
	}
}

func TestMemoryRecentNewestFirstAndLimited(t *testing.T) {
	m := NewMemory()
	base := time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)
	_, _ = m.Save(context.Background(), Event{Title: "old", Timestamp: base})
	_, _ = m.Save(context.Background(), Event{Title: "mid", Timestamp: base.Add(time.Hour)})
	_, _ = m.Save(context.Background(), Event{Title: "new", Timestamp: base.Add(2 * time.Hour)})

	got, err := m.Recent(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Title != "new" || got[1].Title != "mid" {
		t.Errorf("order = %q, %q; want new, mid", got[0].Title, got[1].Title)
	}
}
