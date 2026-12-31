// Package observation owns frame capture: the Frame value type and the Source
// port that abstracts anything producing frames — a real camera adapter
// (V4L2/libcamera, later), a recorded-clip replayer, or a synthetic generator
// for tests and demos. Detection and the rest of the pipeline depend only on
// this port, never on a concrete capture device.
package observation

import (
	"context"
	"image"
	"time"
)

// Frame is a single captured image plus its capture metadata. Detection works
// on the grayscale luminance plane, so frames are carried as *image.Gray to
// keep the hot path simple and allocation-light (Section 15/16 of the design).
type Frame struct {
	// Seq is a monotonic per-source frame counter (0-based).
	Seq int64
	// Timestamp is when the frame was captured.
	Timestamp time.Time
	// Img is the grayscale image data. May be nil for a malformed frame.
	Img *image.Gray
}

// Bounds returns the frame's pixel rectangle, or the zero rectangle if the
// frame carries no image.
func (f Frame) Bounds() image.Rectangle {
	if f.Img == nil {
		return image.Rectangle{}
	}
	return f.Img.Bounds()
}

// Info reports the static properties of a frame source.
type Info struct {
	Name   string
	Width  int
	Height int
	FPS    float64
}

// Source is the port for frame producers. Implementations stream frames over a
// channel that is closed when the source is exhausted or the context is
// cancelled. A source need not implement backpressure beyond its own buffering;
// admitting/dropping under load is the pipeline's responsibility.
type Source interface {
	// Frames returns a receive-only channel of frames. The channel is closed
	// when the source ends or ctx is cancelled. An error is returned only if
	// the source could not be started at all.
	Frames(ctx context.Context) (<-chan Frame, error)

	// Info reports the source's static properties.
	Info() Info
}
