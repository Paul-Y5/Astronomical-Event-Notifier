package scheduler

import (
	"math"
	"testing"
	"time"
)

func TestHaversineKM(t *testing.T) {
	tests := []struct {
		name                   string
		lat1, lon1, lat2, lon2 float64
		want                   float64
		tol                    float64
	}{
		{"same point", 41.15, -8.62, 41.15, -8.62, 0, 0.001},
		{"porto to lisbon", 41.1579, -8.6291, 38.7223, -9.1393, 274, 5},
		{"quarter circumference", 0, 0, 0, 90, 10007.5, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := haversineKM(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
			if math.Abs(got-tt.want) > tt.tol {
				t.Errorf("haversineKM = %.2f, want %.2f (±%.2f)", got, tt.want, tt.tol)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		seconds float64
		want    string
	}{
		{0, "0h 0m"},
		{3600, "1h 0m"},
		{3661, "1h 1m"},
		{45000, "12h 30m"},
	}
	for _, tt := range tests {
		if got := formatDuration(tt.seconds); got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.seconds, got, tt.want)
		}
	}
}

func TestFormatTimeFallsBackOnBadInput(t *testing.T) {
	if got := formatTime("not-a-time", time.UTC); got != "not-a-time" {
		t.Errorf("formatTime bad input = %q, want passthrough", got)
	}
	got := formatTime("2026-06-16T05:30:00+00:00", time.UTC)
	if got != "05:30" {
		t.Errorf("formatTime = %q, want %q", got, "05:30")
	}
}

func TestJoinStrings(t *testing.T) {
	if got := joinStrings([]string{"a", "b", "c"}); got != "a; b; c" {
		t.Errorf("joinStrings = %q", got)
	}
	if got := joinStrings(nil); got != "" {
		t.Errorf("joinStrings(nil) = %q, want empty", got)
	}
}
