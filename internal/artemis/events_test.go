package artemis

import (
	"strings"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/platform/clock"
)

// upcomingMission returns an Artemis-III-like mission targeting launchTarget.
func upcomingMission(launchTarget time.Time) Mission {
	return Mission{
		Name:           "Artemis III",
		Status:         StatusUpcoming,
		ExpectedLaunch: "2027",
		LaunchTarget:   launchTarget,
	}
}

func TestUpcomingMissionReminderIsMonthlyWhenFarOff(t *testing.T) {
	launch := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, time.June, 16, 0, 0, 0, 0, time.UTC) // ~1 year out
	clk := clock.NewFake(now)
	e := NewEventEngine(upcomingMission(launch), clk)

	// No live clients for a non-active mission.
	if e.telemetry != nil || e.feed != nil {
		t.Fatal("upcoming mission must not construct live data clients")
	}

	// First poll announces.
	first, _ := e.Poll()
	if len(first) != 1 {
		t.Fatalf("first Poll returned %d, want 1", len(first))
	}
	n := first[0]
	if !strings.Contains(n.Title, "Artemis III") || !strings.Contains(n.Title, "Coming Soon") {
		t.Errorf("unexpected title %q", n.Title)
	}
	if !strings.Contains(n.Message, "months") {
		t.Errorf("far-off reminder should show a months countdown, got %q", n.Message)
	}

	// A few days later: still silent (monthly cadence).
	clk.Advance(10 * 24 * time.Hour)
	if got, _ := e.Poll(); len(got) != 0 {
		t.Fatalf("Poll after 10 days returned %d, want 0 (monthly cadence)", len(got))
	}

	// After ~a month: announces again.
	clk.Advance(21 * 24 * time.Hour) // total 31 days since last announce
	if got, _ := e.Poll(); len(got) != 1 {
		t.Fatalf("Poll after 31 days returned %d, want 1", len(got))
	}
}

func TestUpcomingMissionReminderIsWeeklyWhenNearLaunch(t *testing.T) {
	launch := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)
	now := launch.Add(-21 * 24 * time.Hour) // 3 weeks before launch → "near"
	clk := clock.NewFake(now)
	e := NewEventEngine(upcomingMission(launch), clk)

	// First poll announces.
	if got, _ := e.Poll(); len(got) != 1 {
		t.Fatalf("first Poll returned %d, want 1", len(got))
	}

	// 5 days later: still silent (weekly cadence not yet elapsed).
	clk.Advance(5 * 24 * time.Hour)
	if got, _ := e.Poll(); len(got) != 0 {
		t.Fatalf("Poll after 5 days returned %d, want 0 (weekly cadence)", len(got))
	}

	// After 7 days: announces again.
	clk.Advance(2 * 24 * time.Hour) // total 7 days since last announce
	if got, _ := e.Poll(); len(got) != 1 {
		t.Fatalf("Poll after 7 days returned %d, want 1 (weekly cadence)", len(got))
	}
}

func TestReminderIntervalSwitchesAtNearLaunchWindow(t *testing.T) {
	launch := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)
	e := NewEventEngine(upcomingMission(launch), clock.NewFake(launch))

	far := launch.Add(-100 * 24 * time.Hour)
	if got := e.reminderInterval(far); got != monthlyReminder {
		t.Errorf("far interval = %v, want monthly", got)
	}
	near := launch.Add(-10 * 24 * time.Hour)
	if got := e.reminderInterval(near); got != weeklyReminder {
		t.Errorf("near interval = %v, want weekly", got)
	}
}

func TestCompletedMissionIsSilent(t *testing.T) {
	e := NewEventEngine(Mission{Name: "Artemis II", Status: StatusCompleted}, clock.New())
	if got, _ := e.Poll(); len(got) != 0 {
		t.Errorf("completed mission returned %d, want 0", len(got))
	}
}

func TestActiveMissionWiresLiveClients(t *testing.T) {
	e := NewEventEngine(Mission{Name: "Artemis III", Status: StatusActive, NAIF: "-1024"}, clock.New())
	if e.telemetry == nil || e.feed == nil {
		t.Fatal("active mission must construct live telemetry and feed clients")
	}
}

func TestHumanizeCountdown(t *testing.T) {
	day := 24 * time.Hour
	tests := []struct {
		d    time.Duration
		want string
	}{
		{200 * day, "~6 months"},
		{30 * day, "~4 weeks"},
		{3 * day, "~3 days"},
		{2 * time.Hour, "less than a day"},
	}
	for _, tt := range tests {
		if got := humanizeCountdown(tt.d); got != tt.want {
			t.Errorf("humanizeCountdown(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestCurrentMissionIsArtemisIIIUpcoming(t *testing.T) {
	m := CurrentMission()
	if m.Name != "Artemis III" || m.Status != StatusUpcoming || m.ExpectedLaunch != "2027" {
		t.Errorf("unexpected CurrentMission: %+v", m)
	}
	if m.LaunchTarget.IsZero() {
		t.Error("CurrentMission should set a LaunchTarget for cadence calculation")
	}
}
