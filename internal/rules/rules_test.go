package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Paul-Y5/lynceus/internal/artemis"
	"github.com/Paul-Y5/lynceus/internal/models"
	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
)

func load(t *testing.T, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "samples", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatal(err)
	}
}

func night(t *testing.T) *nightsky.NightReport {
	t.Helper()
	report := &nightsky.NightReport{}
	load(t, "night.json", report)
	return report
}

func planets(t *testing.T) []*nightsky.PlanetsReport {
	t.Helper()
	report := &nightsky.PlanetsReport{}
	load(t, "planets.json", report)
	return []*nightsky.PlanetsReport{report}
}

// moved shifts a whole night by some days.
func moved(r *nightsky.NightReport, days int) *nightsky.NightReport {
	shift := func(t *time.Time) { *t = t.AddDate(0, 0, days) }
	for _, t := range []*time.Time{&r.Night.Start, &r.Night.End, r.Sun.Sets, r.Sun.Rises, &r.Verdict.BestPeriod.Start, &r.Verdict.BestPeriod.End} {
		shift(t)
	}
	for i := range r.Darkness {
		shift(&r.Darkness[i].Start)
		shift(&r.Darkness[i].End)
	}
	for i := range r.Clouds.Hourly {
		shift(&r.Clouds.Hourly[i].At)
	}
	r.NightOf = r.Night.Start.Format(time.DateOnly)
	r.ISS.Passes, r.Showers = nil, nil
	return r
}

func setClouds(r *nightsky.NightReport, percent int) {
	for i := range r.Clouds.Hourly {
		r.Clouds.Hourly[i].Percent = percent
	}
}

func due(now time.Time, s State, kind string) []models.Notification {
	var found []models.Notification
	for _, n := range Due(now, s) {
		if n.Kind == kind {
			found = append(found, n)
		}
	}
	return found
}

func expect(t *testing.T, name string, got []models.Notification, want int) {
	t.Helper()
	if len(got) != want {
		t.Errorf("%s: %d alerts, want %d: %+v", name, len(got), want, got)
	}
}

func TestSummary(t *testing.T) {
	r := night(t)
	at := r.Sun.Sets.Add(-2 * time.Hour)
	expect(t, "a minute early", due(at.Add(-time.Minute), State{Night: r}, Summary), 0)
	expect(t, "on time", due(at, State{Night: r}, Summary), 1)
	expect(t, "after the best period", due(r.Verdict.BestPeriod.End, State{Night: r}, Summary), 0)

	n := due(at, State{Night: r}, Summary)[0]
	if n.Subject != "tonight" || !n.EventAt.Equal(r.Night.Start) || !n.EndsAt.Equal(r.Verdict.BestPeriod.End) {
		t.Errorf("identity = %+v", n)
	}
	if !strings.Contains(n.Message, "18:55–02:15") {
		t.Errorf("message = %q", n.Message)
	}
	for _, value := range []string{"poor", "unknown"} {
		r.Verdict.Value = value
		expect(t, value, due(at, State{Night: r}, Summary), 0)
	}
}

func TestSummaryWithoutASunset(t *testing.T) {
	r := night(t)
	r.Sun.Sets = nil
	at := time.Date(2026, 12, 31, 18, 0, 0, 0, r.Location.Zone())
	expect(t, "17:59", due(at.Add(-time.Minute), State{Night: r}, Summary), 0)
	expect(t, "18:00", due(at, State{Night: r}, Summary), 1)
}

func TestISS(t *testing.T) {
	r := night(t)
	pass := r.ISS.Passes[0]
	for _, tt := range []struct {
		name string
		now  time.Time
		want int
	}{
		{"11 min before", pass.Start.Add(-11 * time.Minute), 0},
		{"10 min before", pass.Start.Add(-10 * time.Minute), 1},
		{"during", pass.Highest.Add(time.Second), 1},
		{"after", pass.End, 0},
	} {
		expect(t, tt.name, due(tt.now, State{Night: r}, ISS), tt.want)
	}
	at := pass.Start.Add(-10 * time.Minute)
	if n := due(at, State{Night: r}, ISS)[0]; n.Subject != "ISS" || !n.EventAt.Equal(pass.Start) || !n.EndsAt.Equal(pass.End) ||
		!strings.Contains(n.Message, "05:42") || strings.Contains(n.Message, "unknown") {
		t.Errorf("alert = %+v", n)
	}
	setClouds(r, 60)
	expect(t, "60% clouds", due(at, State{Night: r}, ISS), 1)
	setClouds(r, 61)
	expect(t, "61% clouds", due(at, State{Night: r}, ISS), 0)
	r.Clouds.Status = "unavailable"
	got := due(at, State{Night: r}, ISS)
	expect(t, "no forecast", got, 1)
	if !strings.Contains(got[0].Message, "Clouds are unknown") {
		t.Errorf("message = %q", got[0].Message)
	}
}

