package tween

import "image/color"

type Tween[T any] struct {
	From, To T
	// Frames must be positive: a zero Frames makes At return From at every
	// index, so the animation silently never starts.
	Frames int
	Lerp   func(from, to T, t float64) T
}

// n is clamped to [0, Frames]: n <= 0 returns From; n >= Frames returns To.
// At panics if Lerp is nil and n is strictly inside the range, so a test
// that samples only the endpoints passes without a Lerp. Tween has no
// constructor to fail in (callers build composite literals), so this is the
// earliest point the missing field can be reported by name.
func (tw Tween[T]) At(n int) T {
	if n <= 0 || tw.Frames <= 0 {
		return tw.From
	}
	if n >= tw.Frames {
		return tw.To
	}
	if tw.Lerp == nil {
		panic("tween: Tween.Lerp is nil: set Lerp when constructing the Tween (e.g. tween.LerpFloat64 or tween.LerpNRGBA)")
	}
	return tw.Lerp(tw.From, tw.To, float64(n)/float64(tw.Frames))
}

// t is clamped to [0, 1].
func LerpFloat64(from, to, t float64) float64 {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	return from + (to-from)*t
}

// t is clamped to [0, 1]. Inputs are treated as straight alpha, with no
// premultiplication and no gamma correction, so a sweep between two
// saturated colours can pass through a duller midpoint than either end.
func LerpNRGBA(from, to color.NRGBA, t float64) color.NRGBA {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	return color.NRGBA{
		R: lerpByte(from.R, to.R, t),
		G: lerpByte(from.G, to.G, t),
		B: lerpByte(from.B, to.B, t),
		A: lerpByte(from.A, to.A, t),
	}
}

// The result is in [min(from,to), max(from,to)] for t in [0,1], so the
// "+0.5 then truncate" round-half-up trick is safe.
func lerpByte(from, to uint8, t float64) uint8 {
	return uint8(float64(from) + (float64(to)-float64(from))*t + 0.5)
}
