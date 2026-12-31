# CLAUDE.md

Guidance for Claude Code when working in this repository.

## Commands

```bash
go build ./cmd/lynceus                      # build
go test ./...                               # all Go tests
go test ./internal/rules -run TestISS       # one test
go vet ./... && gofmt -l .                  # must print nothing

uv run --directory nightsky pytest -q       # all Python tests
uv run --directory nightsky ruff check
uv run --directory nightsky ruff format

# run without installing nightsky
LYNCEUS_NIGHTSKY=$PWD/nightsky/.venv/bin/nightsky go run ./cmd/lynceus tonight
```

`mise.toml` sets the Go version.

## Architecture

Two programs. `lynceus` (Go) owns commands, schedule, alert rules, history and delivery. `nightsky`
(Python) does every astronomical calculation and prints JSON. The reasons are in `docs/decisions/`.

**Flow of `watch`:** `watch.Watcher.Tick` refreshes each source when due → `rules.Due` returns the
alerts due now → they go through `bus` → `watch.Dispatcher` checks the history, sends and records.
Alerts are published at every tick until recorded, so the dispatcher must stay idempotent.

| Path | Role |
|---|---|
| `cmd/lynceus` | Flags and wiring only |
| `internal/nightsky` | Runs the Python program; Go types of the contract |
| `internal/rules` | Pure functions: which alerts are due, and how close two alerts are the same event |
| `internal/watch` | Refresh loop, dispatcher, single-instance lock |
| `internal/neo` | NASA asteroids |
| `internal/render` | Terminal text |
| `internal/store`, `notifier`, `platform/bus`, `platform/clock` | Ports and their implementations |
| `internal/observation`, `detection`, `pipeline` | Camera prototype, not used by any command |
| `nightsky/nightsky` | `night`, `clouds`, `verdict`, `iss`, `planets`, `horizon`, `brightness`, `report` |
| `contract/` | JSON Schemas and samples, tested from both languages |

## Rules

- **Changing the JSON:** update the schema, `report.py`, `internal/nightsky/report.go` and the
  samples together. Raise `schema_version` on both sides if old readers would break.
- **Adding an alert:** add a kind, its rule and its `Tolerance` in `internal/rules`.
- Never add a default location, and never treat missing data as good news.
- Hills limit what can be seen, never how dark the sky is. Say so when they are not considered.
- Never turn the light pollution atlas into a Bortle class: its author asks not to.
- Do time arithmetic in UTC in Python: adding to local times is wrong when clocks change.
- Tests never use the network. Clocks and HTTP are replaced.
