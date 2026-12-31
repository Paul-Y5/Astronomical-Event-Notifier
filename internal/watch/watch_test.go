package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Paul-Y5/lynceus/internal/models"
	"github.com/Paul-Y5/lynceus/internal/neo"
	"github.com/Paul-Y5/lynceus/internal/nightsky"
	"github.com/Paul-Y5/lynceus/internal/platform/bus"
	"github.com/Paul-Y5/lynceus/internal/platform/clock"
	"github.com/Paul-Y5/lynceus/internal/rules"
	"github.com/Paul-Y5/lynceus/internal/store"
)

type fakeSky struct {
	report *nightsky.NightReport
	err    error
	nights int
	years  []int
	// planets, if set, is returned for every year.
	planets *nightsky.PlanetsReport
}

func (f *fakeSky) Night(context.Context, nightsky.Options) (*nightsky.NightReport, error) {
	f.nights++
	return f.report, f.err
}

func (f *fakeSky) Planets(_ context.Context, _ nightsky.Options, year int) (*nightsky.PlanetsReport, error) {
	f.years = append(f.years, year)
	if f.planets != nil {
		return f.planets, f.err
	}
	return &nightsky.PlanetsReport{Year: year, Horizon: nightsky.Horizon{Status: "ok"}}, f.err
}

type fakeAsteroids struct {
	calls int
	err   error
}

func (f *fakeAsteroids) Approaches(context.Context, time.Time) ([]neo.Asteroid, error) {
	f.calls++
	return nil, f.err
}

type bench struct {
	*Watcher
	sky    *fakeSky
	clock  *clock.Fake
	alerts <-chan models.Notification
	logged *bytes.Buffer
	rocks  *fakeAsteroids
}

func newBench(t *testing.T, now time.Time, buffer int) *bench {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "samples", "night.json"))
	if err != nil {
		t.Fatal(err)
	}
	report := &nightsky.NightReport{}
	if err := json.Unmarshal(data, report); err != nil {
		t.Fatal(err)
	}
	b := &bench{sky: &fakeSky{report: report}, clock: clock.NewFake(now), logged: &bytes.Buffer{}, rocks: &fakeAsteroids{}}
	events := bus.New()
	t.Cleanup(events.Close)
	b.alerts, _ = events.Subscribe(buffer)
	b.Watcher = New(Config{Sky: b.sky, Asteroids: b.rocks, Repo: store.NewMemory(), Bus: events, Clock: b.clock, Log: log.New(b.logged, "", 0)})
	return b
}

func (b *bench) tickAfter(d time.Duration) {
	b.clock.Advance(d)
	b.Tick(context.Background())
}

func (b *bench) kinds() []string {
	kinds := []string{}
	for {
		select {
		case n := <-b.alerts:
			kinds = append(kinds, n.Kind)
		default:
			return kinds
		}
	}
}

// The sample night has its sunset at 17:17, so its summary is due from 15:17.
var afternoon = time.Date(2026, 12, 31, 15, 30, 0, 0, time.UTC)

func TestNightIsRefreshedEveryHour(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.tickAfter(0)
	b.tickAfter(time.Minute)
	if b.sky.nights != 1 || b.rocks.calls != 1 {
		t.Errorf("after a minute: %d nights, %d asteroid requests", b.sky.nights, b.rocks.calls)
	}
	b.tickAfter(59 * time.Minute)
	if b.sky.nights != 2 || b.rocks.calls != 1 {
		t.Errorf("after an hour: %d nights, %d asteroid requests", b.sky.nights, b.rocks.calls)
	}
	b.tickAfter(11 * time.Hour)
	if b.rocks.calls != 2 {
		t.Errorf("after 12 hours: %d asteroid requests", b.rocks.calls)
	}
}

