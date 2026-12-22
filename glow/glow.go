// Measured spread coverage over a dark background at Radius 16 (0 =
// background, 1 = opaque spread): at 0.75·Radius the gradients read 0.43
// along an edge normal but 0.00 along the 45° diagonal, where a Gaussian
// blur reads a consistent 0.02/0.005. The corner tiles' far stop sits at
// Radius/√2, so the diagonal falloff dies at about 0.71·Radius with a C0
// kink, an octagonal rim that grows more obvious with Radius.
//
// A blur-based glow costs 0.2–0.8 ms of events-goroutine CPU plus an
// image-sized allocation and a texture upload per glow per frame, against
// the gradient path's ~0.5 µs of op recording (ten-core Apple Silicon,
// darwin/arm64, go test -bench). The prototype, the falloff comparison
// and the benchmarks are in blurglow_test.go.
//
// Blurring is also not a drop-in: blurring a step edge halves it, so a
// blur spread's inner rim renders at 0.39 coverage where the gradients
// render 0.99. A replacement would need intensity compensation or
// pre-blur shape dilation.
package glow

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

type Options struct {
	// The alpha channel scales the inner-edge alpha: pass alpha 255 for a
	// fully opaque inner edge and dim it with [Options.Intensity].
	Color color.NRGBA

	// Zero or negative draws no spread. Radius is in pixels, not dp: convert
	// with gtx.Dp first if the spread should look the same at both densities.
	Radius int

	// In [0, 1]: <= 0 draws no spread, and a value > 1 is treated as 1.
	Intensity float64
}

// The interior of bounds is never touched: a caller that wants the spread
// beneath a foreground shape calls Spread first and then draws the shape
// on top.
func Spread(gtx layout.Context, bounds image.Rectangle, opts Options) {
	if opts.Radius <= 0 || opts.Intensity <= 0 {
		return
	}
	intensity := opts.Intensity
	if intensity > 1 {
		intensity = 1
	}

	inner := opts.Color
	inner.A = uint8(float64(opts.Color.A)*intensity + 0.5)
	outer := opts.Color
	outer.A = 0

	r := opts.Radius
	bMin, bMax := bounds.Min, bounds.Max

	// The inner stop sits flush with the bounds edge so the row immediately
	// outside bounds renders at near-peak alpha.
	fillTile(gtx,
		image.Rect(bMin.X, bMin.Y-r, bMax.X, bMin.Y),
		f32.Pt(0, float32(bMin.Y-r)), outer,
		f32.Pt(0, float32(bMin.Y)), inner,
	)
	fillTile(gtx,
		image.Rect(bMin.X, bMax.Y, bMax.X, bMax.Y+r),
		f32.Pt(0, float32(bMax.Y)), inner,
		f32.Pt(0, float32(bMax.Y+r)), outer,
	)
	fillTile(gtx,
		image.Rect(bMin.X-r, bMin.Y, bMin.X, bMax.Y),
		f32.Pt(float32(bMin.X-r), 0), outer,
		f32.Pt(float32(bMin.X), 0), inner,
	)
	fillTile(gtx,
		image.Rect(bMax.X, bMin.Y, bMax.X+r, bMax.Y),
		f32.Pt(float32(bMax.X), 0), inner,
		f32.Pt(float32(bMax.X+r), 0), outer,
	)

	// The outer stop at (r/2, r/2) from the inner corner makes the corner's
	// alpha equal the edge tiles' alpha along both shared edges, so no seam
	// shows.
	h := float32(r) / 2
	fillTile(gtx,
		image.Rect(bMin.X-r, bMin.Y-r, bMin.X, bMin.Y),
		f32.Pt(float32(bMin.X)-h, float32(bMin.Y)-h), outer,
		f32.Pt(float32(bMin.X), float32(bMin.Y)), inner,
	)
	fillTile(gtx,
		image.Rect(bMax.X, bMin.Y-r, bMax.X+r, bMin.Y),
		f32.Pt(float32(bMax.X), float32(bMin.Y)), inner,
		f32.Pt(float32(bMax.X)+h, float32(bMin.Y)-h), outer,
	)
	fillTile(gtx,
		image.Rect(bMin.X-r, bMax.Y, bMin.X, bMax.Y+r),
		f32.Pt(float32(bMin.X)-h, float32(bMax.Y)+h), outer,
		f32.Pt(float32(bMin.X), float32(bMax.Y)), inner,
	)
	fillTile(gtx,
		image.Rect(bMax.X, bMax.Y, bMax.X+r, bMax.Y+r),
		f32.Pt(float32(bMax.X), float32(bMax.Y)), inner,
		f32.Pt(float32(bMax.X)+h, float32(bMax.Y)+h), outer,
	)
}

func fillTile(gtx layout.Context, rect image.Rectangle, stop1 f32.Point, c1 color.NRGBA, stop2 f32.Point, c2 color.NRGBA) {
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return
	}
	defer clip.Rect(rect).Push(gtx.Ops).Pop()
	paint.LinearGradientOp{
		Stop1:  stop1,
		Color1: c1,
		Stop2:  stop2,
		Color2: c2,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
