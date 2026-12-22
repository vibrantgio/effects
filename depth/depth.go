package depth

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/tokens"
)

// 4/3·(√2−1), the cubic-Bézier control-point ratio that best approximates
// a quarter circle.
const bezierCircle = 0.55228475

// radius is in pixels: a caller passes the radius it rounds its
// foreground to, so the interior fill cannot show through the rounding as
// square wedges, and 0 keeps the square geometry. A zero coverage, or a
// reach that rounds to zero pixels at the current metric, paints nothing.
//
// A surface that fades passes sh with its coverage scaled
// ([tokens.DropShadow.WithPeak]), rather than wrapping the call in a
// [paint.PushOpacity] layer.
//
// The falloff is linear in the encoded pixel. Over the sidebar-shadow
// captures of the stored reference, a linear ramp from the peak at the
// pane's edge to zero 24 px out reproduces the captured byte to within
// one 255th at every distance on every channel. No other shape tried does
// better: a square falloff misses 24 of the 29 sampled distances, a
// square-root one 16 and a smoothstep 11, against the linear ramp's 10,
// and every miss in every shape is a single 255th.
func Shadow(gtx layout.Context, bounds image.Rectangle, radius int, sh tokens.DropShadow) {
	extent := gtx.Metric.Dp(unit.Dp(sh.Reach))
	if extent <= 0 || sh.Peak.A == 0 {
		return
	}
	shadow := sh.Peak

	shadowBounds := bounds.Add(image.Pt(0, gtx.Metric.Dp(unit.Dp(sh.Offset))))
	if radius < 0 {
		radius = 0
	}
	if m := min(shadowBounds.Dx(), shadowBounds.Dy()) / 2; radius > m {
		radius = m
	}
	// At and below the floating shadow's 0x13, the coverage fitted to Gio's
	// linear-light blend lands the platform's byte to within one 255th on
	// every surface, the same bound the ramp itself was fitted to.
	inner := shadow
	inner.A = vgcolor.LinearCoverage(shadow.A)
	outer := color.NRGBA{R: shadow.R, G: shadow.G, B: shadow.B}

	// The caller's foreground covers most of the interior; filling it keeps
	// the ring of tiles around it continuous at their inner seam.
	if radius == 0 {
		paint.FillShape(gtx.Ops, inner, clip.Rect(shadowBounds).Op())
	} else {
		paint.FillShape(gtx.Ops, inner, clip.RRect{
			Rect: shadowBounds,
			SE:   radius, SW: radius, NE: radius, NW: radius,
		}.Op(gtx.Ops))
	}

	r := extent
	rho := radius
	bMin, bMax := shadowBounds.Min, shadowBounds.Max

	// The edge bands are shortened by the corner radius so the corner tiles
	// own the rounded ends. The inner stop is flush with the shadow
	// rectangle's edge to match the interior fill at the seam.
	fillTile(gtx,
		image.Rect(bMin.X+rho, bMin.Y-r, bMax.X-rho, bMin.Y),
		f32.Pt(0, float32(bMin.Y-r)), outer,
		f32.Pt(0, float32(bMin.Y)), inner,
	)
	fillTile(gtx,
		image.Rect(bMin.X+rho, bMax.Y, bMax.X-rho, bMax.Y+r),
		f32.Pt(0, float32(bMax.Y)), inner,
		f32.Pt(0, float32(bMax.Y+r)), outer,
	)
	fillTile(gtx,
		image.Rect(bMin.X-r, bMin.Y+rho, bMin.X, bMax.Y-rho),
		f32.Pt(float32(bMin.X-r), 0), outer,
		f32.Pt(float32(bMin.X), 0), inner,
	)
	fillTile(gtx,
		image.Rect(bMax.X, bMin.Y+rho, bMax.X+r, bMax.Y-rho),
		f32.Pt(float32(bMax.X), 0), inner,
		f32.Pt(float32(bMax.X+r), 0), outer,
	)

	// The corner gradient's outer stop sits half the extent past its inner
	// one, so each corner meets the adjacent edge bands at matching alpha
	// along both seams. The rounding shifts the inner stop radius/2 inside
	// the square corner, which keeps the seams continuous once the bands are
	// shortened by radius.
	cornerTile(gtx, image.Pt(bMin.X, bMin.Y), -1, -1, rho, r, inner, outer)
	cornerTile(gtx, image.Pt(bMax.X, bMin.Y), +1, -1, rho, r, inner, outer)
	cornerTile(gtx, image.Pt(bMin.X, bMax.Y), -1, +1, rho, r, inner, outer)
	cornerTile(gtx, image.Pt(bMax.X, bMax.Y), +1, +1, rho, r, inner, outer)
}

// corner is the shadow rectangle's square corner point and sx, sy its
// outward direction (±1 each). With rho > 0 the tile grows inward to the
// (rho+r)-sided square anchored at the corner circle's centre, minus the
// quarter disc the rounded interior already painted, so the shadow has no
// transparent bite at a rounded corner.
//
// Solving the seam constraint against both adjacent shortened edge bands
// gives the inner-stop shift of rho/2, so the ramp is continuous across
// all four seams. The only deviation from an ideal rounded penumbra is a
// slight lightening at the middle of each arc.
func cornerTile(gtx layout.Context, corner image.Point, sx, sy, rho, r int, inner, outer color.NRGBA) {
	h := float32(r) / 2
	fx, fy := float32(sx), float32(sy)
	kx, ky := float32(corner.X), float32(corner.Y)
	s1 := f32.Pt(kx-fx*float32(rho)/2, ky-fy*float32(rho)/2)
	s2 := f32.Pt(s1.X+fx*h, s1.Y+fy*h)

	if rho == 0 {
		fillTile(gtx,
			image.Rectangle{
				Min: corner,
				Max: corner.Add(image.Pt(sx*r, sy*r)),
			}.Canon(),
			s1, inner, s2, outer,
		)
		return
	}

	rf := float32(rho)
	ext := rf + float32(r)
	c := f32.Pt(kx-fx*rf, ky-fy*rf) // corner circle centre
	k := bezierCircle * rf

	var p clip.Path
	p.Begin(gtx.Ops)
	p1 := f32.Pt(c.X+fx*rf, c.Y) // arc end on the horizontal axis through the centre
	p5 := f32.Pt(c.X, c.Y+fy*rf) // arc end on the vertical axis through the centre
	p.MoveTo(p1)
	p.LineTo(f32.Pt(c.X+fx*ext, c.Y))
	p.LineTo(f32.Pt(c.X+fx*ext, c.Y+fy*ext))
	p.LineTo(f32.Pt(c.X, c.Y+fy*ext))
	p.LineTo(p5)
	p.CubeTo(
		f32.Pt(p5.X+fx*k, p5.Y),
		f32.Pt(p1.X, p1.Y+fy*k),
		p1,
	)
	p.Close()
	defer clip.Outline{Path: p.End()}.Op().Push(gtx.Ops).Pop()
	paint.LinearGradientOp{
		Stop1:  s1,
		Color1: inner,
		Stop2:  s2,
		Color2: outer,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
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