func TestStartsWithoutANetworkAndRecovers(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.sky.err = errors.New("no network")
	b.tickAfter(0)
	b.tickAfter(4 * time.Minute)
	if b.sky.nights != 1 || len(b.kinds()) != 0 {
		t.Fatalf("%d requests before the retry", b.sky.nights)
	}
	b.sky.err = nil
	b.tickAfter(time.Minute)
	if got := b.kinds(); !slices.Equal(got, []string{rules.Summary}) {
		t.Errorf("alerts after recovering = %v", got)
	}
}

func TestIncompleteReportIsRetriedSooner(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.sky.report.Clouds.Status = "unavailable"
	b.tickAfter(0)
	b.tickAfter(14 * time.Minute)
	if b.sky.nights != 1 {
		t.Errorf("%d requests after 14 minutes", b.sky.nights)
	}
	b.tickAfter(time.Minute)
	if b.sky.nights != 2 {
		t.Errorf("%d requests after 15 minutes", b.sky.nights)
	}
}

func TestIncompleteReportIsNormalOffline(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.config.Options.Offline = true
	b.sky.report.Clouds.Status = "unavailable"
	b.tickAfter(0)
	b.tickAfter(30 * time.Minute)
	if b.sky.nights != 1 {
		t.Errorf("%d requests", b.sky.nights)
	}
}

func TestLastingFailureIsLoggedOnce(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.sky.err = errors.New("no network")
	for range 60 {
		b.tickAfter(time.Minute)
	}
	count := func() int { return strings.Count(b.logged.String(), "tonight's sky: no network") }
	if count() != 1 {
		t.Errorf("logged %d times:\n%s", count(), b.logged)
	}
	b.sky.err = nil
	b.tickAfter(5 * time.Minute)
	b.sky.err = errors.New("no network")
	b.tickAfter(time.Hour)
	if count() != 2 {
		t.Errorf("after recovering, logged %d times:\n%s", count(), b.logged)
	}
}

func TestOldReportExpires(t *testing.T) {
	for age, want := range map[time.Duration]int{5*time.Hour + 59*time.Minute: 1, 6*time.Hour + time.Minute: 0} {
		b := newBench(t, afternoon, 8)
		b.tickAfter(0)
		b.kinds()
		b.sky.err = errors.New("no network")
		b.tickAfter(age)
		if got := b.kinds(); len(got) != want {
			t.Errorf("%v old: alerts %v, want %d", age, got, want)
		}
	}
}

func TestDecemberAlsoLoadsNextYear(t *testing.T) {
	for month, want := range map[time.Month][]int{time.December: {2026, 2027}, time.November: {2026}} {
		b := newBench(t, time.Date(2026, month, 15, 12, 0, 0, 0, time.UTC), 8)
		b.tickAfter(0)
		b.tickAfter(23 * time.Hour)
		if !slices.Equal(b.sky.years, want) {
			t.Errorf("%s: years %v, want %v", month, b.sky.years, want)
		}
	}
}

func TestDroppedAlertIsPublishedAgain(t *testing.T) {
	b := newBench(t, afternoon, 1)
	b.tickAfter(0) // fills the buffer
	b.tickAfter(time.Minute)
	if got := b.kinds(); len(got) != 1 {
		t.Fatalf("buffered %v", got)
	}
	b.tickAfter(time.Minute)
	if got := b.kinds(); !slices.Equal(got, []string{rules.Summary}) {
		t.Errorf("alerts = %v", got)
	}
}

func TestRunStops(t *testing.T) {
	b := newBench(t, afternoon, 8)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { done <- b.Run(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
	if b.logged.Len() != 0 {
		t.Errorf("stopping logged %q", b.logged)
	}
}

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lynceus.lock")
	release, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("second lock: %v", err)
	}
	release()
	release, err = Lock(path)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	release()
}

