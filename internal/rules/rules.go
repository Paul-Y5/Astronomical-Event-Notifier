// Package rules decides which alerts are due. It only looks at its arguments:
// what was already sent is the dispatcher's concern.
package rules

import (
	"fmt"
	"strings"
	"time"

	"github.com/Paul-Y5/lynceus/internal/artemis"
	"github.com/Paul-Y5/lynceus/internal/models"
	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
	"github.com/Paul-Y5/lynceus/internal/render"
)

// Kinds of alert, besides artemis.Kind.
const (
	Summary       = "summary"
	ISS           = "iss"
	Meteors       = "meteors"
	PlanetWeek    = "planet-week"
	PlanetTonight = "planet-tonight"
	Asteroid      = "asteroid"
)

const (
	beforeSunset  = 2 * time.Hour
	noSunsetHour  = 18
	beforeISS     = 10 * time.Minute
	beforeMeteors = 30 * time.Minute
	beforePlanet  = 7 * 24 * time.Hour
	// maxCloudPercent is the most cloud through which an event is announced.
	maxCloudPercent = 60
	// mergeWithin joins a planet's opposition and best night in one reminder.
	mergeWithin = 3 * 24 * time.Hour
	// twilightView is how long a planet seen only in twilight stays worth a look.
	twilightView = 30 * time.Minute
)

// State is everything known about the sky.
type State struct {
	Night       *nightsky.NightReport // nil when unknown
	Planets     []*nightsky.PlanetsReport
	Asteroids   []neo.Asteroid
	Artemis     *artemis.Mission // nil when not requested
	LastArtemis time.Time
}

// Tolerance is how far apart two alerts of a kind can be and still be about
// the same event. Predictions move slightly as data is refreshed.
func Tolerance(kind string) time.Duration {
	switch kind {
	case ISS:
		return 20 * time.Minute
	case Summary, Meteors:
		return 12 * time.Hour
	case PlanetWeek, PlanetTonight:
		return 3 * 24 * time.Hour
	case Asteroid, artemis.Kind:
		return 24 * time.Hour
	default:
		return 0
	}
}

// Due returns the alerts that are due at now, including late ones that are
// still useful.
func Due(now time.Time, s State) []models.Notification {
	var due []models.Notification
	if s.Night != nil {
		due = append(due, summary(now, s.Night)...)
		due = append(due, passes(now, s.Night)...)
		due = append(due, meteors(now, s.Night)...)
	}
	for _, report := range s.Planets {
		for _, planet := range report.Planets {
			for _, e := range planetEvents(planet, report.Location.Zone()) {
				due = append(due, planetAlerts(now, s.Night, e)...)
			}
		}
	}
	for _, a := range neo.Near(s.Asteroids) {
		if a.At.After(now) {
			due = append(due, asteroid(a, zoneOf(s)))
		}
	}
	if s.Artemis != nil {
		if n, ok := artemis.Reminder(*s.Artemis, s.LastArtemis, now); ok {
			due = append(due, n)
		}
	}
	return due
}

func summary(now time.Time, r *nightsky.NightReport) []models.Notification {
	best := r.Verdict.BestPeriod
	if (r.Verdict.Value != "good" && r.Verdict.Value != "fair") || best == nil {
		return nil
	}
	if now.Before(evening(r)) || !now.Before(best.End) {
		return nil
	}
	return []models.Notification{{
		Title:   fmt.Sprintf("Tonight looks %s", r.Verdict.Value),
		Source:  "Lynceus; weather data by Open-Meteo.com",
		Message: fmt.Sprintf("Best %s–%s. %s", clock(best.Start, r), clock(best.End, r), strings.Join(r.Verdict.Reasons, " ")),
		Kind:    Summary,
		Subject: "tonight",
		EventAt: r.Night.Start,
		EndsAt:  best.End,
	}}
}

func passes(now time.Time, r *nightsky.NightReport) []models.Notification {
	var due []models.Notification
	for _, p := range r.ISS.Passes {
		note, clear := clouds(r, p.Start)
		if !clear || now.Before(p.Start.Add(-beforeISS)) || !now.Before(p.End) {
			continue
		}
		due = append(due, models.Notification{
			Title:   "The ISS is about to pass",
			Source:  "Orbital data from CelesTrak",
			Message: fmt.Sprintf("%s at %s.%s", render.Pass(p), clock(p.Start, r), note),
			Kind:    ISS,
			Subject: "ISS",
			EventAt: p.Start,
			EndsAt:  p.End,
		})
	}
	return due
}

func meteors(now time.Time, r *nightsky.NightReport) []models.Notification {
	var due []models.Notification
	ends := darkUntil(r)
	for _, s := range r.Showers {
		note, clear := clouds(r, s.BestTime)
		if !clear || !r.Night.Contains(s.Peak) || now.Before(s.BestTime.Add(-beforeMeteors)) || !now.Before(ends) {
			continue
		}
		due = append(due, models.Notification{
			Title:  fmt.Sprintf("%s peak tonight", s.Name),
			Source: "International Meteor Organization calendar",
			Message: fmt.Sprintf("Highest at %s (%d°), up to %d/hour in ideal conditions.%s",
				clock(s.BestTime, r), s.Altitude, s.ZHR, note),
			Kind:    Meteors,
			Subject: s.Name,
			EventAt: s.BestTime,
			EndsAt:  ends,
		})
	}
	return due
}

