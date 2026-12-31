package watch

import (
	"context"
	"errors"
	"fmt"

	"github.com/Paul-Y5/lynceus/internal/models"
	"github.com/Paul-Y5/lynceus/internal/notifier"
	"github.com/Paul-Y5/lynceus/internal/platform/clock"
	"github.com/Paul-Y5/lynceus/internal/rules"
	"github.com/Paul-Y5/lynceus/internal/store"
)

// Dispatcher delivers each alert once. It checks the history, sends, and then
// records, so a crash can repeat an alert but not lose it. It is meant for a
// single goroutine.
type Dispatcher struct {
	repo     store.Repository
	clock    clock.Clock
	channels []notifier.Notifier
	unsaved  []models.Notification // sent, but not recorded because saving failed
}

// NewDispatcher returns a Dispatcher that sends through every channel.
func NewDispatcher(repo store.Repository, clk clock.Clock, channels ...notifier.Notifier) *Dispatcher {
	return &Dispatcher{repo: repo, clock: clk, channels: channels}
}

// Handle delivers n unless it has ended or was already sent.
func (d *Dispatcher) Handle(ctx context.Context, n models.Notification) error {
	now := d.clock.Now()
	if !now.Before(n.EndsAt) {
		return nil
	}
	tolerance := rules.Tolerance(n.Kind)
	for _, old := range d.unsaved {
		if old.Kind == n.Kind && old.Subject == n.Subject && old.EventAt.Sub(n.EventAt).Abs() <= tolerance {
			return nil
		}
	}
	sent, err := d.repo.Alerted(ctx, n.Kind, n.Subject, n.EventAt, tolerance)
	if err != nil {
		return fmt.Errorf("check history: %w", err)
	}
	if sent {
		return nil
	}

	var failures []error
	for _, channel := range d.channels {
		if err := channel.Send(n); err != nil {
			failures = append(failures, err)
		}
	}
	if len(failures) == len(d.channels) {
		return fmt.Errorf("alert %q was not delivered: %w", n.Title, errors.Join(failures...))
	}
	if _, err := d.repo.Save(ctx, store.EventFromNotification(n, now)); err != nil {
		d.unsaved = append(d.unsaved, n)
		return fmt.Errorf("alert %q was sent but not recorded: %w", n.Title, err)
	}
	return nil
}