func TestMeteors(t *testing.T) {
	r := night(t)
	best := r.Showers[0].BestTime
	at := best.Add(-30 * time.Minute)
	expect(t, "peak on another night", due(at, State{Night: r}, Meteors), 0)
	r.Showers[0].Peak = best.Add(-3 * time.Hour)
	expect(t, "31 min before", due(at.Add(-time.Minute), State{Night: r}, Meteors), 0)
	expect(t, "30 min before", due(at, State{Night: r}, Meteors), 1)
	expect(t, "after dark ends", due(r.Darkness[0].End, State{Night: r}, Meteors), 0)
	setClouds(r, 61)
	expect(t, "61% clouds", due(at, State{Night: r}, Meteors), 0)
}

func TestPlanetWeekBefore(t *testing.T) {
	s := State{Planets: planets(t)}
	now := time.Date(2027, 2, 5, 12, 0, 0, 0, time.UTC)
	got := due(now, s, PlanetWeek)
	expect(t, "a week before", got, 1)
	if n := got[0]; n.Subject != "Jupiter" || !strings.Contains(n.Message, "opposition") || !strings.Contains(n.Message, "11 Feb 00:50") {
		t.Errorf("alert = %+v", n)
	}
	expect(t, "8 days before", due(now.AddDate(0, 0, -2), s, PlanetWeek), 0)
}

// The best moment is at 00:50 on the 11th, so the evening that matters is the 10th.
func TestPlanetTonight(t *testing.T) {
	r := moved(night(t), 41)
	if r.NightOf != "2027-02-10" {
		t.Fatal(r.NightOf)
	}
	s := State{Night: r, Planets: planets(t)}
	at := r.Sun.Sets.Add(-2 * time.Hour)
	expect(t, "too early", due(at.Add(-time.Minute), s, PlanetTonight), 0)
	got := due(at, s, PlanetTonight)
	expect(t, "2 h before sunset", got, 1)
	if len(got) == 1 && got[0].Subject != "Jupiter" {
		t.Errorf("alert = %+v", got[0])
	}
	expect(t, "no weekly reminder on the day", due(at, s, PlanetWeek), 0)
	setClouds(r, 61)
	expect(t, "61% clouds", due(at, s, PlanetTonight), 0)

	next := moved(night(t), 42)
	expect(t, "the next evening", due(next.Sun.Sets.Add(-2*time.Hour), State{Night: next, Planets: planets(t)}, PlanetTonight), 0)
}

func only(p nightsky.Planet) []*nightsky.PlanetsReport {
	return []*nightsky.PlanetsReport{{Location: nightsky.Location{Timezone: "Europe/Lisbon"}, Planets: []nightsky.Planet{p}}}
}

func TestDistantOppositionAndBestNightAreSeparate(t *testing.T) {
	opposition := time.Date(2027, 2, 11, 0, 30, 0, 0, time.UTC)
	planet := nightsky.Planet{Name: "Saturn", Opposition: &opposition, Best: &nightsky.Best{At: opposition.AddDate(0, 0, 4)}}
	now := opposition.AddDate(0, 0, -2)
	expect(t, "4 days apart", due(now, State{Planets: only(planet)}, PlanetWeek), 2)
	planet.Best.At = opposition.AddDate(0, 0, 3)
	expect(t, "3 days apart", due(now, State{Planets: only(planet)}, PlanetWeek), 1)
}

