// Package detection turns frames into candidate events using cheap, rule-based
// image analysis. It is the "trigger" stage of the pipeline (ADR-007,
// Section 16): expensive classification/matching runs only on what this flags,
// never on every frame. No catalogue, satellite, or ML knowledge lives here.
package detection

import (
	"image"
	"time"

	"github.com/paulo5/astro-notifier/internal/observation"
)

// Candidate is a rule-based detection: a region of significant inter-frame
// change. It carries enough features for later classification/matching without
// asserting what the object is.
type Candidate struct {
	Seq       int64
	Timestamp time.Time
	CentroidX float64         // intensity-agnostic centroid of changed pixels
	CentroidY float64         //
	Area      int             // number of pixels whose change exceeded threshold
	MeanDelta float64         // mean luminance change over those pixels
	BBox      image.Rectangle // bounding box of the changed region
}

// MotionDetector finds motion by frame differencing: it compares each frame to
// the previous one, thresholds the absolute luminance delta per pixel, and
// reports a Candidate when enough pixels changed.
//
// It is intentionally stateful (it holds the previous frame) and is NOT safe
// for concurrent use: one detector instance belongs to one capture stream.
type MotionDetector struct {
	pixelThreshold int // per-pixel |Δluminance| (0–255) to count as "changed"
	minArea        int // minimum changed pixels to emit a Candidate
	prev           *image.Gray
}

// Option configures a MotionDetector.
type Option func(*MotionDetector)

// WithPixelThreshold sets the per-pixel luminance-delta threshold (0–255).
func WithPixelThreshold(t int) Option {
	return func(d *MotionDetector) { d.pixelThreshold = t }
}

// WithMinArea sets the minimum number of changed pixels needed to emit a
// Candidate — the primary knob for suppressing sensor-noise false positives.
func WithMinArea(a int) Option {
	return func(d *MotionDetector) { d.minArea = a }
}

// NewMotionDetector builds a detector with sane defaults (threshold 40/255,
// minArea 6 px), overridable via options.
func NewMotionDetector(opts ...Option) *MotionDetector {
	d := &MotionDetector{pixelThreshold: 40, minArea: 6}
	for _, o := range opts {
		o(d)
	}
	return d
}

// OnFrame ingests one frame and returns any candidates detected relative to the
// previous frame. The first frame (no predecessor) and any frame whose
// dimensions differ from its predecessor only update internal state and yield
// nothing — they re-baseline the difference rather than report spurious motion.
func (d *MotionDetector) OnFrame(f observation.Frame) []Candidate {
	cur := f.Img
	if cur == nil {
		return nil
	}
	prev := d.prev
	d.prev = cur
	if prev == nil || prev.Bounds() != cur.Bounds() {
		return nil
	}

	b := cur.Bounds()
	var (
		count    int
		sumX     int
		sumY     int
		sumDelta float64
	)
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X, b.Min.Y

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			delta := int(cur.GrayAt(x, y).Y) - int(prev.GrayAt(x, y).Y)
			if delta < 0 {
				delta = -delta
			}
			if delta < d.pixelThreshold {
				continue
			}
			count++
			sumX += x
			sumY += y
			sumDelta += float64(delta)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}

	if count < d.minArea {
		return nil
	}
	return []Candidate{{
		Seq:       f.Seq,
		Timestamp: f.Timestamp,
		CentroidX: float64(sumX) / float64(count),
		CentroidY: float64(sumY) / float64(count),
		Area:      count,
		MeanDelta: sumDelta / float64(count),
		BBox:      image.Rect(minX, minY, maxX+1, maxY+1),
	}}
}
