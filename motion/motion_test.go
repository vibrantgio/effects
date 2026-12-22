package motion_test

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/golden"
	motion "github.com/vibrantgio/effects/motion"
	"github.com/vibrantgio/theme/tokens"
)

const (
	frameW, frameH = 320, 80

	invDt = 60.0
)

var (
	bgColor    = color.NRGBA{R: 248, G: 248, B: 250, A: 255}
	frameSize  = image.Pt(frameW, frameH)
	buttonSize = image.Pt(frameW, frameH)
)

// The shaper is cached behind tokens.DefaultTypography for the process:
// shaper construction dominates the per-test wall time otherwise.
var shaper = tokens.DefaultTypography.DeterministicShaper()

// The button is sharp-cornered and carries no title, so the motion-applied
// output stays bit-stable across GPU contexts.
func renderBtn(colors tokens.PlatformColors, s button.RenderState) layout.Widget {
	sharp := tokens.RadiusScale{}
	return button.Render(shaper, "", colors, tokens.Spacing, sharp, tokens.DefaultTypography.SystemFont, tokens.Comfortable, s)
}

// The light backdrop gives the dimming opacity and the scaled edges
// unambiguous contrast for golden diffing.
func scene(state motion.State, colors tokens.PlatformColors, btnState button.RenderState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
		motion.Apply(gtx, state, renderBtn(colors, btnState))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

// Both buttons render at the same position so straight-alpha composition
// produces the crossfade.
func swapScene(out motion.State, outColors tokens.PlatformColors, in motion.State, inColors tokens.PlatformColors) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
		motion.Apply(gtx, out, renderBtn(outColors, button.RenderState{}))
		motion.Apply(gtx, in, renderBtn(inColors, button.RenderState{}))
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}

func bgOnly(gtx layout.Context) layout.Dimensions {
	paint.FillShape(gtx.Ops, bgColor, clip.Rect{Max: gtx.Constraints.Max}.Op())
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func runEnter(opts motion.Options, ticks int) motion.State {
	e := motion.NewEnter(opts)
	for range ticks {
		e.Tick(invDt)
	}
	return e.State()
}

func runExit(opts motion.Options, ticks int) motion.State {
	e := motion.NewExit(opts)
	for range ticks {
		e.Tick(invDt)
	}
	return e.State()
}

func runTransition(opts motion.Options, ticks int) (motion.State, motion.State) {
	tr := motion.NewTransition(opts)
	for range ticks {
		tr.Tick(invDt)
	}
	return tr.Out(), tr.In()
}

func TestEnterGoldens(t *testing.T) {
	opts := motion.Options{}
	cases := []struct {
		name  string
		ticks int
	}{
		{"enter-start", 0},
		{"enter-mid", motion.DefaultFrames / 2},
		{"enter-end", 2 * motion.DefaultFrames}, // generous settle margin
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := runEnter(opts, tc.ticks)
			golden.Render(t, tc.name, frameSize, scene(s, tokens.PlatformLight, button.RenderState{}))
		})
	}
}

func TestExitGoldens(t *testing.T) {
	opts := motion.Options{}
	cases := []struct {
		name  string
		ticks int
	}{
		{"exit-start", 0},
		{"exit-mid", motion.DefaultFrames / 2},
		{"exit-end", 2 * motion.DefaultFrames},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := runExit(opts, tc.ticks)
			golden.Render(t, tc.name, frameSize, scene(s, tokens.PlatformLight, button.RenderState{}))
		})
	}
}

// The swap goes from a light-theme button to a dark-theme one: the colour
// change makes the crossfade unambiguous in the goldens.
func TestSwapGoldens(t *testing.T) {
	opts := motion.Options{}
	cases := []struct {
		name  string
		ticks int
	}{
		{"swap-start", 0},
		{"swap-mid", motion.DefaultFrames / 2},
		{"swap-end", 2 * motion.DefaultFrames},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, in := runTransition(opts, tc.ticks)
			golden.Render(t, tc.name, frameSize, swapScene(
				out, tokens.PlatformLight,
				in, tokens.PlatformDark,
			))
		})
	}
}

// The test catches a regression where Apply's opacity layer leaks paint
// past Opacity=0, for example if a short-circuit replaces the layer push.
func TestEnterStartIsBackground(t *testing.T) {
	bg := golden.Capture(t, frameSize, bgOnly)
	startFrame := golden.Capture(t, frameSize, scene(motion.Hidden, tokens.PlatformLight, button.RenderState{}))
	if n := golden.PixelDiff(bg, startFrame); n != 0 {
		t.Errorf("Enter start (Hidden state) should match background; %d pixels differ", n)
	}
}

