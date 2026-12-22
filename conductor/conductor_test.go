package conductor_test

import (
	"testing"

	"github.com/vibrantgio/effects/conductor"
	"github.com/vibrantgio/effects/tween"
)

func TestStaggeredListRevealPhaseLocked(t *testing.T) {
	const (
		N = 5  // rows
		D = 30 // tween duration in frames per row
		S = 8  // stagger delay (frames) between consecutive rows
	)
	cond := conductor.New()
	rows := make([]tween.Tween[float64], N)
	for i := range rows {
		rows[i] = tween.Tween[float64]{
			From: 0, To: 1, Frames: D, Lerp: tween.LerpFloat64,
		}
	}

	total := (N-1)*S + D + 10 // last row needs (N-1)*S + D frames; +10 settle margin

	snap := func() []float64 {
		row := make([]float64, N)
		for i := range rows {
			row[i] = rows[i].At(cond.Local(i * S))
		}
		return row
	}

	snapshots := make([][]float64, total+1)
	snapshots[0] = snap()
	for k := 1; k <= total; k++ {
		cond.Tick()
		snapshots[k] = snap()
	}

	for i := range rows {
		for f := 0; f <= i*S; f++ {
			if got := snapshots[f][i]; got != 0 {
				t.Errorf("stagger: row[%d] at frame %d = %v, want 0 (still pre-stagger; offset=%d)",
					i, f, got, i*S)
			}
		}
	}

	for f := 0; f <= total; f++ {
		for i := 0; i < N; i++ {
			for j := i + 1; j < N; j++ {
				shift := (j - i) * S
				if f < shift {
					continue
				}
				ref := snapshots[f-shift][i]
				got := snapshots[f][j]
				if got != ref {
					t.Errorf("phase-lock: row[%d] at frame %d = %v, want row[%d] at frame %d = %v (shift=%d)",
						j, f, got, i, f-shift, ref, shift)
				}
			}
		}
	}

	for i := range rows {
		if got := snapshots[total][i]; got != 1 {
			t.Errorf("settling: row[%d] at final frame %d = %v, want 1 (To)", i, total, got)
		}
	}

	for i := range rows {
		if got := snapshots[0][i]; got != 0 {
			t.Errorf("initial: row[%d] at frame 0 = %v, want 0 (no Tick yet)", i, got)
		}
	}
}

func TestNewIsAtFrameZero(t *testing.T) {
	c := conductor.New()
	if got := c.Frame(); got != 0 {
		t.Errorf("New().Frame() = %d, want 0", got)
	}
}

func TestTickAdvancesFrame(t *testing.T) {
	c := conductor.New()
	for want := 1; want <= 10; want++ {
		c.Tick()
		if got := c.Frame(); got != want {
			t.Errorf("after %d Tick calls, Frame() = %d, want %d", want, got, want)
		}
	}
}

func TestLocalBeforeOffset(t *testing.T) {
	c := conductor.New()
	for range 4 {
		c.Tick()
	}
	if got := c.Local(5); got != 0 {
		t.Errorf("Local(5) at frame 4 = %d, want 0 (still pre-stagger)", got)
	}
	c.Tick() // frame=5, == offset
	if got := c.Local(5); got != 0 {
		t.Errorf("Local(5) at frame 5 = %d, want 0 (slot opens at frame > offset)", got)
	}
}

func TestLocalAtAndAfterOffset(t *testing.T) {
	c := conductor.New()
	for range 8 {
		c.Tick()
	}
	if got := c.Local(5); got != 3 {
		t.Errorf("Local(5) at frame 8 = %d, want 3", got)
	}
	if got := c.Local(0); got != 8 {
		t.Errorf("Local(0) at frame 8 = %d, want 8 (offset 0 means no stagger)", got)
	}
}

func TestLocalZeroOffsetTracksFrame(t *testing.T) {
	c := conductor.New()
	for k := range 30 {
		if got, want := c.Local(0), k; got != want {
			t.Errorf("Local(0) at frame %d = %d, want %d", k, got, want)
		}
		c.Tick()
	}
}
