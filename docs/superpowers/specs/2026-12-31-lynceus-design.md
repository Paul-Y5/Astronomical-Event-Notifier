# Lynceus: design

Date: 2026-12-31. Status: approved on 2026-12-31. Covers phase 1; phase 2 is only outlined.

Items marked **(call)** were chosen by the author of this document, not by the project owner.

## Intent

Merge the best of Astronomical-Event-Notifier (Go) and nightsky (Python) into one tool, renamed
**Lynceus**. It answers one question and does one job:

1. Is it worth going out tonight to observe or photograph the sky?
2. Warn me before something worth seeing happens.

It is also a portfolio project. It should show that each language and library was chosen for the
problem, with the costs written down.

The name comes from the Accademia dei Lincei, whose member Galileo signed as "Linceo", and from the
sharp-sighted Argonaut.

## Goals

- `lynceus tonight`: a verdict with its reasons, and the night's events.
- `lynceus watch`: runs continuously and alerts only when something matters.
- `lynceus planets`: each planet's opposition and its best night of the year at the current location,
  with reminders in `watch`.
- `lynceus history`: past alerts.
- nightsky stays importable from Python, so ZE can use it later.

## Non-goals for phase 1

- A real camera, and any Rust code.
- The ZE integration itself.
- Mobile or email alerts, a web interface, a configuration file.

## Anti-goals

- Alerts that repeat, or that only restate data.
- A confident verdict when the cloud forecast is missing.
- A silent default location.
- A language present only for show. Until phase 2 exists, the README lists Rust as planned.

## Approaches considered

| Approach | For | Against |
|---|---|---|
| All Python | One toolchain, least work, direct ZE import | Discards tested Go code |
| All Go | One binary | Rewrites calculations already checked against US Naval Observatory data |
| **Go service, Python calculations, Rust camera later (chosen)** | Each language does what it is good at; reuses both codebases | Two toolchains now, three later, and a contract to maintain |

All Python is the simpler choice for a purely personal tool. The owner chose the third because the
project is also for a portfolio.

## Architecture

```
lynceus (Go)                          nightsky (Python)
  commands, schedule, alert rules  →    Sun, Moon, darkness, meteors
  asteroids, Artemis reminder      ←    ISS passes, planets, clouds, verdict
  history, delivery               JSON
        ↑ JSON lines, phase 2
  camera detector (Rust)
```

| Part | Written here or library | Why |
|---|---|---|
| Positions and orbits | Skyfield, sgp4 | Errors are hard to notice; the libraries are well tested |
| Storage, HTTP, notifications | SQLite driver, standard library, `notify-send` | Generic |
| Verdict, ISS visibility rule, alert rules | Written here | This is what the project is about |

Go starts `nightsky --json` as a process for each calculation. There is no server: a calculation
takes about 0.3 s and is needed about once an hour. **(call)**

### Layout

```
cmd/lynceus/        entry point
internal/           Go packages
nightsky/           Python package, its tests and pyproject.toml
contract/           JSON Schema and sample reports
docs/decisions/     decision records
```

The Go module becomes `github.com/Paul-Y5/lynceus`, which matches the remote. The current path,
`github.com/paulo5/astro-notifier`, does not.

## What happens to each existing part

| Part | Decision |
|---|---|
| nightsky: Sun, Moon, darkness, meteors, location | Keep |
| Go: `weather.go`, `meteor.go`, `config/location.go`, Porto default | Remove; nightsky does it |
| Go: `iss.go` | Remove; replaced by real pass predictions in nightsky |
| Go: asteroids (`astronomy.go`) | Keep. Fix the sort: distances are compared as text, so the "closest 3" can be wrong |
| Go: bus, clock, notifier, SQLite store | Keep and extend |
| Go: scheduler | Rewrite around alerts |
| Go: Artemis | Keep the reminder, off by default. Remove telemetry and blog code: Artemis II has ended |
| Go: `observation`, `detection`, `pipeline` | Keep with their tests, not connected to any command, as the reference for phase 2 **(call)** |

## nightsky

`compute_night` stays offline and unchanged. New modules add the rest.

### Clouds

- Source: Open-Meteo hourly `cloud_cover`. No key; free for non-commercial use; needs attribution.
- Coordinates are rounded to two decimals before being sent. **(call)**
- Each moment uses the nearest hourly value.
- On failure, or for a date outside the forecast, clouds are `unavailable`, with the reason.

### Verdict