// planetEvent is an opposition, a best night, or both when they are close.
type planetEvent struct {
	name    string
	at      time.Time
	hasBest bool // at is a moment when the planet can be seen
	text    string
}

func planetEvents(p nightsky.Planet, zone *time.Location) []planetEvent {
	var opposition, best *planetEvent
	if p.Opposition != nil {
		opposition = &planetEvent{name: p.Name, at: *p.Opposition,
			text: fmt.Sprintf("%s is at opposition on %s.", p.Name, p.Opposition.In(zone).Format("2 Jan"))}
	}
	if p.Best != nil {
		best = &planetEvent{name: p.Name, at: p.Best.At, hasBest: true,
			text: fmt.Sprintf("Best seen this year on %s, %d° high to the %s (%s).",
				p.Best.At.In(zone).Format("2 Jan 15:04"), p.Best.Altitude, p.Best.Direction, p.Instrument)}
	}
	switch {
	case opposition == nil && best == nil:
		return nil
	case best == nil:
		return []planetEvent{*opposition}
	case opposition == nil:
		best.text = p.Name + ": " + strings.ToLower(best.text[:1]) + best.text[1:]
		return []planetEvent{*best}
	case best.at.Sub(opposition.at).Abs() <= mergeWithin:
		best.text = opposition.text + " " + best.text
		return []planetEvent{*best}
	default:
		best.text = p.Name + ": " + strings.ToLower(best.text[:1]) + best.text[1:]
		return []planetEvent{*opposition, *best}
	}
}

func planetAlerts(now time.Time, r *nightsky.NightReport, e planetEvent) []models.Notification {
	alert := models.Notification{Source: "Calculated by nightsky", Message: e.text, Subject: e.name, EventAt: e.at}

	if r != nil && r.Night.Contains(e.at) {
		seen, ends := e.at, darkUntil(r)
		switch {
		case !e.hasBest && len(r.Darkness) > 0:
			// The instant of opposition can be in daylight; look at the middle of the night.
			seen = r.Darkness[0].Start.Add(r.Darkness[len(r.Darkness)-1].End.Sub(r.Darkness[0].Start) / 2)
		case e.hasBest && !dark(r, e.at):
			ends = e.at.Add(twilightView)
		}
		note, clear := clouds(r, seen)
		if !clear || now.Before(evening(r)) || !now.Before(ends) {
			return nil
		}
		alert.Kind, alert.EndsAt = PlanetTonight, ends
		alert.Title = fmt.Sprintf("Look for %s tonight", e.name)
		alert.Message += note
		return []models.Notification{alert}
	}

	// Its night is not known yet, so the last day before the event stands for it.
	ends := e.at.Add(-24 * time.Hour)
	if now.Before(e.at.Add(-beforePlanet)) || !now.Before(ends) {
		return nil
	}
	alert.Kind, alert.EndsAt = PlanetWeek, ends
	alert.Title = fmt.Sprintf("%s is coming up", e.name)
	return []models.Notification{alert}
}

func asteroid(a neo.Asteroid, zone *time.Location) models.Notification {
	return models.Notification{
		Title:   "An asteroid passes closer than the Moon",
		Source:  "NASA NeoWs",
		Message: render.Asteroid(a, zone) + ".",
		Kind:    Asteroid,
		Subject: a.Name,
		EventAt: a.At,
		EndsAt:  a.At,
	}
}

// evening is when the alerts about tonight go out.
func evening(r *nightsky.NightReport) time.Time {
	if r.Sun.Sets != nil {
		return r.Sun.Sets.Add(-beforeSunset)
	}
	start := r.Night.Start.In(r.Location.Zone())
	return time.Date(start.Year(), start.Month(), start.Day(), noSunsetHour, 0, 0, 0, start.Location())
}

// darkUntil is when full darkness ends for good, or the night if it never comes.
func darkUntil(r *nightsky.NightReport) time.Time {
	if len(r.Darkness) == 0 {
		return r.Night.End
	}
	return r.Darkness[len(r.Darkness)-1].End
}

func dark(r *nightsky.NightReport, t time.Time) bool {
	for _, d := range r.Darkness {
		if d.Contains(t) {
			return true
		}
	}
	return false
}

// clouds reports whether the sky may be clear enough at t, and what to add to
// the message when that is not known.
func clouds(r *nightsky.NightReport, t time.Time) (note string, clear bool) {
	percent, known := r.CloudsAt(t)
	if !known {
		return " Clouds are unknown.", true
	}
	return "", percent <= maxCloudPercent
}

func clock(t time.Time, r *nightsky.NightReport) string {
	return t.In(r.Location.Zone()).Round(time.Minute).Format("15:04")
}

func zoneOf(s State) *time.Location {
	if s.Night != nil {
		return s.Night.Location.Zone()
	}
	return time.Local
}
