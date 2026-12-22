package glow_test

// The blur-based glow prototype is test-only on purpose: nothing here
// ships as API.

import (
	"flag"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/effects/blur"
	glow "github.com/vibrantgio/effects/glow"
)

var blurglowDump = flag.String("blurglow.dump", "", "directory to write blur-vs-gradient comparison PNGs")

// The gradient fades to zero at exactly Radius; a Gaussian-blurred step
// edge decays to ~2% at 2σ, so σ = Radius/2 matches the visible extents.
func blurSigma(radius int) float64 { return float64(radius) / 2 }

// The colour planes hold the spread colour over the whole image, not just
// the shape: effects/blur blurs straight-alpha channels independently, so
// blurring a coloured shape over transparent black would bleed black into
// the spread and dim it to roughly alpha². Uniform colour planes make the
// straight-alpha blur premultiplied-correct for this single-colour
// source.
func rasterSpreadShape(dst *image.NRGBA, bounds image.Rectangle, opts glow.Options) {
	inner := opts.Color
	intensity := opts.Intensity
	if intensity > 1 {
		intensity = 1
	}
	inner.A = uint8(float64(opts.Color.A)*intensity + 0.5)
	w := dst.Rect.Dx()
	for y := 0; y < dst.Rect.Dy(); y++ {
		row := dst.Pix[y*dst.Stride : y*dst.Stride+w*4]
		inShape := y >= bounds.Min.Y && y < bounds.Max.Y
		for x := 0; x < w; x++ {
			row[x*4+0] = inner.R
			row[x*4+1] = inner.G
			row[x*4+2] = inner.B
			if inShape && x >= bounds.Min.X && x < bounds.Max.X {
				row[x*4+3] = inner.A
			} else {
				row[x*4+3] = 0
			}
		}
	}
}

// The NRGBA buffer is caller-owned and reused across frames. The ImageOp
// conversion (NewImageOp copies NRGBA into a fresh premultiplied RGBA) is
// part of the honest per-frame cost, as is the GPU texture upload it
// implies.
func blurSpread(buf *image.NRGBA, bounds image.Rectangle, opts glow.Options, blurrer *blur.Blurrer) paint.ImageOp {
	rasterSpreadShape(buf, bounds, opts)
	blurrer.Gaussian(buf, buf, blurSigma(opts.Radius))
	return paint.NewImageOp(buf)
}

// The black foreground rect on top covers the blur's inward bleed.
func blurScene(imgOp paint.ImageOp, bounds image.Rectangle) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
		imgOp.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		paint.FillShape(gtx.Ops, fgColor, clip.Rect(bounds).Op())
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

// 0 is the dark background, 1 a fully opaque white spread.
func frac(r uint8) float64 {
	return (float64(r) - float64(bgColor.R)) / (255 - float64(bgColor.R))
}

// Index d is d pixels outside bounds.
func edgeProfile(img *image.RGBA, bounds image.Rectangle, n int) []float64 {
	y := (bounds.Min.Y + bounds.Max.Y) / 2
	p := make([]float64, n)
	for d := 0; d < n; d++ {
		off := img.PixOffset(bounds.Max.X+d, y)
		p[d] = frac(img.Pix[off])
	}
	return p
}

// Index d is Euclidean distance d from the corner.
func cornerProfile(img *image.RGBA, bounds image.Rectangle, n int) []float64 {
	p := make([]float64, n)
	for d := 0; d < n; d++ {
		step := int(math.Round(float64(d) / math.Sqrt2))
		off := img.PixOffset(bounds.Max.X+step, bounds.Max.Y+step)
		p[d] = frac(img.Pix[off])
	}
	return p
}

