package blur

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"sync"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/paint"
)

// The zero value is ready to use.
//
// Window creation costs about 1.1 ms, so a Backdrop reallocates its
// window only when the reduced resolution changes. Call
// [Backdrop.Release] when the Backdrop is retired. A Backdrop must not be
// used concurrently.
//
// The window is cleared to transparent and [headless.Window.Screenshot]
// fills the readback with straight-alpha values, but Gio treats the
// *image.RGBA that the op wraps as premultiplied. For a layer that paints
// its background edge to edge the two conventions coincide; a layer that
// leaves uncovered or translucent pixels sees them composited slightly
// darker.
type Backdrop struct {
	win     *headless.Window
	winSize image.Point // reduced size the window was allocated at
	ops     op.Ops
	frame   *image.RGBA
	blurrer Blurrer
	op      paint.ImageOp
	valid   bool

	// Test instrumentation for the window reuse contract.
	winAllocs int
}

// sigma is in full-resolution pixels. layer records its ops at fullSize
// logical coordinates, and Update replays them scaled into the
// reduced-resolution window. An error leaves the Backdrop invalid until a
// later Update succeeds; Update never panics.
func (b *Backdrop) Update(layer func(ops *op.Ops), fullSize image.Point, sigma float64, opts ...Option) error {
	if b == nil {
		return errors.New("blur: Update on a nil Backdrop")
	}
	b.valid = false
	if layer == nil {
		return errors.New("blur: Update with a nil layer")
	}
	if fullSize.X <= 0 || fullSize.Y <= 0 {
		return fmt.Errorf("blur: Update with empty size %v", fullSize)
	}

	var o options
	for _, opt := range opts {
		opt(&o)
	}
	d := o.divisor
	if d < 1 {
		d = DefaultDivisor(sigma)
	}
	reduced := image.Point{X: (fullSize.X + d - 1) / d, Y: (fullSize.Y + d - 1) / d}

	if b.win == nil || b.winSize != reduced {
		if b.win != nil {
			b.win.Release()
			b.win = nil
		}
		w, err := headless.NewWindow(reduced.X, reduced.Y)
		if err != nil {
			return fmt.Errorf("blur: headless rendering unavailable: %w", err)
		}
		b.win = w
		b.winSize = reduced
		b.winAllocs++
	}

	b.ops.Reset()
	scale := f32.Affine2D{}.Scale(f32.Point{}, f32.Point{
		X: float32(reduced.X) / float32(fullSize.X),
		Y: float32(reduced.Y) / float32(fullSize.Y),
	})
	tr := op.Affine(scale).Push(&b.ops)
	layer(&b.ops)
	tr.Pop()

	if err := b.win.Frame(&b.ops); err != nil {
		return fmt.Errorf("blur: headless frame: %w", err)
	}
	if b.frame == nil || b.frame.Rect.Size() != reduced {
		b.frame = image.NewRGBA(image.Rectangle{Max: reduced})
	}
	if err := b.win.Screenshot(b.frame); err != nil {
		return fmt.Errorf("blur: readback: %w", err)
	}

	// Screenshot yields straight-alpha bytes in an RGBA struct; the
	// NRGBA view shares the buffer, so the blur runs in place with no
	// copy.
	view := &image.NRGBA{Pix: b.frame.Pix, Stride: b.frame.Stride, Rect: b.frame.Rect}
	b.blurrer.Gaussian(view, view, sigma/float64(d))

	b.op = paint.NewImageOp(b.frame)
	b.valid = true
	return nil
}

// The op covers the reduced size: paint it through an affine scale into
// the full-size rect, and Gio's default FilterLinear upscales it on the
// GPU. The next [Backdrop.Update] reuses the op's pixels, so always paint
// the op most recently returned. ok is false on a nil Backdrop, before
// the first successful Update, and after a failed one.
func (b *Backdrop) Op() (_ paint.ImageOp, ok bool) {
	if b == nil || !b.valid {
		return paint.ImageOp{}, false
	}
	return b.op, true
}

// Release on a nil Backdrop is a no-op. After Release the next
// [Backdrop.Update] allocates a fresh window.
func (b *Backdrop) Release() {
	if b == nil {
		return
	}
	if b.win != nil {
		b.win.Release()
		b.win = nil
	}
	b.valid = false
}

// A uniform op has no backing texture and paints the current clip like a
// colour fill, so it stands in for the blurred backdrop at any size.
func FallbackOp(tint color.NRGBA) paint.ImageOp {
	return paint.NewImageOp(image.NewUniform(tint))
}

var (
	availableOnce sync.Once
	available     bool
)

// The first call allocates and releases a 1×1 offscreen window (~1 ms);
// later calls return the cached result.
func Available() bool {
	availableOnce.Do(func() {
		w, err := headless.NewWindow(1, 1)
		if err != nil {
			return
		}
		w.Release()
		available = true
	})
	return available
}