A moment is **usable** when the sky is fully dark, clouds are at most 30%, and the Moon is below the
horizon or at most 25% lit. The verdict uses the longest continuous usable period. **(call: all
thresholds; they are named constants)**

| Verdict | Rule |
|---|---|
| `good` | At least 2 hours |
| `fair` | At least 1 hour, or at least 2 hours if clouds up to 60% are accepted |
| `poor` | Anything less |
| `unknown` | No cloud forecast for the night |

A night without full darkness is `poor` even without a forecast. Every verdict carries its best
period, if any, and the reasons.

### ISS

- Orbital elements come from CelesTrak and are cached in `$XDG_CACHE_HOME/lynceus`, refreshed after
  24 hours.
- They are used only within 7 days of their epoch. Otherwise passes are `unavailable`, never guessed.
- A pass is visible while the station is above 10° and in sunlight and the Sun is below -6°. It
  is listed if it reaches 20° during that time.
- Each pass has start, highest point, end, altitude and compass directions.

### Planets

Computed offline for a calendar year, Mercury to Neptune.

- **Opposition:** the exact time, for Mars to Neptune. Mercury and Venus never reach it, because
  they orbit inside Earth's orbit. Mars does so about every 26 months, so some years have none.
- **Best night, Mars to Neptune:** the night when the planet is closest to Earth, among those when it
  reaches 30° in full darkness. If it never does, the night when it gets highest. **(call)**
- **Best night, Mercury and Venus:** when they are highest with the Sun at least 6° below the
  horizon. They stay near the Sun, so full darkness would exclude good dates. **(call)**
- Each result has the time, altitude, compass direction, magnitude, and whether it needs the naked
  eye, binoculars (Uranus) or a telescope (Neptune).
- "Best" means best within that calendar year. For Venus it can fall on 1 January or 31 December
  when the good period crosses the new year.

A throwaway calculation for Porto in 2027 took 3.4 s for all seven planets and gave, for example,
Jupiter's opposition on 11 February and Saturn's on 18 October.

### Location

`--lat`, `--lon` and `--timezone` together, or an estimate from the IP address through ipinfo.io. If
that fails, the command stops with an error. `--offline` makes no network request: it needs the
coordinates, uses cached ISS elements, and reports clouds as unavailable.

## Contract

`nightsky --json` prints one object to standard output; diagnostics go to standard error.

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-31T15:00:00+00:00",
  "night_of": "2026-12-31",
  "night": {"start": "…", "end": "…"},
  "location": {"latitude": 41.15, "longitude": -8.63, "timezone": "Europe/Lisbon",
               "name": null, "approximate": false},
  "sun": {"sets": "…", "rises": "…"},
  "darkness": [{"start": "…", "end": "…"}],
  "moon": {"phase": "last quarter", "illumination": 38, "rises": "…", "sets": null},
  "moonless": [{"start": "…", "end": "…"}],
  "clouds": {"status": "ok", "reason": null, "hourly": [{"at": "…", "percent": 20}]},
  "verdict": {"value": "good", "best_period": {"start": "…", "end": "…"}, "reasons": ["…"]},
  "iss": {"status": "ok", "reason": null, "passes": []},
  "showers": []
}
```

- `nightsky --planets YEAR --json` prints a second kind of report, with its own schema: `year`,
  `location`, and for each planet `opposition` and `best`, either of which can be null (`best` when
  the planet never rises in a dark enough sky). `watch` requests it once a day,
  and in December also for the next year, so January reminders are not missed.
- `night` runs from one solar noon to the next, so every event belongs to exactly one night. A best
  time of 00:50 on 11 February belongs to the night of the 10th, and its reminder goes out that evening.
- Times are ISO 8601 with an offset.
- Exit code 0 means a report. Any other means failure, with the message on standard error.
- Go rejects an unknown `schema_version` and stops waiting after 60 seconds.
- Go finds the program through `LYNCEUS_NIGHTSKY`, then `PATH`. If it is missing, the error says how
  to install it.
- The schema and samples in `contract/` are tested from both languages, so a change on one side
  breaks the build.

## Commands

```
$ lynceus tonight
Porto (approximate location), night of 31 Dec
GOOD: 4h20 of dark, moonless, mostly clear sky, 19:00–23:20
  Full darkness 18:55–06:21
  Moon 38% lit, rises 02:13
  Clouds 10–25% until 23:00, then 70%
Events
  18:12  ISS, 4 min, up to 54°, SW → NE
  06:15  Quadrantids highest (58°); peak on 4 Jan
