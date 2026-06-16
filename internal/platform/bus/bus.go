// Package bus provides an in-process, bounded, multi-subscriber publish/
// subscribe event bus. It is the central seam through which producers
// (data-source pollers, and later camera/detection stages) hand events to
// consumers (delivery, recording, dashboards) without depending on each other.
//
// The in-process implementation here satisfies the Bus port. A network-backed
// implementation (e.g. NATS) can be introduced later without changing
// producers or consumers, as both depend only on the Bus interface.
package bus

import (
	"context"
	"sync"

	"github.com/paulo5/astro-notifier/internal/models"
)

// Bus is the port for publishing and subscribing to notifications.
//
// Publish never blocks the caller: if a subscriber's buffer is full the
// message is dropped for that subscriber (latest-wins backpressure) and the
// drop is counted. This protects producers from slow consumers — the same
// principle that will protect the camera capture loop from slow detectors.
type Bus interface {
	// Publish delivers n to every current subscriber. It does not block.
	// It returns the number of subscribers for which the message was dropped
	// because their buffer was full.
	Publish(ctx context.Context, n models.Notification) (dropped int)

	// Subscribe registers a new subscriber with the given buffer size and
	// returns its receive channel plus a cancel func. Calling cancel
	// unsubscribes and closes the channel. buffer must be > 0.
	Subscribe(buffer int) (<-chan models.Notification, func())

	// Close unsubscribes everyone and closes all subscriber channels.
	Close()
}

// subscriber is one registered consumer.
type subscriber struct {
	ch chan models.Notification
}

// InProc is an in-process Bus implementation backed by buffered channels.
// It is safe for concurrent use.
type InProc struct {
	mu     sync.RWMutex
	subs   map[*subscriber]struct{}
	closed bool
}

// New returns an empty in-process Bus.
func New() *InProc {
	return &InProc{subs: make(map[*subscriber]struct{})}
}

// Publish implements Bus.
func (b *InProc) Publish(ctx context.Context, n models.Notification) (dropped int) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.closed {
		return 0
	}
	for s := range b.subs {
		select {
		case <-ctx.Done():
			// Caller is cancelling; stop fanning out.
			return dropped
		case s.ch <- n:
		default:
			// Subscriber buffer full: drop-latest rather than block producers.
			dropped++
		}
	}
	return dropped
}

// Subscribe implements Bus.
func (b *InProc) Subscribe(buffer int) (<-chan models.Notification, func()) {
	if buffer < 1 {
		buffer = 1
	}
	s := &subscriber{ch: make(chan models.Notification, buffer)}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		close(s.ch)
		return s.ch, func() {}
	}
	b.subs[s] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if _, ok := b.subs[s]; ok {
				delete(b.subs, s)
				close(s.ch)
			}
			b.mu.Unlock()
		})
	}
	return s.ch, cancel
}

// Close implements Bus.
func (b *InProc) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for s := range b.subs {
		delete(b.subs, s)
		close(s.ch)
	}
}
