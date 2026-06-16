package notifier

import (
	"sync"

	"github.com/paulo5/astro-notifier/internal/models"
)

// Capturing is a Notifier test double that records everything it is sent.
// It is safe for concurrent use so it can stand in for a real delivery channel
// while the pipeline fans out across goroutines.
type Capturing struct {
	mu   sync.Mutex
	sent []models.Notification
	// Err, if non-nil, is returned by Send to exercise failure paths.
	Err error
}

// NewCapturing returns an empty Capturing notifier.
func NewCapturing() *Capturing { return &Capturing{} }

// Send records n and returns the configured Err (nil by default).
func (c *Capturing) Send(n models.Notification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, n)
	return c.Err
}

// Sent returns a copy of everything recorded so far.
func (c *Capturing) Sent() []models.Notification {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]models.Notification, len(c.sent))
	copy(out, c.sent)
	return out
}

// Count reports how many notifications were sent.
func (c *Capturing) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sent)
}
