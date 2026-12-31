// Package watch keeps the picture of the sky up to date and publishes the
// alerts that are due.
package watch

import (
	"context"
	"log"
	"time"

	"github.com/Paul-Y5/lynceus/internal/artemis"
	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
	"github.com/Paul-Y5/lynceus/internal/platform/bus"
	"github.com/Paul-Y5/lynceus/internal/platform/clock"
	"github.com/Paul-Y5/lynceus/internal/rules"
	"github.com/Paul-Y5/lynceus/internal/store"
)

const (
	TickEvery         = time.Minute
	RefreshNight      = time.Hour
	RefreshPlanets    = 24 * time.Hour
	RefreshAsteroids  = 12 * time.Hour
	RetryAfterFailure = 5 * time.Minute
	// RetryIncomplete applies when nightsky works but a service it uses does not.
	RetryIncomplete = 15 * time.Minute
	// StaleAfter is how long the last night report is trusted without a new one.
	StaleAfter = 6 * time.Hour
)

// Sky calculates what happens in the sky.
type Sky interface {
	Night(context.Context, nightsky.Options) (*nightsky.NightReport, error)
	Planets(context.Context, nightsky.Options, int) (*nightsky.PlanetsReport, error)
}

// Asteroids lists close approaches.
type Asteroids interface {
	Approaches(context.Context, time.Time) ([]neo.Asteroid, error)
}

// Config is what a Watcher needs.
type Config struct {
	Sky       Sky
	Asteroids Asteroids // nil to leave them out
	Repo      store.Repository
	Bus       bus.Bus
	Clock     clock.Clock
	Options   nightsky.Options
	Artemis   *artemis.Mission // nil to leave the reminder out
	Log       *log.Logger
}

// Watcher refreshes each source at its own pace.
type Watcher struct {
	config  Config
	state   rules.State
	nightAt time.Time // when state.Night was calculated

	night, planets, asteroids, history source
}

// source is something that is refreshed and can fail for a while.
type source struct {
	name    string
	next    time.Time
	failing bool
}

// New returns a Watcher that has not looked at the sky yet.
func New(c Config) *Watcher {
	return &Watcher{
		config:    c,
		state:     rules.State{Artemis: c.Artemis},
		night:     source{name: "tonight's sky"},
		planets:   source{name: "planets"},
		asteroids: source{name: "asteroids"},
		history:   source{name: "history"},
	}
}

// Run looks at the sky every minute until ctx ends.
func (w *Watcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(TickEvery)
	defer ticker.Stop()
	for ctx.Err() == nil {
		w.Tick(ctx)
		select {
		case <-ticker.C:
		case <-ctx.Done():
		}
	}
	return nil
}

// Tick refreshes what is due and publishes the alerts that follow. An alert is
// published at every tick until it is recorded as sent, so one dropped by a
// full bus is not lost.
func (w *Watcher) Tick(ctx context.Context) {
	now := w.config.Clock.Now()

	w.refresh(ctx, &w.night, now, func() (time.Duration, error) {
		report, err := w.config.Sky.Night(ctx, w.config.Options)
		if err != nil {
			return 0, err
		}
		w.state.Night, w.nightAt = report, now
		if !w.config.Options.Offline && (!report.Clouds.Available() || !report.ISS.Available()) {
			return RetryIncomplete, nil
		}
		return RefreshNight, nil
	})
	if now.Sub(w.nightAt) > StaleAfter {
		w.state.Night = nil
	}

	w.refresh(ctx, &w.planets, now, func() (time.Duration, error) {
		years := []int{now.Year()}
		if now.Month() == time.December {
			years = append(years, now.Year()+1) // reminders for early January
		}
		var reports []*nightsky.PlanetsReport
		for _, year := range years {
			report, err := w.config.Sky.Planets(ctx, w.config.Options, year)
			if err != nil {
				return 0, err
			}
			reports = append(reports, report)
		}
		w.state.Planets = reports
		return RefreshPlanets, nil
	})

	if w.config.Asteroids != nil {
		w.refresh(ctx, &w.asteroids, now, func() (time.Duration, error) {
			found, err := w.config.Asteroids.Approaches(ctx, now)
			if err != nil {
				return RefreshAsteroids, err
			}
			w.state.Asteroids = found
			return RefreshAsteroids, nil
		})
	}

	if w.config.Artemis != nil {
		w.refresh(ctx, &w.history, now, func() (time.Duration, error) {
			last, _, err := w.config.Repo.LastSent(ctx, artemis.Kind, w.config.Artemis.Name)
			w.state.LastArtemis = last
			return 0, err
		})
	}

	if ctx.Err() != nil {
		return
	}
	for _, alert := range rules.Due(now, w.state) {
		w.config.Bus.Publish(ctx, alert)
	}
}

// refresh calls fetch when s is due. fetch returns how long its result lasts;
// after an error, zero means RetryAfterFailure. A lasting failure is logged once.
func (w *Watcher) refresh(ctx context.Context, s *source, now time.Time, fetch func() (time.Duration, error)) {
	if now.Before(s.next) {
		return
	}
	wait, err := fetch()
	if ctx.Err() != nil {
		return // stopping: whatever failed, failed because of that
	}
	if err != nil {
		if !s.failing {
			w.config.Log.Printf("%s: %v (will keep trying)", s.name, err)
		}
		if wait == 0 {
			wait = RetryAfterFailure
		}
	} else if s.failing {
		w.config.Log.Printf("%s: working again", s.name)
	}
	s.failing = err != nil
	s.next = now.Add(wait)
}
