package observation

import (
	"context"
	"image"
	"image/color"
	"time"
)

// Replay is a Source that emits a fixed, pre-built sequence of frames in order.
// It is the workhorse for deterministic tests and golden-frame fixtures: feed
// it a known sequence and assert exactly what the detector produces.
type Replay struct {
	name   string
	frames []Frame
}

// NewReplay builds a Replay source from a fixed sequence of frames.
func NewReplay(name string, frames []Frame) *Replay {
	return &Replay{name: name, frames: frames}
}

// Info implements Source.
func (r *Replay) Info() Info {
	info := Info{Name: r.name}
	if len(r.frames) > 0 && r.frames[0].Img != nil {
		b := r.frames[0].Img.Bounds()
		info.Width, info.Height = b.Dx(), b.Dy()
	}
	return info
}

// Frames implements Source. Frames are emitted in order; sending stops early if
// the context is cancelled.
func (r *Replay) Frames(ctx context.Context) (<-chan Frame, error) {
	out := make(chan Frame)
	go func() {
		defer close(out)
		for _, f := range r.frames {
			select {
			case <-ctx.Done():
				return
			case out <- f:
			}
		}
	}()
	return out, nil
}

// SyntheticConfig parameterizes a generated sequence: a single bright object
// moving in a straight line across an otherwise dark field — a stand-in for a
// meteor or satellite streak, useful for demos and for building test fixtures.
type SyntheticConfig struct {
	Name        string
	Width       int
	Height      int
	NumFrames   int           // used by GenerateSequence; ignored by SyntheticSource
	Background  uint8         // base luminance (e.g. a small noise floor)
	ObjectValue uint8         // brightness of the moving object
	ObjectSize  int           // object radius in pixels
	StartX      int           // object centre at step 0
	StartY      int           //
	StepX       int           // per-frame X displacement
	StepY       int           // per-frame Y displacement
	Start       time.Time     // timestamp of step 0
	Interval    time.Duration // time between frames (defaults to 33ms)
}

func (c SyntheticConfig) interval() time.Duration {
	if c.Interval <= 0 {
		return 33 * time.Millisecond
	}
	return c.Interval
}

// renderFrame builds the frame at step i for the given config.
func renderFrame(cfg SyntheticConfig, i int) Frame {
	img := image.NewGray(image.Rect(0, 0, cfg.Width, cfg.Height))
	if cfg.Background > 0 {
		for j := range img.Pix {
			img.Pix[j] = cfg.Background
		}
	}
	cx := cfg.StartX + cfg.StepX*i
	cy := cfg.StartY + cfg.StepY*i
	drawDisc(img, cx, cy, cfg.ObjectSize, cfg.ObjectValue)
	return Frame{
		Seq:       int64(i),
		Timestamp: cfg.Start.Add(time.Duration(i) * cfg.interval()),
		Img:       img,
	}
}

// drawDisc paints a filled disc of value v centred at (cx,cy) with radius r,
// clipped to the image bounds.
func drawDisc(img *image.Gray, cx, cy, r int, v uint8) {
	if r < 0 {
		return
	}
	b := img.Bounds()
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
				continue
			}
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy > r*r {
				continue
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
}

// GenerateSequence renders cfg.NumFrames frames with the object moving linearly.
// It is the deterministic fixture builder used by tests.
func GenerateSequence(cfg SyntheticConfig) []Frame {
	frames := make([]Frame, 0, cfg.NumFrames)
	for i := 0; i < cfg.NumFrames; i++ {
		frames = append(frames, renderFrame(cfg, i))
	}
	return frames
}

// SyntheticSource emits a continuously regenerated moving-object sequence at a
// fixed cadence, looping the object back to the start when it leaves the frame.
// It is meant for live demos of the pipeline without hardware; tests should use
// NewReplay / GenerateSequence for determinism instead.
type SyntheticSource struct {
	cfg SyntheticConfig
}

// NewSyntheticSource builds a paced synthetic frame source.
func NewSyntheticSource(cfg SyntheticConfig) *SyntheticSource {
	return &SyntheticSource{cfg: cfg}
}

// Info implements Source.
func (s *SyntheticSource) Info() Info {
	return Info{
		Name:   s.cfg.Name,
		Width:  s.cfg.Width,
		Height: s.cfg.Height,
		FPS:    float64(time.Second) / float64(s.cfg.interval()),
	}
}

// Frames implements Source, pacing emission at cfg.Interval until ctx is done.
func (s *SyntheticSource) Frames(ctx context.Context) (<-chan Frame, error) {
	out := make(chan Frame)
	go func() {
		defer close(out)
		ticker := time.NewTicker(s.cfg.interval())
		defer ticker.Stop()

		span := s.span() // steps before the object exits and wraps
		for i := 0; ; i++ {
			step := i
			if span > 0 {
				step = i % span
			}
			f := renderFrame(s.cfg, step)
			f.Seq = int64(i) // keep a monotonic seq across wraps
			select {
			case <-ctx.Done():
				return
			case out <- f:
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return out, nil
}

// span estimates how many steps the object stays roughly in-frame before wrap.
func (s *SyntheticSource) span() int {
	stepX, stepY := abs(s.cfg.StepX), abs(s.cfg.StepY)
	step := stepX
	if stepY > step {
		step = stepY
	}
	if step == 0 {
		return 0
	}
	extent := s.cfg.Width
	if s.cfg.Height > extent {
		extent = s.cfg.Height
	}
	return extent/step + 1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
