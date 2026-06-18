// Package pipeline wires the capture → detect → publish spine for a single
// frame source. It is the heart of the platform's concurrency design
// (Section 15): capture must never block on detection, so frames flow through a
// bounded ring buffer that drops the OLDEST frame when full (latest-wins). A
// slow detector therefore degrades detection (dropped frames, counted) but can
// never stall the camera.
package pipeline

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/paulo5/astro-notifier/internal/detection"
	"github.com/paulo5/astro-notifier/internal/models"
	"github.com/paulo5/astro-notifier/internal/observation"
)

// Publisher is the subset of the event bus the pipeline depends on. Keeping it
// minimal lets tests inject a fake and keeps the pipeline decoupled from the
// concrete bus implementation.
type Publisher interface {
	Publish(ctx context.Context, n models.Notification) (dropped int)
}

// Stats is a snapshot of pipeline counters, suitable for logging/metrics.
type Stats struct {
	FramesCaptured int64
	FramesDropped  int64
	Candidates     int64
}

// Pipeline runs detection over one frame source, publishing each candidate as a
// notification on the bus.
type Pipeline struct {
	source   observation.Source
	detector *detection.MotionDetector
	bus      Publisher
	bufSize  int

	framesCaptured int64
	framesDropped  int64
	candidates     int64
}

// New builds a pipeline. bufSize is the ring-buffer capacity between capture and
// detection; it is clamped to a minimum of 1.
func New(src observation.Source, det *detection.MotionDetector, b Publisher, bufSize int) *Pipeline {
	if bufSize < 1 {
		bufSize = 1
	}
	return &Pipeline{source: src, detector: det, bus: b, bufSize: bufSize}
}

// Run starts capture and detection and blocks until the source is exhausted or
// ctx is cancelled, then returns ctx.Err() (nil on a clean source-exhausted
// stop). It is safe to call once per Pipeline.
func (p *Pipeline) Run(ctx context.Context) error {
	frames, err := p.source.Frames(ctx)
	if err != nil {
		return fmt.Errorf("start frame source: %w", err)
	}
	name := p.source.Info().Name
	ring := make(chan observation.Frame, p.bufSize)

	var wg sync.WaitGroup
	wg.Add(1)
	// Capture goroutine: pull from the source into the ring, dropping the
	// oldest frame on overflow so capture never blocks on detection.
	go func() {
		defer wg.Done()
		defer close(ring)
		for {
			select {
			case <-ctx.Done():
				return
			case f, ok := <-frames:
				if !ok {
					return
				}
				atomic.AddInt64(&p.framesCaptured, 1)
				p.admit(ring, f)
			}
		}
	}()

	// Detection runs in the calling goroutine until the ring closes.
	for f := range ring {
		for _, c := range p.detector.OnFrame(f) {
			atomic.AddInt64(&p.candidates, 1)
			p.bus.Publish(ctx, candidateNotification(name, c))
		}
	}
	wg.Wait()
	return ctx.Err()
}

// admit places f into ring, evicting the oldest frame if the buffer is full.
// The single capture goroutine is the only sender, so the post-eviction send
// cannot block.
func (p *Pipeline) admit(ring chan observation.Frame, f observation.Frame) {
	select {
	case ring <- f:
		return
	default:
	}
	// Full: evict the oldest to make room for the newest (latest-wins).
	select {
	case <-ring:
		atomic.AddInt64(&p.framesDropped, 1)
	default:
		// A concurrent detector receive already freed a slot.
	}
	select {
	case ring <- f:
	default:
		atomic.AddInt64(&p.framesDropped, 1)
	}
}

// Stats returns a snapshot of the pipeline's counters.
func (p *Pipeline) Stats() Stats {
	return Stats{
		FramesCaptured: atomic.LoadInt64(&p.framesCaptured),
		FramesDropped:  atomic.LoadInt64(&p.framesDropped),
		Candidates:     atomic.LoadInt64(&p.candidates),
	}
}

// candidateNotification renders a detection Candidate as a bus notification so
// it flows to the same delivery + recording consumers as every other source.
func candidateNotification(source string, c detection.Candidate) models.Notification {
	return models.Notification{
		Title:  "Motion detected",
		Source: "observation/" + source,
		Message: fmt.Sprintf("frame #%d at %s — %d px changed near (%.0f, %.0f), mean Δ%.0f",
			c.Seq, c.Timestamp.Format("15:04:05"), c.Area, c.CentroidX, c.CentroidY, c.MeanDelta),
	}
}
