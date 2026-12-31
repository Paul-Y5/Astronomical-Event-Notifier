package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Paul-Y5/lynceus/internal/store"
	"github.com/Paul-Y5/lynceus/internal/store/sqlite"
)

var pass = time.Date(2026, 12, 31, 18, 12, 0, 0, time.UTC)

func repositories(t *testing.T) map[string]store.Repository {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "lynceus.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return map[string]store.Repository{"memory": store.NewMemory(), "sqlite": db}
}

func save(t *testing.T, repo store.Repository, e store.Event) {
	t.Helper()
	if _, err := repo.Save(context.Background(), e); err != nil {
		t.Fatal(err)
	}
}

func TestAlerted(t *testing.T) {
	for name, repo := range repositories(t) {
		t.Run(name, func(t *testing.T) {
			save(t, repo, store.Event{Timestamp: pass, Kind: "iss", Subject: "ISS", EventAt: pass})
			tests := []struct {
				kind, subject string
				at            time.Time
				want          bool
			}{
				{"iss", "ISS", pass, true},
				{"iss", "ISS", pass.Add(18 * time.Minute), true},
				{"iss", "ISS", pass.Add(-18 * time.Minute), true},
				{"iss", "ISS", pass.Add(21 * time.Minute), false},
				{"meteors", "ISS", pass, false},
				{"iss", "Hubble", pass, false},
			}
			for _, tt := range tests {
				got, err := repo.Alerted(context.Background(), tt.kind, tt.subject, tt.at, 20*time.Minute)
				if err != nil || got != tt.want {
					t.Errorf("Alerted(%s, %s, %v) = %v, %v; want %v", tt.kind, tt.subject, tt.at, got, err, tt.want)
				}
			}
		})
	}
}

func TestLastSent(t *testing.T) {
	for name, repo := range repositories(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if _, found, err := repo.LastSent(ctx, "artemis", "Artemis III"); found || err != nil {
				t.Fatalf("empty store: %v, %v", found, err)
			}
			latest := pass.Add(48 * time.Hour)
			save(t, repo, store.Event{Timestamp: latest, Kind: "artemis", Subject: "Artemis III"})
			save(t, repo, store.Event{Timestamp: pass, Kind: "artemis", Subject: "Artemis III"})
			save(t, repo, store.Event{Timestamp: latest.Add(time.Hour), Kind: "iss", Subject: "ISS"})
			got, found, err := repo.LastSent(ctx, "artemis", "Artemis III")
			if err != nil || !found || !got.Equal(latest) {
				t.Errorf("LastSent = %v, %v, %v; want %v", got, found, err, latest)
			}
		})
	}
}

func TestAlertsSurviveReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lynceus.db")
	first, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	save(t, first, store.Event{Timestamp: pass, Kind: "iss", Subject: "ISS", EventAt: pass})
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if found, err := second.Alerted(context.Background(), "iss", "ISS", pass, time.Minute); err != nil || !found {
		t.Errorf("Alerted after reopening = %v, %v", found, err)
	}
	events, err := second.Recent(context.Background(), 1)
	if err != nil || len(events) != 1 || events[0].Kind != "iss" || !events[0].EventAt.Equal(pass) {
		t.Errorf("Recent = %+v, %v", events, err)
	}
}
