package watch

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/Paul-Y5/lynceus/internal/models"
	"github.com/Paul-Y5/lynceus/internal/notifier"
	"github.com/Paul-Y5/lynceus/internal/platform/clock"
	"github.com/Paul-Y5/lynceus/internal/rules"
	"github.com/Paul-Y5/lynceus/internal/store"
)

var start = time.Date(2026, 12, 31, 18, 2, 0, 0, time.UTC)

func pass() models.Notification {
	return models.Notification{Title: "ISS", Kind: rules.ISS, Subject: "ISS",
		EventAt: start.Add(10 * time.Minute), EndsAt: start.Add(14 * time.Minute)}
}

func handle(t *testing.T, d *Dispatcher, n models.Notification) {
	t.Helper()
	if err := d.Handle(context.Background(), n); err != nil {
		t.Fatal(err)
	}
}

func saved(t *testing.T, repo store.Repository) int {
	t.Helper()
	events, err := repo.Recent(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	return len(events)
}

func TestSameAlertIsSentOnce(t *testing.T) {
	repo, sent := store.NewMemory(), notifier.NewCapturing()
	d := NewDispatcher(repo, clock.NewFake(start), sent)
	handle(t, d, pass())
	handle(t, d, pass())

	restarted := NewDispatcher(repo, clock.NewFake(start), sent)
	handle(t, restarted, pass())
	shifted := pass()
	shifted.EventAt = shifted.EventAt.Add(2 * time.Minute)
	handle(t, restarted, shifted)

	if sent.Count() != 1 || saved(t, repo) != 1 {
		t.Errorf("sent %d, saved %d; want 1 and 1", sent.Count(), saved(t, repo))
	}
}

func TestEndedAlertIsDropped(t *testing.T) {
	repo, sent := store.NewMemory(), notifier.NewCapturing()
	handle(t, NewDispatcher(repo, clock.NewFake(pass().EndsAt), sent), pass())
	if sent.Count() != 0 || saved(t, repo) != 0 {
		t.Errorf("sent %d, saved %d", sent.Count(), saved(t, repo))
	}
}

func TestOneWorkingChannelIsEnough(t *testing.T) {
	repo, broken, working := store.NewMemory(), notifier.NewCapturing(), notifier.NewCapturing()
	broken.Err = errors.New("no desktop")
	handle(t, NewDispatcher(repo, clock.NewFake(start), broken, working), pass())
	if working.Count() != 1 || saved(t, repo) != 1 {
		t.Errorf("sent %d, saved %d", working.Count(), saved(t, repo))
	}
}

func TestFailedDeliveryIsTriedAgain(t *testing.T) {
	repo, channel := store.NewMemory(), notifier.NewCapturing()
	channel.Err = errors.New("broken")
	d := NewDispatcher(repo, clock.NewFake(start), channel)
	if err := d.Handle(context.Background(), pass()); err == nil {
		t.Error("expected an error")
	}
	if saved(t, repo) != 0 {
		t.Error("a failed delivery was recorded")
	}
	channel.Err = nil
	handle(t, d, pass())
	if channel.Count() != 2 || saved(t, repo) != 1 {
		t.Errorf("tries %d, saved %d", channel.Count(), saved(t, repo))
	}
}

type fullDisk struct{ *store.Memory }

func (fullDisk) Save(context.Context, store.Event) (int64, error) {
	return 0, errors.New("disk full")
}

func TestFullDiskDoesNotRepeatTheAlert(t *testing.T) {
	sent := notifier.NewCapturing()
	d := NewDispatcher(fullDisk{store.NewMemory()}, clock.NewFake(start), sent)
	if err := d.Handle(context.Background(), pass()); err == nil {
		t.Error("the failure was hidden")
	}
	handle(t, d, pass())
	if sent.Count() != 1 {
		t.Errorf("sent %d times", sent.Count())
	}
}

func TestBrokenChannelIsLoggedUntilItRecovers(t *testing.T) {
	broken, logged := notifier.NewCapturing(), &bytes.Buffer{}
	d := NewDispatcher(store.NewMemory(), clock.NewFake(start), notifier.NewCapturing(), broken)
	d.Log = log.New(logged, "", 0)
	send := func(subject string, err error) {
		broken.Err = err
		n := pass()
		n.Subject = subject
		handle(t, d, n)
	}
	send("a", errors.New("no desktop"))
	send("b", errors.New("no desktop"))
	if got := strings.Count(logged.String(), "no desktop"); got != 1 {
		t.Errorf("logged %d times: %q", got, logged)
	}
	send("c", nil)
	send("d", errors.New("no desktop"))
	if got := strings.Count(logged.String(), "no desktop"); got != 2 {
		t.Errorf("after recovering, logged %d times: %q", got, logged)
	}
}