func TestBlurGlowFalloffComparison(t *testing.T) {
	opts := glow.Options{Color: spreadColor, Radius: spreadRadius, Intensity: 1}

	gradImg := golden.Capture(t, frameSize, scene(spreadBounds, opts))
	buf := image.NewNRGBA(image.Rectangle{Max: frameSize})
	var blurrer blur.Blurrer
	imgOp := blurSpread(buf, spreadBounds, opts, &blurrer)
	blurImg := golden.Capture(t, frameSize, blurScene(imgOp, spreadBounds))

	const n = spreadRadius + 5
	gradEdge := edgeProfile(gradImg, spreadBounds, n)
	gradCorner := cornerProfile(gradImg, spreadBounds, n)
	blurEdge := edgeProfile(blurImg, spreadBounds, n)
	blurCorner := cornerProfile(blurImg, spreadBounds, n)

	t.Logf("spread coverage by distance outside bounds (R=%d, sigma=%.1f):", spreadRadius, blurSigma(spreadRadius))
	t.Logf("%4s  %-10s %-10s  %-10s %-10s", "d", "grad-edge", "grad-45deg", "blur-edge", "blur-45deg")
	for d := 0; d < n; d += 2 {
		t.Logf("%4d  %-10.3f %-10.3f  %-10.3f %-10.3f", d, gradEdge[d], gradCorner[d], blurEdge[d], blurCorner[d])
	}

	if gradEdge[0] < 0.9 {
		t.Errorf("gradient inner edge coverage = %.3f, want >= 0.9", gradEdge[0])
	}
	if blurEdge[0] > 0.6 || blurEdge[0] < 0.3 {
		t.Errorf("blur inner edge coverage = %.3f, want ~0.5 (step edge halves under blur)", blurEdge[0])
	}

	d75 := spreadRadius * 3 / 4
	if gradCorner[d75] > 0.03 {
		t.Errorf("gradient 45° coverage at 0.75R = %.3f, want ~0 (corner stop at R/√2)", gradCorner[d75])
	}
	if gap := gradEdge[d75] - gradCorner[d75]; gap < 0.3 {
		t.Errorf("gradient corner-vs-edge gap at 0.75R = %.3f, want >= 0.3 (the corner cliff)", gap)
	}
	if gap := math.Abs(blurEdge[d75] - blurCorner[d75]); gap > 0.1 {
		t.Errorf("blur corner-vs-edge gap at 0.75R = %.3f, want < 0.1 (smooth falloff)", gap)
	}

	// 1-byte antialiasing slack.
	const slack = 1.5 / 255
	for d := 1; d < n; d++ {
		if blurEdge[d] > blurEdge[d-1]+slack {
			t.Errorf("blur edge profile rises at d=%d: %.3f -> %.3f", d, blurEdge[d-1], blurEdge[d])
		}
		if blurCorner[d] > blurCorner[d-1]+slack {
			t.Errorf("blur 45° profile rises at d=%d: %.3f -> %.3f", d, blurCorner[d-1], blurCorner[d])
		}
	}

	if *blurglowDump != "" {
		dumpComparison(t, gradImg, blurImg)
	}
}

// The 3×-parameter pair (R=48) makes the corner difference easy to see.
func dumpComparison(t *testing.T, gradImg, blurImg *image.RGBA) {
	t.Helper()
	if err := os.MkdirAll(*blurglowDump, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", *blurglowDump, err)
	}
	save := func(name string, img *image.RGBA) {
		path := filepath.Join(*blurglowDump, name)
		if err := golden.Save(path, img); err != nil {
			t.Fatalf("save %s: %v", path, err)
		}
	}
	save("gradient-spread.png", gradImg)
	save("blur-spread.png", blurImg)

	big := image.Pt(3*frameW, 3*frameH)
	bigBounds := image.Rect(3*boundsX0, 3*boundsY0, 3*boundsX1, 3*boundsY1)
	bigOpts := glow.Options{Color: spreadColor, Radius: 3 * spreadRadius, Intensity: 1}
	save("gradient-spread-3x.png", golden.Capture(t, big, scene(bigBounds, bigOpts)))
	buf := image.NewNRGBA(image.Rectangle{Max: big})
	var blurrer blur.Blurrer
	save("blur-spread-3x.png", golden.Capture(t, big, blurScene(blurSpread(buf, bigBounds, bigOpts, &blurrer), bigBounds)))
}

