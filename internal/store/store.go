// Package store defines the Repository port — the boundary through which
// events are persisted — and an in-memory implementation for tests. Concrete
// database adapters (e.g. SQLite) live in sub-packages so their dependencies
// never leak into the domain or the rest of the application.
package store

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/Paul-Y5/lynceus/internal/models"
)

// Event is a persisted notification: what was delivered, from where, and when.
// ID is assigned by the repository on Save.
type Event struct {
	ID        int64
	Timestamp time.Time
	Title     string
	Source    string
	Message   string
	Kind      string
	Subject   string
	EventAt   time.Time // when the announced event happens
}

// EventFromNotification builds an Event from a bus notification observed at ts.
func EventFromNotification(n models.Notification, ts time.Time) Event {
	return Event{
		Timestamp: ts,
		Title:     n.Title,
		Source:    n.Source,
		Message:   n.Message,
		Kind:      n.Kind,
		Subject:   n.Subject,
		EventAt:   n.EventAt,
	}
}

// Repository is the port for persisting and reading back events.
type Repository interface {
	// Save persists e and returns its assigned ID.
	Save(ctx context.Context, e Event) (int64, error)
	// Recent returns up to limit events, newest first.
	Recent(ctx context.Context, limit int) ([]Event, error)
	// Alerted reports whether an event of this kind and subject, happening
	// within the given distance of at, was already saved.
	Alerted(ctx context.Context, kind, subject string, at time.Time, within time.Duration) (bool, error)
	// LastSent returns when the newest event of this kind and subject was sent.
	LastSent(ctx context.Context, kind, subject string) (sent time.Time, found bool, err error)
	// Close releases any underlying resources.
	Close() error
}

// Memory is an in-memory Repository for tests. It is safe for concurrent use.
type Memory struct {
	mu     sync.Mutex
	nextID int64
	events []Event
}

// NewMemory returns an empty in-memory repository.
func NewMemory() *Memory { return &Memory{} }

// Save implements Repository.
func (m *Memory) Save(_ context.Context, e Event) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	e.ID = m.nextID
	m.events = append(m.events, e)
	return e.ID, nil
}

// Recent implements Repository, returning newest events first.
func (m *Memory) Recent(_ context.Context, limit int) ([]Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]Event, len(m.events))
	copy(out, m.events)
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].Timestamp.After(out[j].Timestamp)
		}
		return out[i].ID > out[j].ID
	})
	if limit >= 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

// Alerted implements Repository.
func (m *Memory) Alerted(_ context.Context, kind, subject string, at time.Time, within time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.events {
		if e.Kind == kind && e.Subject == subject && e.EventAt.Sub(at).Abs() <= within {
			return true, nil
		}
	}
	return false, nil
}

// LastSent implements Repository.
func (m *Memory) LastSent(_ context.Context, kind, subject string) (sent time.Time, found bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.events {
		if e.Kind == kind && e.Subject == subject && (!found || e.Timestamp.After(sent)) {
			sent, found = e.Timestamp, true
		}
	}
	return sent, found, nil
}

// Close implements Repository (no-op for the in-memory store).
func (m *Memory) Close() error { return nil }

// Compile-time assertion that Memory satisfies the port.
var _ Repository = (*Memory)(nil)
