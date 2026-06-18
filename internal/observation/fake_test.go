package observation

import (
	"context"
	"image"
	"testing"
	"time"
)

func brightPixels(img *image.Gray, threshold uint8) int {
	n := 0
	for _, v := range img.Pix {
		if v >= threshold {
			n++
		}
	}
	return n
}

func TestGenerateSequenceMovesObject(t *testing.T) {
	cfg := SyntheticConfig{
		Name: "synthetic", Width: 64, Height: 64, NumFrames: 5,
		ObjectValue: 255, ObjectSize: 3, StartX: 5, StartY: 5, StepX: 4, StepY: 0,
		Start: time.Date(2026, 6, 16, 22, 0, 0, 0, time.UTC), Interval: 100 * time.Millisecond,
	}
	frames := GenerateSequence(cfg)
	if len(frames) != cfg.NumFrames {
		t.Fatalf("len = %d, want %d", len(frames), cfg.NumFrames)
	}

	for i, f := range frames {
		if f.Seq != int64(i) {
			t.Errorf("frame %d seq = %d", i, f.Seq)
		}
		if f.Img.Bounds() != image.Rect(0, 0, 64, 64) {
			t.Errorf("frame %d bounds = %v", i, f.Img.Bounds())
		}
		if got := brightPixels(f.Img, 255); got == 0 {
			t.Errorf("frame %d has no bright object", i)
		}
		wantTS := cfg.Start.Add(time.Duration(i) * 100 * time.Millisecond)
		if !f.Timestamp.Equal(wantTS) {
			t.Errorf("frame %d ts = %v, want %v", i, f.Timestamp, wantTS)
		}
	}

	// The object should have moved: frame 0 and the last frame differ.
	if framesEqual(frames[0].Img, frames[len(frames)-1].Img) {
		t.Error("object did not move across the sequence")
	}
}

func framesEqual(a, b *image.Gray) bool {
	if len(a.Pix) != len(b.Pix) {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}

func TestReplayEmitsInOrderAndCloses(t *testing.T) {
	frames := GenerateSequence(SyntheticConfig{
		Name: "r", Width: 16, Height: 16, NumFrames: 3,
		ObjectValue: 200, ObjectSize: 1, StartX: 2, StartY: 2, StepX: 2,
	})
	src := NewReplay("r", frames)

	if got := src.Info(); got.Name != "r" || got.Width != 16 || got.Height != 16 {
		t.Fatalf("Info = %+v", got)
	}

	ch, err := src.Frames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for f := range ch {
		got = append(got, f.Seq)
	}
	if len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("seqs = %v, want [0 1 2]", got)
	}
}

func TestReplayStopsOnContextCancel(t *testing.T) {
	frames := GenerateSequence(SyntheticConfig{Name: "r", Width: 8, Height: 8, NumFrames: 100, ObjectValue: 100, ObjectSize: 1})
	src := NewReplay("r", frames)

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := src.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	<-ch     // consume one
	cancel() // then cancel
	// Drain whatever is in flight; the channel must close, not hang.
	done := make(chan struct{})
	go func() {
		for range ch {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Frames channel did not close after cancel")
	}
}

func TestSyntheticSourcePacesAndCancels(t *testing.T) {
	src := NewSyntheticSource(SyntheticConfig{
		Name: "live", Width: 32, Height: 32, ObjectValue: 255, ObjectSize: 2,
		StartX: 2, StartY: 16, StepX: 3, Interval: 5 * time.Millisecond,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	ch, err := src.Frames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	var lastSeq int64 = -1
	for f := range ch {
		if f.Seq <= lastSeq {
			t.Errorf("seq not monotonic: %d after %d", f.Seq, lastSeq)
		}
		lastSeq = f.Seq
		n++
	}
	if n == 0 {
		t.Fatal("synthetic source produced no frames")
	}
}
