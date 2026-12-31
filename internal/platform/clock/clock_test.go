package clock

import (
	"strings"
	"testing"
)

// The monotonic reading stops while a laptop is suspended, so comparing two
// times that have it would hide the hours spent asleep.
func TestRealClockCountsSuspendedTime(t *testing.T) {
	if now := New().Now().String(); strings.Contains(now, "m=") {
		t.Errorf("time has a monotonic reading: %s", now)
	}
}
