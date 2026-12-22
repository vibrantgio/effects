package motion

import (
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/vibrantgio/effects/spring"
	"github.com/vibrantgio/effects/tween"
	"github.com/vibrantgio/theme/tokens"
)

type State struct {
	// In [0,1]: 0 is fully transparent, 1 is fully opaque.
	Opacity float64

	// A multiplier around the layout.Widget's centre, 1.0 is identity. It does
	// not change the layout footprint.
	Scale float64
}

// The end state of an Enter and the start state of an Exit.
var Visible = State{Opacity: 1, Scale: 1}

// The end state of an Exit and the start state of an Enter.
var Hidden = State{Opacity: 0, Scale: DefaultFromScale}

const (
	// The scale a layout.Widget starts at on Enter and returns to on Exit.
	DefaultFromScale = 0.85

	defaultFPS = 60
)

// The opacity tween's duration, in frames at the 60 Hz reference rate.
var DefaultFrames = FramesAt(tokens.Motion.DurXSlow, defaultFPS)

// A theme-driven caller derives [Options.Frames] from its Theme.Motion
// snapshot with it.
func FramesAt(d time.Duration, fps float64) int {
	return int(math.Round(d.Seconds() * fps))
}

func SpringOptions(s tokens.Spring) spring.Options {
	return spring.Options{
		Stiffness: float64(s.Stiffness),
		Damping:   float64(s.Damping),
		Mass:      float64(s.Mass),
	}
}

// The scale spring's options when [Options.Spring] is entirely zero-valued.
var DefaultSpring = SpringOptions(tokens.Motion.SpringDefault)

// A zero-valued field is replaced with the package default at construction
// time, so the zero Options value produces a working primitive.
type Options struct {
	// In frames. Zero defaults to [DefaultFrames]. The scale spring runs
	// alongside on its own physical timescale.
	Frames int

	// Only the wholly zero value is replaced with [DefaultSpring]. A partly
	// filled value goes to [spring.New] as it is, and a zero Damping there
	// derives critical damping for the resolved values, so a partial override
	// stays critically damped at the stiffness it names.
	Spring spring.Options

	// The scale at the Hidden end of the animation. Zero defaults to
	// [DefaultFromScale].
	FromScale float64
}

func (o Options) frames() int {
	if o.Frames <= 0 {
		return DefaultFrames
	}
	return o.Frames
}

func (o Options) fromScale() float64 {
	if o.FromScale <= 0 {
		return DefaultFromScale
	}
	return o.FromScale
}

func (o Options) springOpts() spring.Options {
	if o.Spring == (spring.Options{}) {
		return DefaultSpring
	}
	return o.Spring
}

type Enter struct {
	opacity tween.Tween[float64]
	scale   *spring.Spring
	frame   int
}

func NewEnter(opts Options) *Enter {
	return &Enter{
		opacity: tween.Tween[float64]{From: 0, To: 1, Frames: opts.frames(), Lerp: tween.LerpFloat64},
		scale:   spring.New(opts.fromScale(), 1, opts.springOpts()),
	}
}

// invDt is the inverse of the scale spring's step in seconds, as for
// [spring.Spring.Tick]. The opacity tween advances one frame per call,
// whatever invDt is.
func (e *Enter) Tick(invDt float64) {
	e.frame++
	e.scale.Tick(invDt)
}

func (e *Enter) State() State {
	return State{
		Opacity: e.opacity.At(e.frame),
		Scale:   e.scale.Value(),
	}
}

func (e *Enter) Frame() int { return e.frame }

func (e *Enter) Settled(tol float64) bool {
	return e.frame >= e.opacity.Frames && e.scale.Settled(tol)
}

type Exit struct {
	opacity tween.Tween[float64]
	scale   *spring.Spring
	frame   int
}

func NewExit(opts Options) *Exit {
	return &Exit{
		opacity: tween.Tween[float64]{From: 1, To: 0, Frames: opts.frames(), Lerp: tween.LerpFloat64},
		scale:   spring.New(1, opts.fromScale(), opts.springOpts()),
	}
}

// invDt is the inverse of the scale spring's step in seconds, as for
// [spring.Spring.Tick]. The opacity tween advances one frame per call,
// whatever invDt is.
func (e *Exit) Tick(invDt float64) {
	e.frame++
	e.scale.Tick(invDt)
}

func (e *Exit) State() State {
	return State{
		Opacity: e.opacity.At(e.frame),
		Scale:   e.scale.Value(),
	}
}

func (e *Exit) Frame() int { return e.frame }

func (e *Exit) Settled(tol float64) bool {
	return e.frame >= e.opacity.Frames && e.scale.Settled(tol)
}

type Transition struct {
	out *Exit
	in  *Enter
}

func NewTransition(opts Options) *Transition {
	return &Transition{
		out: NewExit(opts),
		in:  NewEnter(opts),
	}
}

// invDt is the inverse of the scale spring's step in seconds, as for
// [spring.Spring.Tick]. The opacity tween advances one frame per call,
// whatever invDt is.
func (t *Transition) Tick(invDt float64) {
	t.out.Tick(invDt)
	t.in.Tick(invDt)
}

func (t *Transition) Out() State { return t.out.State() }

func (t *Transition) In() State { return t.in.State() }

func (t *Transition) Frame() int { return t.in.Frame() }

func (t *Transition) Settled(tol float64) bool {
	return t.out.Settled(tol) && t.in.Settled(tol)
}

// Apply does not short-circuit on Opacity == 0: w is still laid out, so
// the returned dimensions stay w's footprint at every frame and the
// surrounding layout does not jitter.
func Apply(gtx layout.Context, s State, w layout.Widget) layout.Dimensions {
	rec := op.Record(gtx.Ops)
	dims := w(gtx)
	call := rec.Stop()

	centre := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
	factor := f32.Pt(float32(s.Scale), float32(s.Scale))

	trans := op.Affine(f32.Affine2D{}.Scale(centre, factor)).Push(gtx.Ops)
	opStack := paint.PushOpacity(gtx.Ops, clampUnit(s.Opacity))
	call.Add(gtx.Ops)
	opStack.Pop()
	trans.Pop()

	return dims
}

func clampUnit(x float64) float32 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return float32(x)
}
