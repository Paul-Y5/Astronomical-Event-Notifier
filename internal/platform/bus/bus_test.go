package bus

import (
	"context"
	"sync"
	"testing"

	"github.com/paulo5/astro-notifier/internal/models"
)

func mustReceive(t *testing.T, ch <-chan models.Notification) models.Notification {
	t.Helper()
	select {
	case n := <-ch:
		return n
	default:
		t.Fatal("expected a message but channel was empty")
		return models.Notification{}
	}
}

func TestPublishFansOutToAllSubscribers(t *testing.T) {
	b := New()
	defer b.Close()

	chA, cancelA := b.Subscribe(4)
	defer cancelA()
	chB, cancelB := b.Subscribe(4)
	defer cancelB()

	want := models.Notification{Title: "ISS", Source: "test", Message: "overhead"}
	if dropped := b.Publish(context.Background(), want); dropped != 0 {
		t.Fatalf("dropped = %d, want 0", dropped)
	}

	if got := mustReceive(t, chA); got != want {
		t.Errorf("subscriber A got %+v, want %+v", got, want)
	}
	if got := mustReceive(t, chB); got != want {
		t.Errorf("subscriber B got %+v, want %+v", got, want)
	}
}

func TestPublishDropsWhenSubscriberFull(t *testing.T) {
	b := New()
	defer b.Close()

	// buffer of 1, then publish twice without draining.
	_, cancel := b.Subscribe(1)
	defer cancel()

	if dropped := b.Publish(context.Background(), models.Notification{Title: "first"}); dropped != 0 {
		t.Fatalf("first publish dropped = %d, want 0", dropped)
	}
	if dropped := b.Publish(context.Background(), models.Notification{Title: "second"}); dropped != 1 {
		t.Fatalf("second publish dropped = %d, want 1 (buffer full, latest dropped)", dropped)
	}
}

func TestCancelUnsubscribesAndClosesChannel(t *testing.T) {
	b := New()
	defer b.Close()

	ch, cancel := b.Subscribe(2)
	cancel()

	// Channel must be closed after cancel.
	if _, ok := <-ch; ok {
		t.Fatal("expected channel to be closed after cancel")
	}
	// Publishing after cancel must not panic and must report no subscribers dropped.
	if dropped := b.Publish(context.Background(), models.Notification{Title: "x"}); dropped != 0 {
		t.Fatalf("dropped = %d, want 0 after unsubscribe", dropped)
	}
	// Double cancel must be safe.
	cancel()
}

func TestCloseClosesAllSubscribers(t *testing.T) {
	b := New()
	chA, _ := b.Subscribe(2)
	chB, _ := b.Subscribe(2)

	b.Close()

	if _, ok := <-chA; ok {
		t.Error("channel A should be closed after bus Close")
	}
	if _, ok := <-chB; ok {
		t.Error("channel B should be closed after bus Close")
	}
	// Subscribe after Close returns a closed channel and a no-op cancel.
	ch, cancel := b.Subscribe(1)
	cancel()
	if _, ok := <-ch; ok {
		t.Error("subscribe after Close should return a closed channel")
	}
}

func TestConcurrentPublishAndSubscribeIsRaceFree(t *testing.T) {
	b := New()
	defer b.Close()

	ch, cancel := b.Subscribe(64)
	defer cancel()

	var wg sync.WaitGroup
	// Drain concurrently.
	done := make(chan struct{})
	go func() {
		for range ch {
		}
		close(done)
	}()

	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				b.Publish(context.Background(), models.Notification{Title: "concurrent"})
			}
		}()
	}
	wg.Wait()
	cancel()
	<-done
}
