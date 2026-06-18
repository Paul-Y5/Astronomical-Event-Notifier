package pipeline

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/detection"
	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/observation"
)

// captureBus is a concurrency-safe Publisher that records every notification.
type captureBus struct {
	mu   sync.Mutex
	sent []models.Notification
}

func (b *captureBus) Publish(_ context.Context, n models.Notification) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sent = append(b.sent, n)
	return 0
}

func (b *captureBus) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.sent)
}

func TestPipelineDetectsAndPublishes(t *testing.T) {
	frames := observation.GenerateSequence(observation.SyntheticConfig{
		Name: "cam0", Width: 48, Height: 48, NumFrames: 6,
		Background: 8, ObjectValue: 255, ObjectSize: 2,
		StartX: 4, StartY: 24, StepX: 6, Interval: 10 * time.Millisecond,
	})
	src := observation.NewReplay("cam0", frames)
	det := detection.NewMotionDetector(detection.WithPixelThreshold(40), detection.WithMinArea(3))
	cb := &captureBus{}

	p := New(src, det, cb, 4)
	if err := p.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	stats := p.Stats()
	if stats.FramesCaptured != int64(len(frames)) {
		t.Errorf("captured = %d, want %d", stats.FramesCaptured, len(frames))
	}
	if stats.Candidates == 0 {
		t.Fatal("no candidates detected for a moving object")
	}
	if got := int64(cb.count()); got != stats.Candidates {
		t.Errorf("published %d, but counted %d candidates", got, stats.Candidates)
	}
	for _, n := range cb.sent {
		if n.Source != "observation/cam0" {
			t.Errorf("notification source = %q", n.Source)
		}
		if n.Title != "Motion detected" {
			t.Errorf("notification title = %q", n.Title)
		}
	}
}

func TestPipelineStopsOnContextCancel(t *testing.T) {
	src := observation.NewSyntheticSource(observation.SyntheticConfig{
		Name: "live", Width: 32, Height: 32, ObjectValue: 255, ObjectSize: 2,
		StartX: 2, StartY: 16, StepX: 3, Interval: 5 * time.Millisecond,
	})
	det := detection.NewMotionDetector()
	cb := &captureBus{}
	p := New(src, det, cb, 4)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	select {
	case err := <-done:
		if err != context.DeadlineExceeded {
			t.Fatalf("Run returned %v, want DeadlineExceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pipeline did not stop after context cancel")
	}
}

// TestAdmitDropsOldest exercises the ring-buffer backpressure directly: with a
// full buffer and no consumer, admitting more frames must evict the oldest
// (latest-wins) and count the drops.
func TestAdmitDropsOldest(t *testing.T) {
	p := New(nil, nil, nil, 2)
	ring := make(chan observation.Frame, 2)

	for i := int64(0); i < 5; i++ {
		p.admit(ring, observation.Frame{Seq: i})
	}

	if p.framesDropped != 3 {
		t.Errorf("framesDropped = %d, want 3", p.framesDropped)
	}
	if len(ring) != 2 {
		t.Fatalf("ring len = %d, want 2", len(ring))
	}
	first := <-ring
	second := <-ring
	if first.Seq != 3 || second.Seq != 4 {
		t.Errorf("ring retained seqs [%d %d], want [3 4]", first.Seq, second.Seq)
	}
}
