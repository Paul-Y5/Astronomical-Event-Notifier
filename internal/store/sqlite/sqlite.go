// Package sqlite implements the store.Repository port on top of SQLite using
// the pure-Go modernc.org/sqlite driver (no cgo), so the binary still
// cross-compiles to the Raspberry Pi (linux/arm64). This is the only package
// that imports the SQLite driver — the dependency is isolated here.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"github.com/Paul-Y5/lynceus/internal/store"
)

// Store is a SQLite-backed store.Repository.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS events (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    ts       DATETIME NOT NULL,
    title    TEXT NOT NULL,
    source   TEXT NOT NULL,
    message  TEXT NOT NULL,
    kind     TEXT NOT NULL,
    subject  TEXT NOT NULL,
    event_at INTEGER NOT NULL -- Unix seconds
);
CREATE INDEX IF NOT EXISTS idx_events_alert ON events(kind, subject, event_at);
CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts DESC);
`

// Open opens (or creates) the SQLite database at path, applies the schema, and
// enables WAL for safer concurrent reads/writes. Use ":memory:" for tests.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	// A single open connection keeps an in-memory DB alive and avoids
	// write contention; SQLite serializes writers anyway.
	db.SetMaxOpenConns(1)

	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply %q: %w", pragma, err)
		}
	}

	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Save implements store.Repository.
func (s *Store) Save(ctx context.Context, e store.Event) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO events (ts, title, source, message, kind, subject, event_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.Timestamp.UTC(), e.Title, e.Source, e.Message, e.Kind, e.Subject, e.EventAt.Unix())
	if err != nil {
		return 0, fmt.Errorf("insert event: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}
	return id, nil
}

// Recent implements store.Repository, returning up to limit events newest-first.
func (s *Store) Recent(ctx context.Context, limit int) ([]store.Event, error) {
	if limit < 0 {
		limit = -1 // SQLite treats LIMIT -1 as "no limit"
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, ts, title, source, message, kind, subject, event_at FROM events ORDER BY ts DESC, id DESC LIMIT ?`,
		limit)
	if err != nil {
		return nil, fmt.Errorf("query recent: %w", err)
	}
	defer rows.Close()

	var out []store.Event
	for rows.Next() {
		var e store.Event
		var eventAt int64
		if err := rows.Scan(&e.ID, &e.Timestamp, &e.Title, &e.Source, &e.Message, &e.Kind, &e.Subject, &eventAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		e.EventAt = time.Unix(eventAt, 0).UTC()
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	return out, nil
}

// Alerted implements store.Repository.
func (s *Store) Alerted(ctx context.Context, kind, subject string, at time.Time, within time.Duration) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM events WHERE kind = ? AND subject = ? AND event_at BETWEEN ? AND ?)`,
		kind, subject, at.Add(-within).Unix(), at.Add(within).Unix()).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("query alert: %w", err)
	}
	return found, nil
}

// LastSent implements store.Repository.
func (s *Store) LastSent(ctx context.Context, kind, subject string) (sent time.Time, found bool, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT ts FROM events WHERE kind = ? AND subject = ? ORDER BY ts DESC LIMIT 1`,
		kind, subject).Scan(&sent)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("query last alert: %w", err)
	}
	return sent, true, nil
}

// Close implements store.Repository.
func (s *Store) Close() error { return s.db.Close() }

// Compile-time assertion that Store satisfies the port.
var _ store.Repository = (*Store)(nil)
