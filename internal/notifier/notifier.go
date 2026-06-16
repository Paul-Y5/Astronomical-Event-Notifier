// Package notifier defines the Notifier port — the boundary through which
// notifications leave the system — and ships a Console adapter. Additional
// channels (mobile push, webhook, email) are added as new adapters
// implementing the same interface, without touching producers.
package notifier

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/paulo5/astro-notifier/internal/models"
)

// Notifier is the port for delivering a notification to the user.
type Notifier interface {
	Send(models.Notification) error
}

// Console is a Notifier adapter that prints a bordered block to a writer
// (stdout by default).
type Console struct {
	w   io.Writer
	now func() time.Time
}

// NewConsole returns a Console notifier writing to stdout.
func NewConsole() *Console {
	return &Console{w: os.Stdout, now: time.Now}
}

// NewConsoleTo returns a Console notifier writing to w, with an injectable
// time source for deterministic tests.
func NewConsoleTo(w io.Writer, now func() time.Time) *Console {
	if now == nil {
		now = time.Now
	}
	return &Console{w: w, now: now}
}

// Send writes a formatted notification. It satisfies Notifier.
func (c *Console) Send(n models.Notification) error {
	ts := c.now().Format("15:04:05")
	separator := strings.Repeat("─", 50)

	_, err := fmt.Fprintf(c.w, "%s\n[%s] %s\nSource : %s\nDetails: %s\n%s\n\n",
		separator, ts, n.Title, n.Source, n.Message, separator)
	return err
}
