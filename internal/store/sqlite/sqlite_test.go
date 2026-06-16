package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/store"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	// A file in t.TempDir exercises the real on-disk WAL path.
	path := filepath.Join(t.TempDir(), "events.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSaveAndRecentRoundTrip(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)

	want := store.Event{Timestamp: base, Title: "ISS", Source: "open-notify", Message: "overhead"}
	id, err := s.Save(ctx, want)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if id != 1 {
		t.Fatalf("first id = %d, want 1", id)
	}

	got, err := s.Recent(ctx, 10)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	g := got[0]
	if g.ID != 1 || g.Title != want.Title || g.Source != want.Source || g.Message != want.Message {
		t.Errorf("round-trip mismatch: %+v", g)
	}
	if !g.Timestamp.Equal(base) {
		t.Errorf("timestamp = %v, want %v", g.Timestamp, base)
	}
}

func TestRecentOrdersNewestFirstAndLimits(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	base := time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)

	for i, title := range []string{"old", "mid", "new"} {
		_, err := s.Save(ctx, store.Event{
			Timestamp: base.Add(time.Duration(i) * time.Hour),
			Title:     title, Source: "t", Message: "m",
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.Recent(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Title != "new" || got[1].Title != "mid" {
		t.Fatalf("got %+v, want [new, mid]", got)
	}
}

func TestDataPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	ctx := context.Background()

	s1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.Save(ctx, store.Event{Timestamp: time.Now(), Title: "persisted"}); err != nil {
		t.Fatal(err)
	}
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	got, err := s2.Recent(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "persisted" {
		t.Fatalf("after reopen got %+v, want one 'persisted' event", got)
	}
}