// The animated glow is the deciding case: Radius or Intensity change
// every frame, so any (shape params → blurred image) cache misses by
// construction and the full prototype pipeline runs per frame. The
// gradient path's per-frame cost is op construction alone.

func BenchmarkGradientSpreadOps(b *testing.B) {
	var ops op.Ops
	gtx := layout.Context{Constraints: layout.Exact(frameSize), Ops: &ops}
	opts := glow.Options{Color: spreadColor, Radius: spreadRadius, Intensity: 1}
	b.ReportAllocs()
	for b.Loop() {
		ops.Reset()
		glow.Spread(gtx, spreadBounds, opts)
	}
}

// The GPU texture upload each fresh ImageOp implies at draw time is on
// top of this cost and not measured here.
func benchmarkBlurSpreadRaster(b *testing.B, bw, bh, radius int) {
	frame := image.Pt(bw+2*radius, bh+2*radius)
	bounds := image.Rect(radius, radius, radius+bw, radius+bh)
	opts := glow.Options{Color: spreadColor, Radius: radius, Intensity: 1}
	buf := image.NewNRGBA(image.Rectangle{Max: frame})
	var blurrer blur.Blurrer
	b.ReportAllocs()
	for b.Loop() {
		blurSpread(buf, bounds, opts, &blurrer)
	}
}

// Button-sized glow: 100×40 shape, radius 16 (image 132×72).
func BenchmarkBlurSpreadRaster132x72(b *testing.B) { benchmarkBlurSpreadRaster(b, 100, 40, 16) }

// Card-sized glow: 300×96 shape, radius 24 (image 348×144).
func BenchmarkBlurSpreadRaster348x144(b *testing.B) { benchmarkBlurSpreadRaster(b, 300, 96, 24) }

// An arbitrary clip-path glow needs its shape rendered by the GPU through
// blur.Backdrop (headless render + readback + blur), not a CPU raster of
// a rectangle. Divisor 1: at button sizes there is nothing to downscale.
func BenchmarkBlurSpreadBackdrop132x72(b *testing.B) {
	if !blur.Available() {
		b.Skip("headless rendering not supported")
	}
	frame := image.Pt(132, 72)
	bounds := image.Rect(16, 16, 116, 56)
	inner := spreadColor
	layer := func(ops *op.Ops) {
		paint.FillShape(ops, inner, clip.Rect(bounds).Op())
	}
	var bd blur.Backdrop
	defer bd.Release()
	b.ReportAllocs()
	for b.Loop() {
		if err := bd.Update(layer, frame, blurSigma(16), blur.WithDivisor(1)); err != nil {
			b.Fatal(err)
		}
	}
}

// Headless Frame() timing stands in for the compositor's: the same GPU
// work, minus presentation.
func benchmarkAnimatedFrame(b *testing.B, build func(ops *op.Ops)) {
	w, err := headless.NewWindow(frameW, frameH)
	if err != nil {
		b.Skipf("headless rendering not supported: %v", err)
	}
	defer w.Release()
	var ops op.Ops
	b.ReportAllocs()
	for b.Loop() {
		ops.Reset()
		build(&ops)
		if err := w.Frame(&ops); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGradientSpreadAnimatedFrame(b *testing.B) {
	opts := glow.Options{Color: spreadColor, Radius: spreadRadius, Intensity: 1}
	benchmarkAnimatedFrame(b, func(ops *op.Ops) {
		gtx := layout.Context{Constraints: layout.Exact(frameSize), Ops: ops}
		scene(spreadBounds, opts)(gtx)
	})
}

func BenchmarkBlurSpreadAnimatedFrame(b *testing.B) {
	opts := glow.Options{Color: spreadColor, Radius: spreadRadius, Intensity: 1}
	buf := image.NewNRGBA(image.Rectangle{Max: frameSize})
	var blurrer blur.Blurrer
	benchmarkAnimatedFrame(b, func(ops *op.Ops) {
		gtx := layout.Context{Constraints: layout.Exact(frameSize), Ops: ops}
		blurScene(blurSpread(buf, spreadBounds, opts, &blurrer), spreadBounds)(gtx)
	})
}