// An opposition is an instant that can fall in daylight; the planet is still seen that night.
func TestDaytimeOppositionIsAnnouncedThatEvening(t *testing.T) {
	r := night(t)
	opposition := r.Night.Start.Add(30 * time.Minute)
	s := State{Night: r, Planets: only(nightsky.Planet{Name: "Mars", Opposition: &opposition, Best: &nightsky.Best{At: opposition.AddDate(0, 0, 30)}})}
	expect(t, "evening", due(r.Sun.Sets.Add(-2*time.Hour), s, PlanetTonight), 1)
}

// Venus at dawn is seen after full darkness has ended.
func TestTwilightPlanetIsAnnouncedUntilItsMoment(t *testing.T) {
	r := night(t)
	best := r.Darkness[0].End.Add(time.Hour)
	s := State{Night: r, Planets: only(nightsky.Planet{Name: "Venus", Best: &nightsky.Best{At: best}})}
	expect(t, "just before", due(best.Add(-time.Minute), s, PlanetTonight), 1)
	expect(t, "an hour later", due(best.Add(time.Hour), s, PlanetTonight), 0)
}

func TestAsteroids(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	later := now.Add(3 * time.Hour)
	expect(t, "just beyond the Moon", due(now, State{Asteroids: []neo.Asteroid{{Name: "a", MissKM: 384401, At: later}}}, Asteroid), 0)
	expect(t, "already past", due(now, State{Asteroids: []neo.Asteroid{{Name: "a", MissKM: 1000, At: now}}}, Asteroid), 0)
	got := due(now, State{Asteroids: []neo.Asteroid{{Name: "a", MissKM: 384400, At: later}}}, Asteroid)
	expect(t, "at the Moon's distance", got, 1)
	if !strings.Contains(got[0].Message, "not visible to the naked eye") || !got[0].EndsAt.Equal(later) {
		t.Errorf("alert = %+v", got[0])
	}
}

func TestArtemis(t *testing.T) {
	mission := artemis.CurrentMission()
	now := mission.LaunchTarget.AddDate(0, 0, -100)
	expect(t, "not requested", due(now, State{}, artemis.Kind), 0)
	expect(t, "sent 31 days ago", due(now, State{Artemis: &mission, LastArtemis: now.AddDate(0, 0, -31)}, artemis.Kind), 1)
	expect(t, "sent 5 days ago", due(now, State{Artemis: &mission, LastArtemis: now.AddDate(0, 0, -5)}, artemis.Kind), 0)
}

func TestEveryAlertCanBeIdentified(t *testing.T) {
	r := night(t)
	r.Showers[0].Peak = r.Showers[0].BestTime
	mission := artemis.CurrentMission()
	s := State{Night: r, Planets: planets(t), Artemis: &mission}
	for _, now := range []time.Time{r.Sun.Sets.Add(-time.Hour), r.ISS.Passes[0].Start, r.Showers[0].BestTime} {
		for _, n := range Due(now, s) {
			if n.Kind == "" || n.Subject == "" || n.EventAt.IsZero() || !n.EndsAt.After(now) || n.Title == "" || n.Message == "" || n.Source == "" {
				t.Errorf("incomplete alert: %+v", n)
			}
		}
	}
}

func TestTolerance(t *testing.T) {
	for kind, want := range map[string]time.Duration{
		Summary: 12 * time.Hour, ISS: 20 * time.Minute, Meteors: 12 * time.Hour, PlanetWeek: 72 * time.Hour,
		PlanetTonight: 72 * time.Hour, Asteroid: 24 * time.Hour, artemis.Kind: 24 * time.Hour,
	} {
		if got := Tolerance(kind); got != want {
			t.Errorf("Tolerance(%s) = %v, want %v", kind, got, want)
		}
	}
}

func TestPlanetThatIsNeverSeenIsNotAnnounced(t *testing.T) {
	opposition := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	hidden := &nightsky.PlanetsReport{Planets: []nightsky.Planet{{Name: "Saturn", Opposition: &opposition}}}
	for _, now := range []time.Time{opposition.Add(-5 * 24 * time.Hour), opposition.Add(-time.Hour)} {
		report := &nightsky.NightReport{}
		load(t, "night.json", report)
		for _, n := range Due(now, State{Night: report, Planets: []*nightsky.PlanetsReport{hidden}}) {
			if n.Subject == "Saturn" {
				t.Errorf("at %s: %s", now, n.Title)
			}
		}
	}
}
