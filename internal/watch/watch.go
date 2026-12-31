// Package watch keeps the picture of the sky up to date and publishes the
// alerts that are due.
package watch

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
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
	// RetryAsteroids respects the few requests that NASA's shared key allows.
	RetryAsteroids = time.Hour
	// StaleAfter is how long the last night report, or the last forecast, is
	// trusted without a new one.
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
	config   Config
	state    rules.State
	nightAt  time.Time // when state.Night was calculated
	cloudsAt time.Time // when its forecast was made
	fatal    error     // makes Run stop

	night, clouds, iss, planets, asteroids, history source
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
		clouds:    source{name: "cloud forecast"},
		iss:       source{name: "ISS passes"},
		planets:   source{name: "planets"},
		asteroids: source{name: "asteroids"},
		history:   source{name: "history"},
	}
}

// Run looks at the sky every minute until ctx ends. It returns an error only
// when going on is useless.
func (w *Watcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(TickEvery)
	defer ticker.Stop()
	for ctx.Err() == nil {
		w.Tick(ctx)
		if w.fatal != nil {
			return w.fatal
		}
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
		complete := report.Clouds.Available() && report.ISS.Available()
		w.note(&w.clouds, report.Clouds.Available(), report.Clouds.Reason)
		w.note(&w.iss, report.ISS.Available(), report.ISS.Reason)
		if report.Clouds.Available() {
			w.cloudsAt = now
		}
		w.state.Night, w.nightAt = keepKnown(report, w.state.Night), now
		if report.Horizon.Available() && slices.ContainsFunc(w.state.Planets, withoutHills) {
			w.planets.next = now // their best nights can change
		}
		if !complete && !w.config.Options.Offline {
			return RetryIncomplete, nil
		}
		return RefreshNight, nil
	})
	if now.Sub(w.nightAt) > StaleAfter {
		w.state.Night = nil
	}
	if w.state.Night != nil && now.Sub(w.cloudsAt) > StaleAfter {
		w.state.Night = withoutForecast(w.state.Night)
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
				return RetryAsteroids, err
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
	if errors.Is(err, nightsky.ErrArguments) {
		w.fatal = err
		return
	}
	w.report(s, err)
	if err != nil {
		if wait == 0 {
			wait = RetryAfterFailure
		}
	}
	s.next = now.Add(wait)
}

// report logs when s starts or stops failing, and nothing in between.
func (w *Watcher) report(s *source, err error) {
	if err != nil && !s.failing {
		w.config.Log.Printf("%s: %v (will keep trying)", s.name, err)
	} else if err == nil && s.failing {
		w.config.Log.Printf("%s: working again", s.name)
	}
	s.failing = err != nil
}

// note reports a service that nightsky could not use. Offline, that is expected.
func (w *Watcher) note(s *source, available bool, reason *string) {
	var err error
	if !available && !w.config.Options.Offline {
		err = errors.New("unavailable")
		if reason != nil {
			err = errors.New(*reason)
		}
	}
	w.report(s, err)
}

func withoutHills(r *nightsky.PlanetsReport) bool { return !r.Horizon.Available() }

// samePlace is how many degrees an estimated location can move and still
// share a forecast.
const samePlace = 0.5

// keepKnown fills what is missing in a report from the previous one, if it is
// about the same night and place: a service that stops answering does not make
// its last answer wrong.
func keepKnown(report, previous *nightsky.NightReport) *nightsky.NightReport {
	if previous == nil || previous.NightOf != report.NightOf ||
		math.Abs(previous.Location.Latitude-report.Location.Latitude) > samePlace ||
		math.Abs(previous.Location.Longitude-report.Location.Longitude) > samePlace {
		return report
	}
	merged := *report
	if !report.Clouds.Available() && previous.Clouds.Available() {
		merged.Clouds, merged.Verdict = previous.Clouds, previous.Verdict
	}
	if !report.ISS.Available() && previous.ISS.Available() {
		merged.ISS = previous.ISS
	}
	return &merged
}

// withoutForecast drops a forecast that is too old to trust. A night without
// full darkness stays poor whatever the clouds.
func withoutForecast(report *nightsky.NightReport) *nightsky.NightReport {
	if !report.Clouds.Available() {
		return report
	}
	expired, reason := *report, "the last forecast is too old"
	expired.Clouds = nightsky.Clouds{Status: "unavailable", Reason: &reason}
	if len(report.Darkness) > 0 {
		expired.Verdict = nightsky.Verdict{Value: "unknown", Reasons: []string{"Clouds are unknown: " + reason + "."}}
	}
	return &expired
}
