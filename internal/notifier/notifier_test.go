package notifier

import (
	"strings"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

func TestConsoleSendFormatsNotification(t *testing.T) {
	var sb strings.Builder
	fixed := time.Date(2026, 6, 16, 22, 5, 30, 0, time.UTC)
	c := NewConsoleTo(&sb, func() time.Time { return fixed })

	err := c.Send(models.Notification{
		Title:   "ISS Position Update",
		Source:  "Open Notify API",
		Message: "overhead now",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	out := sb.String()
	for _, want := range []string{"22:05:30", "ISS Position Update", "Open Notify API", "overhead now"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
}

func TestCapturingRecordsSends(t *testing.T) {
	c := NewCapturing()
	want := models.Notification{Title: "a"}
	if err := c.Send(want); err != nil {
		t.Fatalf("Send error: %v", err)
	}
	_ = c.Send(models.Notification{Title: "b"})

	if c.Count() != 2 {
		t.Fatalf("Count = %d, want 2", c.Count())
	}
	if got := c.Sent()[0]; got != want {
		t.Errorf("first sent = %+v, want %+v", got, want)
	}
}

// Console and Capturing must both satisfy the Notifier port.
var (
	_ Notifier = (*Console)(nil)
	_ Notifier = (*Capturing)(nil)
)
