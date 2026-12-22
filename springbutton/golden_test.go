package springbutton_test

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/components/golden"
	"github.com/vibrantgio/components/icons"
	"github.com/vibrantgio/effects/springbutton"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// The control stands clear of every edge of the frame, so the drop shadow
// it casts on its band has room in the stored image and the scale it
// springs through has room to grow into.
var (
	chromeFrame  = image.Pt(120, 90)
	chromeOrigin = image.Pt(40, 27)
	// The control's own middle: its origin plus half the measured 38 by 36 box.
	chromePress = f32.Pt(59, 45)
)

// The test fixes the frame time at [frame60], so the scale a stored frame
// carries is the same on every machine. Six frames in, the press is part
// way down its travel rather than at either end, which is the state a
// resting render cannot show.
const springFrames = 6

const frame60 = time.Second / 60

var clock0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// The theme stands in for theme/window without the live OS poll.
func staticTheme(c tokens.PlatformColors) theme.Theme {
	return theme.Theme{
		Platform:   rx.Of(c),
		Typography: rx.Of(tokens.DefaultTypography),
		Density:    rx.Of(tokens.Comfortable),
		Motion:     rx.Of(tokens.Motion),
		Spacing:    rx.Of(tokens.Spacing),
		Radius:     rx.Of(tokens.Radius),
	}
}

// The test stores an image rather than pinning against the static button,
// because a spring in flight has no static counterpart to be held to: only
// a picture carries what the control looks like while it moves, its drop
// shadow included.
func TestChromeSpringButtonGolden(t *testing.T) {
	mark := icons.Mark(icons.SidebarLeft)
	if mark == nil {
		t.Fatal("no painter for the sidebar")
	}
	for _, sc := range []struct {
		name   string
		colors tokens.PlatformColors
	}{{"light", tokens.PlatformLight}, {"dark", tokens.PlatformDark}} {
		props := button.Props{
			Description: "Hide the conversations",
			Variant:     button.Chrome,
			Surface:     sc.colors.SidebarMaterial,
			Icon:        mark,
		}
		for _, st := range []struct {
			name   string
			frames int
		}{{"rest", 0}, {"spring", springFrames}} {
			name := "chrome-spring-" + sc.name + "-" + st.name
			t.Run(name, func(t *testing.T) {
				w, err := springbutton.SpringButton(rx.Of(staticTheme(sc.colors)), props, springbutton.Options{}).First()
				if err != nil {
					t.Fatalf("First() = %v", err)
				}
				scene := onChrome(sc.colors, w)
				if st.frames > 0 {
					scene = held(scene, chromeFrame, chromePress, st.frames, frame60)
				}
				golden.Render(t, name, chromeFrame, scene)
			})
		}
	}
}

// The chrome material is the band a toolbar control stands in everywhere in
// this library. The control stays clear of the frame's edges so its drop
// shadow is in the picture.
func onChrome(p tokens.PlatformColors, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, p.SidebarMaterial, clip.Rect{Max: gtx.Constraints.Max}.Op())
		defer op.Offset(chromeOrigin).Push(gtx.Ops).Pop()
		return w(gtx)
	}
}

// The physics live inside the component, so the only way to a frame part
// way down a press is to press and keep laying out. With frames zero, the
// returned layout.Widget draws the first frame that sees the press.
func held(w layout.Widget, size image.Point, pos f32.Point, frames int, step time.Duration) layout.Widget {
	r := new(gioinput.Router)
	now := clock0
	drive := func() {
		var ops op.Ops
		w(layout.Context{
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size),
			Now:         now,
			Ops:         &ops,
			Source:      r.Source(),
		})
		r.Frame(&ops)
		now = now.Add(step)
	}
	drive()
	r.Queue(pointer.Event{Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse})
	for range frames {
		drive()
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Source = r.Source()
		gtx.Now = now
		return w(gtx)
	}
}
