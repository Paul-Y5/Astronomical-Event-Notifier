package notifier

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/Paul-Y5/lynceus/internal/models"
)

// Desktop is a Notifier adapter that shows a desktop notification through
// notify-send.
type Desktop struct {
	path string
}

// NewDesktop returns a Desktop notifier, or false when notify-send is missing.
func NewDesktop() (*Desktop, bool) {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return nil, false
	}
	return &Desktop{path: path}, true
}

// Send shows the notification. It satisfies Notifier.
func (d *Desktop) Send(n models.Notification) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, d.path, "--app-name=Lynceus", "--", n.Title, n.Message).Run(); err != nil {
		return fmt.Errorf("desktop notification: %w", err)
	}
	return nil
}
