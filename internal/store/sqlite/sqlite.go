// Package sqlite implements the store.Repository port on top of SQLite using
// the pure-Go modernc.org/sqlite driver (no cgo), so the binary still
// cross-compiles to the Raspberry Pi (linux/arm64). This is the only package
// that imports the SQLite driver — the dependency is isolated here.
package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver

	"github.com/paulo5/astro-notifier/internal/store"
)

// Store is a SQLite-backed store.Repository.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS events (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    ts      DATETIME NOT NULL,
    title   TEXT NOT NULL,
    source  TEXT NOT NULL,
    message TEXT NOT NULL
);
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
		`INSERT INTO events (ts, title, source, message) VALUES (?, ?, ?, ?)`,
		e.Timestamp.UTC(), e.Title, e.Source, e.Message)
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
		`SELECT id, ts, title, source, message FROM events ORDER BY ts DESC, id DESC LIMIT ?`,
		limit)
	if err != nil {
		return nil, fmt.Errorf("query recent: %w", err)
	}
	defer rows.Close()

	var out []store.Event
	for rows.Next() {
		var e store.Event
		if err := rows.Scan(&e.ID, &e.Timestamp, &e.Title, &e.Source, &e.Message); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	return out, nil
}

// Close implements store.Repository.
func (s *Store) Close() error { return s.db.Close() }

// Compile-time assertion that Store satisfies the port.
var _ store.Repository = (*Store)(nil)
