package detection

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/paulo5/astro-notifier/internal/observation"
)

func grayFrame(seq int64, w, h int, draw func(*image.Gray)) observation.Frame {
	img := image.NewGray(image.Rect(0, 0, w, h))
	if draw != nil {
		draw(img)
	}
	return observation.Frame{Seq: seq, Timestamp: time.Unix(seq, 0), Img: img}
}

func fill(img *image.Gray, v uint8) {
	for i := range img.Pix {
		img.Pix[i] = v
	}
}

func disc(img *image.Gray, cx, cy, r int, v uint8) {
	b := img.Bounds()
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
				continue
			}
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) > r*r {
				continue
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
}

func TestFirstFrameYieldsNothing(t *testing.T) {
	d := NewMotionDetector()
	if got := d.OnFrame(grayFrame(0, 16, 16, nil)); got != nil {
		t.Fatalf("first frame returned %v, want nil", got)
	}
}

func TestStaticSceneYieldsNothing(t *testing.T) {
	d := NewMotionDetector()
	d.OnFrame(grayFrame(0, 16, 16, func(img *image.Gray) { fill(img, 30) }))
	if got := d.OnFrame(grayFrame(1, 16, 16, func(img *image.Gray) { fill(img, 30) })); got != nil {
		t.Fatalf("identical frames returned %v, want nil", got)
	}
}

func TestMotionProducesCandidate(t *testing.T) {
	d := NewMotionDetector(WithPixelThreshold(40), WithMinArea(3))

	// Frame 0: dark. Frame 1: a bright disc appears near (10,6).
	d.OnFrame(grayFrame(0, 32, 32, func(img *image.Gray) { fill(img, 10) }))
	cands := d.OnFrame(grayFrame(1, 32, 32, func(img *image.Gray) {
		fill(img, 10)
		disc(img, 10, 6, 2, 250)
	}))

	if len(cands) != 1 {
		t.Fatalf("got %d candidates, want 1", len(cands))
	}
	c := cands[0]
	if c.Seq != 1 {
		t.Errorf("seq = %d, want 1", c.Seq)
	}
	if c.Area < 3 {
		t.Errorf("area = %d, want >= 3", c.Area)
	}
	if c.CentroidX < 8 || c.CentroidX > 12 || c.CentroidY < 4 || c.CentroidY > 8 {
		t.Errorf("centroid = (%.1f, %.1f), want near (10, 6)", c.CentroidX, c.CentroidY)
	}
	if c.MeanDelta < 40 {
		t.Errorf("mean delta = %.1f, want >= threshold", c.MeanDelta)
	}
	if c.BBox.Empty() || !c.BBox.In(image.Rect(0, 0, 32, 32)) {
		t.Errorf("bbox = %v", c.BBox)
	}
}

func TestSubThresholdMotionSuppressed(t *testing.T) {
	// A single changed pixel with minArea=6 must not fire.
	d := NewMotionDetector(WithPixelThreshold(40), WithMinArea(6))
	d.OnFrame(grayFrame(0, 16, 16, func(img *image.Gray) { fill(img, 10) }))
	cands := d.OnFrame(grayFrame(1, 16, 16, func(img *image.Gray) {
		fill(img, 10)
		img.SetGray(5, 5, color.Gray{Y: 255})
	}))
	if cands != nil {
		t.Fatalf("single-pixel change returned %v, want nil", cands)
	}
}

func TestDimensionChangeRebaselines(t *testing.T) {
	d := NewMotionDetector()
	d.OnFrame(grayFrame(0, 16, 16, func(img *image.Gray) { fill(img, 10) }))
	// Different size: re-baseline and yield nothing even though content differs.
	if got := d.OnFrame(grayFrame(1, 8, 8, func(img *image.Gray) { fill(img, 200) })); got != nil {
		t.Fatalf("dimension change returned %v, want nil", got)
	}
}
