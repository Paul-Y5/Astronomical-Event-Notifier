package artemis

import (
	"strings"
	"testing"
	"time"
)

const day = 24 * time.Hour

var mission = Mission{Name: "Artemis III", ExpectedLaunch: "2027", LaunchTarget: time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)}

func TestReminderRhythm(t *testing.T) {
	far, near := mission.LaunchTarget.Add(-200*day), mission.LaunchTarget.Add(-21*day)
	tests := []struct {
		name string
		last time.Time
		now  time.Time
		want bool
	}{
		{"never sent", time.Time{}, far, true},
		{"far, 10 days later", far.Add(-10 * day), far, false},
		{"far, 31 days later", far.Add(-31 * day), far, true},
		{"near, 5 days later", near.Add(-5 * day), near, false},
		{"near, 7 days later", near.Add(-7 * day), near, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := Reminder(mission, tt.last, tt.now); got != tt.want {
				t.Errorf("due = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReminderContent(t *testing.T) {
	now := mission.LaunchTarget.Add(-200 * day)
	n, _ := Reminder(mission, time.Time{}, now)
	if n.Kind != Kind || n.Subject != "Artemis III" || !n.EventAt.Equal(now) || !n.EndsAt.Equal(now.Add(day)) {
		t.Errorf("identity = %+v", n)
	}
	if !strings.Contains(n.Message, "2027") || !strings.Contains(n.Message, "~6 months") {
		t.Errorf("message = %q", n.Message)
	}
}

func TestHumanizeCountdown(t *testing.T) {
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

func TestCurrentMission(t *testing.T) {
	if m := CurrentMission(); m.Name != "Artemis III" || m.LaunchTarget.IsZero() {
		t.Errorf("unexpected mission: %+v", m)
	}
}
