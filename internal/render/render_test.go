package render

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	report := &nightsky.NightReport{}
	load(t, "night.json", report)
	return report
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func text(report *nightsky.NightReport, near []neo.Asteroid, err error) string {
	var out bytes.Buffer
	Night(&out, report, near, err, 0)
	return out.String()
}

func TestNight(t *testing.T) { golden(t, "night.txt", text(night(t), nil, nil)) }

func TestPlanets(t *testing.T) {
	report := &nightsky.PlanetsReport{}
	load(t, "planets.json", report)
	var out bytes.Buffer
	Planets(&out, report)
	golden(t, "planets.txt", out.String())
}

func TestPlanetThatIsNeverSeen(t *testing.T) {
	var out bytes.Buffer
	Planets(&out, &nightsky.PlanetsReport{Planets: []nightsky.Planet{{Name: "Mercury"}}})
	if !strings.Contains(out.String(), "never clears the horizon in a dark sky") {
		t.Errorf("got %q", out.String())
	}
}

func TestSkyBrightness(t *testing.T) {
	report := night(t)
	var out bytes.Buffer
	Night(&out, report, nil, nil, 4)
	if want := "Sky brightness: 20.8 mag/arcsec² straight up, rural sky; Bortle 4, given by you\n"; !strings.Contains(out.String(), want) {
		t.Errorf("missing %q in:\n%s", want, out.String())
	}

	reason := "the atlas could not be downloaded"
	report.SkyBrightness = nightsky.SkyBrightness{Status: "unavailable", Reason: &reason}
	out.Reset()
	Night(&out, report, nil, nil, 4)
	if want := "Sky brightness: unavailable (the atlas could not be downloaded); Bortle 4, given by you\n"; !strings.Contains(out.String(), want) {
		t.Errorf("missing %q in:\n%s", want, out.String())
	}
	if strings.Contains(text(report, nil, nil), "Bortle") {
		t.Error("mentions a Bortle class that nobody gave")
	}
}

func TestHillsNotConsideredIsSaid(t *testing.T) {
	reason := "the location is only estimated; give coordinates"
	unknown := nightsky.Horizon{Status: "unavailable", Reason: &reason}
	report := night(t)
	report.Horizon = unknown
	var planets bytes.Buffer
	Planets(&planets, &nightsky.PlanetsReport{Horizon: unknown})
	for _, got := range []string{text(report, nil, nil), planets.String()} {
		if !strings.Contains(got, "Hills: not considered (the location is only estimated; give coordinates)\n") {
			t.Errorf("got:\n%s", got)
		}
	}
}

func TestMissingSourcesAreExplained(t *testing.T) {
	report := night(t)
	reason := "no network"
	report.Clouds = nightsky.Clouds{Status: "unavailable", Reason: &reason}
	report.Verdict = nightsky.Verdict{Value: "unknown", Reasons: []string{"Clouds are unknown: no network."}}
	report.ISS = nightsky.ISS{Status: "unavailable", Reason: &reason}
	got := text(report, nil, errors.New("limit reached"))
	for _, want := range []string{"UNKNOWN: Clouds are unknown: no network\n", "ISS passes: unavailable (no network)", "Asteroids: unavailable (limit reached)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Open-Meteo") {
		t.Error("credits a forecast that was not used")
	}
}

func TestAsteroids(t *testing.T) {
	if got := text(night(t), nil, nil); strings.Contains(got, "steroid") {
		t.Errorf("mentions asteroids when none is near:\n%s", got)
	}
	near := []neo.Asteroid{{Name: "(2026 YZ)", MinMeters: 12.4, MaxMeters: 27.9, MissKM: 192200, At: time.Date(2027, 1, 1, 14, 20, 0, 0, time.UTC)}}
	want := "Asteroid (2026 YZ), 12–28 m, passes at 0.50 lunar distances on 1 Jan 14:20; not visible to the naked eye"
	if got := text(night(t), near, nil); !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

func TestPolarSummer(t *testing.T) {
	report := night(t)
	report.Sun = nightsky.Sun{}
	report.Darkness = nil
	got := text(report, nil, nil)
	if strings.Contains(got, "Sunset") || strings.Contains(got, "Full darkness") {
		t.Errorf("invents a sunset or darkness:\n%s", got)
	}
}

func TestApproximateNamedPlace(t *testing.T) {
	report := night(t)
	name := "Porto"
	report.Location.Name, report.Location.Approximate = &name, true
	if got := text(report, nil, nil); !strings.HasPrefix(got, "Porto (approximate location), night of 31 Dec\n") {
		t.Errorf("got:\n%s", got)
	}
}