Weather data by Open-Meteo.com
```

```
$ lynceus planets --year 2027
Porto (approximate location), 2027
  Jupiter  opposition 11 Feb   best 11 Feb 00:50, 64° high, naked eye
  Venus    no opposition       best 1 Jan 07:20, 27° high, naked eye
```

`planets` lists all seven and defaults to the current year.

The `tonight` values above are illustrative. `tonight` also takes `--date`. Asteroids appear only when an
alert rule below applies. All output is in English, like the existing code. **(call)**

## Alerts

`watch` recalculates every hour, checks asteroids every 12 hours, and looks for due alerts every
minute. **(call: rules and times)**

| Alert | When | Condition |
|---|---|---|
| Tonight's summary | 2 h before sunset, or 18:00 if there is no sunset | Verdict `good` or `fair` |
| ISS pass | 10 min before | Clouds at most 60%, or unknown |
| Meteor shower | 30 min before its best time | The peak falls in this night; clouds as above |
| Planet opposition | 7 days before, and 2 h before sunset on the day | Always for the first; clouds as above for the second |
| Planet's best night | Same as opposition | Same; merged with the opposition when they are at most 3 days apart |
| Asteroid | Once | Passes within one lunar distance; says it is not visible to the naked eye |
| Artemis reminder | Existing monthly or weekly rhythm | Only with `--artemis` |

- An alert is identified by kind, subject and event time. ISS times move slightly with new orbital
  data, so passes within 20 minutes of each other count as the same one. For planets the margin is
  3 days, because a small change of location can move the best night.
- Order: check history, send, record. A crash can therefore repeat one alert but not lose it. An
  alert dropped by the full bus was not recorded, so the next check publishes it again.
- After sleep or a restart, a late alert is sent only if its event has not ended.
- Delivery is the terminal plus `notify-send` where it exists. If one works, the alert is sent.
- A lock file prevents two `watch` processes from duplicating alerts.
- History lives in `$XDG_DATA_HOME/lynceus/lynceus.db`. The old `astro-events.db` is not imported.

## Failures

| Failure | Result |
|---|---|
| No forecast | Verdict `unknown`; the rest is shown |
| No ISS data | Says so; the rest is shown |
| No asteroid data | `tonight` says so; `watch` retries at the next check |
| nightsky fails in `watch` | Uses the last report for up to 6 hours, logs it once, keeps trying |
| nightsky fails in `tonight` | Error and non-zero exit |
| Database unavailable | `watch` stops: without history it would repeat alerts |

`NASA_API_KEY` is optional; without it the shared `DEMO_KEY` is used.

## Tests

- Test first. No test uses the network; clocks and HTTP are replaced.
- nightsky's 38 tests must still pass after the move.
- Verdict: each threshold, a missing forecast, no full darkness.
- ISS: a fixed set of orbital elements with passes checked against an independent source; the
  station entering shadow mid-pass; elements that are too old.
- Planets: oppositions against published dates; a year without a Mars opposition; Mercury and Venus
  without one; a high latitude where a planet never reaches 30°; a southern location.
- Alerts: restart, shifted ISS time, late wake-up, failed delivery, dropped message.
- Asteroids: a case where text order and numeric order differ.
- GitHub Actions runs Go, Python and contract checks.

## For the portfolio

- `docs/decisions/`: why Go for the service; why Python for the calculations; why a process and JSON
  instead of a server; why libraries for orbits; why Rust is planned for the camera. Each one
  includes the costs and what would change the decision.
- Measurements, not claims: calculation time, and `watch` memory over an hour.
- README: the question it answers, a real capture, the diagram, how to install, links to the
  decisions, what is planned. `CLAUDE.md` is also updated; it still says there are no dependencies.

## Migration

1. New branch from `feature/observation-pipeline`, which has all the current Go work. Its last two
   commits have not been pushed.
2. Copy nightsky in without `.venv` and caches; run its tests there. It has no git history to keep.
3. Remove the original folder only after it is committed here and the owner confirms.
4. Renaming the GitHub repository and the local folder, and pushing, each need the owner's approval.

## Phase 2, outline only

A Rust program reads a real camera and prints one JSON line per detection. Go starts it when
nightsky says the sky is dark, and handles its detections like any other alert. It gets its own
design once there is a camera and real footage.

## Left to the builder

Internal package names, the lock mechanism, table layout, exact wording, and the Python test sources
for ISS passes.
