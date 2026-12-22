package springbutton

import (
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/effects/spring"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// DefaultPressScale is the scale a pressed button shrinks to. The change is
// small (8 %), so the theme's snappy spring covers all of it within a
// ~150 ms press. Against settleTolerance, the release settles about 415 ms
// after the pointer lifts.
const (
	DefaultPressScale = 0.92
	settleTolerance   = 0.001
)

// Velocity Verlet on the snappy preset (ω ≈ 17.3 rad/s) is stable below a
// step of about 115 ms, so a maxSubStep of 1/60 s is far inside that.
// maxFrameStep limits how far the press moves in one frame and how many
// sub-steps one frame runs: a stalled host slows the press and never makes
// it jump.
const (
	maxSubStep   = time.Second / 60
	maxFrameStep = time.Second / 30
)

type Options struct {
	// 1.0 means no shrink. Zero is replaced with [DefaultPressScale].
	PressScale float64
}

// Props.Shaper is an explicit per-instance override only; leave it nil in
// normal use.
func SpringButton(
	th rx.Observable[theme.Theme],
	props button.Props,
	opts Options,
) rx.Observable[layout.Widget] {
	if opts.PressScale == 0 {
		opts.PressScale = DefaultPressScale
	}

	disabled := props.Disabled
	if disabled == nil {
		disabled = rx.Of(false)
	}

	resolved := rx.SwitchMap(th, func(t theme.Theme) rx.Observable[resolvedTokens] {
		return rx.Map(
			rx.CombineLatest2(
				rx.CombineLatest5(t.Platform, t.Typography, t.Spacing, t.Radius, t.Density),
				t.Motion,
			),
			func(m rx.Tuple2[rx.Tuple5[tokens.PlatformColors, tokens.Typography, tokens.SpacingScale, tokens.RadiusScale, tokens.Density], tokens.MotionScale]) resolvedTokens {
				n, motion := m.First, m.Second
				typ := n.Second
				return resolvedTokens{
					platform: n.First,
					title:    typ.SystemFont,
					spacing:  n.Third,
					radius:   n.Fourth,
					density:  n.Fifth,
					shaper:   typ.Shaper(),
					spring:   motion.SpringSnappy,
					reduced:  reducedMotion(motion),
				}
			},
		)
	})

	inputs := rx.CombineLatest2(resolved, disabled)

	return rx.Defer(func() rx.Observable[layout.Widget] {
		var click widget.Clickable
		var sp *spring.Spring
		var preset tokens.Spring
		var last time.Time
		return rx.Map(inputs, func(next rx.Tuple2[resolvedTokens, bool]) layout.Widget {
			tok, dis := next.First, next.Second

			// The theme's shaper is shared by every component that reads the same
			// typography, and it is not safe to use from two goroutines. Gio lays the
			// layout tree out on the one goroutine that runs the event loop, which is
			// what makes sharing it correct.
			shaper := props.Shaper
			if shaper == nil {
				shaper = tok.shaper
			}

			return func(gtx layout.Context) layout.Dimensions {
				if dis {
					gtx = gtx.Disabled()
				}

				if click.Clicked(gtx) {
					if props.OnClick != nil {
						props.OnClick(gtx)
					}
					if props.Message != nil {
						mvu.MessageOp{Message: props.Message}.Add(gtx.Ops)
					}
				}

				pressed := click.Pressed()
				hovered := click.Hovered()
				focused := !dis && gtx.Focused(&click)

				target := 1.0
				if pressed {
					target = opts.PressScale
				}
				// Only the frame touches the spring: the emissions arrive
				// on another goroutine.
				if sp == nil || tok.spring != preset {
					at := 1.0
					if sp != nil {
						at = sp.Value()
					}
					preset = tok.spring
					sp = newSpring(at, preset)
				}
				if tok.reduced {
					if sp.Value() != target || sp.Velocity() != 0 {
						sp = newSpring(target, preset)
					}
				} else {
					sp.SetTarget(target)
					advance(sp, frameStep(last, gtx.Now))
				}
				last = gtx.Now
				scale := float32(sp.Value())

				state := renderState(props, button.RenderState{
					Hovered:  hovered,
					Focused:  focused,
					Pressed:  pressed,
					Disabled: dis,
				})

				desc := props.Description
				if desc == "" {
					desc = props.Title
				}
				// A button whose title is a symbol is a different drawing from one
				// carrying text, and in a chrome region it is the platform's bordered
				// toolbar control. The static button picks between the three by the same
				// two facts, and this one picks with it.
				iconOnly := props.Icon != nil && props.Title == ""
				chromeSymbol := iconOnly && state.Variant == button.Chrome

				face := func(gtx layout.Context) layout.Dimensions {
					semantic.ClassOp(semantic.Button).Add(gtx.Ops)
					semantic.LabelOp(props.Title).Add(gtx.Ops)
					semantic.DescriptionOp(desc).Add(gtx.Ops)
					semantic.EnabledOp(!dis).Add(gtx.Ops)
					switch {
					case chromeSymbol:
						return button.BorderedFace(props.Icon, tok.platform, tok.radius, tok.density, state)(gtx)
					case iconOnly:
						return button.RenderIcon(props.Icon,
							tok.platform, tok.spacing, tok.radius, tok.density, state)(gtx)
					}
					// Render takes the SystemFont role's whole text style
					// and the theme's density, so the spring button shapes
					// and sizes exactly like the static one.
					return button.Render(
						shaper,
						props.Title,
						tok.platform, tok.spacing, tok.radius,
						tok.title, tok.density,
						state,
					)(gtx)
				}

				// The shadow is cast around the clickable because it falls outside the
				// control's own box and a clickable clips what it wraps to that box. The
				// scale applies to the shadow too: the shadow belongs to the control and
				// travels with it under the press.
				macro := op.Record(gtx.Ops)
				var innerDims layout.Dimensions
				if chromeSymbol {
					innerDims = button.BorderedShadow(gtx, tok.platform, state, func(gtx layout.Context) layout.Dimensions {
						return click.Layout(gtx, face)
					})
				} else {
					innerDims = click.Layout(gtx, face)
				}
				call := macro.Stop()

				origin := f32.Pt(float32(innerDims.Size.X)/2, float32(innerDims.Size.Y)/2)
				tr := f32.Affine2D{}.Scale(origin, f32.Pt(scale, scale))
				stack := op.Affine(tr).Push(gtx.Ops)
				call.Add(gtx.Ops)
				stack.Pop()
				dims := innerDims

				if !sp.Settled(settleTolerance) {
					gtx.Execute(op.InvalidateCmd{})
				}
				return dims
			}
		})
	})
}

// This package renders through button.Render, the pure renderer, and so
// reassembles by hand what button.Button assembles for itself. A field the
// literal below forgets is a silent mis-render, so this function must stay
// the one place the copy happens: springbutton_internal_test.go asserts by
// reflection that every field RenderState and Props share arrives here.
func renderState(props button.Props, interaction button.RenderState) button.RenderState {
	s := interaction
	s.Emphasis = props.Emphasis
	s.Variant = props.Variant
	s.Surface = props.Surface
	s.Fill = props.Fill
	s.Foreground = props.Foreground
	s.Checked = props.Checked
	return s
}

func newSpring(at float64, p tokens.Spring) *spring.Spring {
	return spring.New(at, at, spring.Options{
		Stiffness: float64(p.Stiffness),
		Damping:   float64(p.Damping),
		Mass:      float64(p.Mass),
	})
}

func frameStep(last, now time.Time) time.Duration {
	if last.IsZero() || now.IsZero() {
		return 0
	}
	return min(max(now.Sub(last), 0), maxFrameStep)
}

func advance(sp *spring.Spring, d time.Duration) {
	if d <= 0 {
		return
	}
	n := int(math.Ceil(float64(d) / float64(maxSubStep)))
	invDt := float64(n) / d.Seconds()
	for range n {
		sp.Tick(invDt)
	}
}

func reducedMotion(m tokens.MotionScale) bool {
	return m.DurXFast == 0 && m.DurFast == 0 && m.DurNormal == 0 &&
		m.DurSlow == 0 && m.DurXSlow == 0
}

// resolvedTokens mirrors the per-emission token snapshot that
// components/button keeps unexported, so the visual contract matches the
// static button at scale = 1.
type resolvedTokens struct {
	platform tokens.PlatformColors
	title    tokens.TextStyle // the SystemFont role
	spacing  tokens.SpacingScale
	radius   tokens.RadiusScale
	density  tokens.Density // control height and inner padding
	shaper   *text.Shaper
	spring   tokens.Spring // the theme's Motion.SpringSnappy preset
	reduced  bool          // every Motion duration stop is zero
}