// withoutClouds is what nightsky reports when Open-Meteo does not answer.
func withoutClouds(r *nightsky.NightReport) *nightsky.NightReport {
	copied, reason := *r, "no network"
	copied.Clouds = nightsky.Clouds{Status: "unavailable", Reason: &reason}
	copied.Verdict = nightsky.Verdict{Value: "unknown", Reasons: []string{"Clouds are unknown."}}
	copied.ISS = nightsky.ISS{Status: "unavailable", Reason: &reason}
	return &copied
}

func TestLostForecastKeepsTheLastOne(t *testing.T) {
	b := newBench(t, afternoon.Add(-time.Hour), 8) // before the summary is due
	b.tickAfter(0)
	b.sky.report = withoutClouds(b.sky.report)
	b.tickAfter(time.Hour)
	if got := b.kinds(); !slices.Equal(got, []string{rules.Summary}) {
		t.Errorf("alerts = %v", got)
	}
	if len(b.state.Night.ISS.Passes) != 1 {
		t.Error("known station passes were forgotten")
	}
	for range 5*60 + 1 {
		b.tickAfter(time.Minute)
	}
	if b.state.Night.Clouds.Available() || b.state.Night.Verdict.Value != "unknown" {
		t.Error("a forecast older than 6 hours is still trusted")
	}
}

func TestLastForecastIsNotUsedElsewhere(t *testing.T) {
	for name, change := range map[string]func(*nightsky.NightReport){
		"another night": func(r *nightsky.NightReport) { r.NightOf = "2027-01-01" },
		"another place": func(r *nightsky.NightReport) { r.Location.Latitude += 2 },
	} {
		b := newBench(t, afternoon, 8)
		b.tickAfter(0)
		b.sky.report = withoutClouds(b.sky.report)
		change(b.sky.report)
		b.tickAfter(time.Hour)
		if b.state.Night.Clouds.Available() {
			t.Errorf("%s: kept the old forecast", name)
		}
	}
}

func TestMissingForecastIsLoggedOnce(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.sky.report = withoutClouds(b.sky.report)
	for range 40 {
		b.tickAfter(time.Minute)
	}
	if got := strings.Count(b.logged.String(), "cloud forecast: no network"); got != 1 {
		t.Errorf("logged %d times:\n%s", got, b.logged)
	}
}

func TestFailedAsteroidsAreRetriedWithinTheHour(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.rocks.err = errors.New("no network")
	b.tickAfter(0)
	b.tickAfter(time.Hour)
	if b.rocks.calls != 2 {
		t.Errorf("%d requests", b.rocks.calls)
	}
}

func TestWrongArgumentsStopWatch(t *testing.T) {
	b := newBench(t, afternoon, 8)
	b.sky.err = fmt.Errorf("%w: unknown time zone", nightsky.ErrArguments)
	done := make(chan error, 1)
	go func() { done <- b.Run(context.Background()) }()
	select {
	case err := <-done:
		if !errors.Is(err, nightsky.ErrArguments) {
			t.Errorf("error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kept running with arguments that can never work")
	}
}

func TestPlanetsAreRecalculatedWhenTheHillsBecomeKnown(t *testing.T) {
	b := newBench(t, afternoon, 8)
	known := b.sky.report.Horizon
	b.sky.report.Horizon = nightsky.Horizon{Status: "unavailable"}
	b.sky.planets = &nightsky.PlanetsReport{Horizon: b.sky.report.Horizon}
	b.tickAfter(0)
	before := len(b.sky.years)
	b.tickAfter(time.Hour)
	if len(b.sky.years) != before {
		t.Error("recalculated although nothing is new")
	}
	b.sky.report.Horizon, b.sky.planets = known, &nightsky.PlanetsReport{Horizon: known}
	b.tickAfter(time.Hour)
	if len(b.sky.years) == before {
		t.Error("still uses planets calculated without the hills")
	}
	before = len(b.sky.years)
	b.tickAfter(time.Hour)
	if len(b.sky.years) != before {
		t.Error("recalculated again")
	}
}