func TestExitEndIsBackground(t *testing.T) {
	bg := golden.Capture(t, frameSize, bgOnly)
	end := runExit(motion.Options{}, 2*motion.DefaultFrames)
	endFrame := golden.Capture(t, frameSize, scene(end, tokens.PlatformLight, button.RenderState{}))
	if n := golden.PixelDiff(bg, endFrame); n != 0 {
		t.Errorf("Exit end should match background; %d pixels differ (opacity=%v)", n, end.Opacity)
	}
}

// The test catches a regression where the opacity tween degenerates, for
// example when Frames=0 falls through and the tween returns From forever.
func TestEnterEndDistinctFromStart(t *testing.T) {
	startState := runEnter(motion.Options{}, 0)
	endState := runEnter(motion.Options{}, 2*motion.DefaultFrames)
	startImg := golden.Capture(t, frameSize, scene(startState, tokens.PlatformLight, button.RenderState{}))
	endImg := golden.Capture(t, frameSize, scene(endState, tokens.PlatformLight, button.RenderState{}))
	if n := golden.PixelDiff(startImg, endImg); n == 0 {
		t.Error("Enter start and end render identically; expected the animation to change pixels")
	}
}

func TestExitEndDistinctFromStart(t *testing.T) {
	startImg := golden.Capture(t, frameSize, scene(runExit(motion.Options{}, 0), tokens.PlatformLight, button.RenderState{}))
	endImg := golden.Capture(t, frameSize, scene(runExit(motion.Options{}, 2*motion.DefaultFrames), tokens.PlatformLight, button.RenderState{}))
	if n := golden.PixelDiff(startImg, endImg); n == 0 {
		t.Error("Exit start and end render identically; expected the animation to change pixels")
	}
}

func TestSwapMidShowsBoth(t *testing.T) {
	startOut, startIn := runTransition(motion.Options{}, 0)
	midOut, midIn := runTransition(motion.Options{}, motion.DefaultFrames/2)
	endOut, endIn := runTransition(motion.Options{}, 2*motion.DefaultFrames)

	startImg := golden.Capture(t, frameSize, swapScene(startOut, tokens.PlatformLight, startIn, tokens.PlatformDark))
	midImg := golden.Capture(t, frameSize, swapScene(midOut, tokens.PlatformLight, midIn, tokens.PlatformDark))
	endImg := golden.Capture(t, frameSize, swapScene(endOut, tokens.PlatformLight, endIn, tokens.PlatformDark))

	if n := golden.PixelDiff(startImg, midImg); n == 0 {
		t.Error("swap-mid renders identically to swap-start; expected the incoming side to begin contributing")
	}
	if n := golden.PixelDiff(midImg, endImg); n == 0 {
		t.Error("swap-mid renders identically to swap-end; expected the outgoing side to still be visible")
	}
}

func TestEnterDeterminism(t *testing.T) {
	a := motion.NewEnter(motion.Options{})
	b := motion.NewEnter(motion.Options{})
	for n := range 90 {
		a.Tick(invDt)
		b.Tick(invDt)
		if a.State() != b.State() {
			t.Fatalf("nondeterminism at frame %d: a=%+v b=%+v", n, a.State(), b.State())
		}
	}
}

// The tolerance is generous (0.01) because [DefaultSpring] is critically
// damped: it asymptotes rather than ringing in, so the final approach is
// exponential.
func TestEnterEndIsSettled(t *testing.T) {
	e := motion.NewEnter(motion.Options{})
	for range 4 * motion.DefaultFrames { // 4× margin
		e.Tick(invDt)
	}
	if !e.Settled(0.01) {
		t.Errorf("Enter not settled after 4×DefaultFrames ticks; State=%+v", e.State())
	}
}

func TestExitEndIsSettled(t *testing.T) {
	e := motion.NewExit(motion.Options{})
	for range 4 * motion.DefaultFrames {
		e.Tick(invDt)
	}
	if !e.Settled(0.01) {
		t.Errorf("Exit not settled after 4×DefaultFrames ticks; State=%+v", e.State())
	}
}

func TestApplyDimensionsStableAcrossOpacity(t *testing.T) {
	w := renderBtn(tokens.PlatformLight, button.RenderState{})

	measure := func(s motion.State) layout.Dimensions {
		var ops op.Ops
		gtx := layout.Context{
			Constraints: layout.Exact(buttonSize),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Ops:         &ops,
		}
		return motion.Apply(gtx, s, w)
	}

	at0 := measure(motion.State{Opacity: 0, Scale: 1})
	at05 := measure(motion.State{Opacity: 0.5, Scale: 1})
	at1 := measure(motion.State{Opacity: 1, Scale: 1})
	if at0 != at05 || at05 != at1 {
		t.Errorf("Apply dims vary with opacity: 0=%+v 0.5=%+v 1=%+v", at0, at05, at1)
	}
}
