package transition_test

import (
	"fmt"
	"image/color"
	"reflect"
	"testing"

	"github.com/vibrantgio/effects/transition"
	"github.com/vibrantgio/theme/tokens"
)

func TestLerpPlatformColorsEndpoints(t *testing.T) {
	if got := transition.LerpPlatformColors(tokens.PlatformLight, tokens.PlatformDark, 0); got != tokens.PlatformLight {
		t.Errorf("LerpPlatformColors(_, _, 0) != PlatformLight")
	}
	if got := transition.LerpPlatformColors(tokens.PlatformLight, tokens.PlatformDark, 1); got != tokens.PlatformDark {
		t.Errorf("LerpPlatformColors(_, _, 1) != PlatformDark")
	}
}

// The walk enumerates the struct via reflection, so a name added to the set
// without teaching LerpPlatformColors about it fails here: a missed field
// stays at its zero value and is reported by name.
func TestLerpPlatformColorsCoversEveryField(t *testing.T) {
	var from, to tokens.PlatformColors
	n := uint32(1)
	fillDistinct(t, reflect.ValueOf(&from).Elem(), &n)
	fillDistinct(t, reflect.ValueOf(&to).Elem(), &n)

	if got := transition.LerpPlatformColors(from, to, 0); got != from {
		t.Errorf("LerpPlatformColors(from, to, 0) != from; unlerped fields: %v",
			diffLeaves(reflect.ValueOf(got), reflect.ValueOf(from)))
	}
	if got := transition.LerpPlatformColors(from, to, 1); got != to {
		t.Errorf("LerpPlatformColors(from, to, 1) != to; unlerped fields: %v",
			diffLeaves(reflect.ValueOf(got), reflect.ValueOf(to)))
	}
}

var nrgbaType = reflect.TypeOf(color.NRGBA{})

// Any leaf that is neither a colour nor a dp length fails the test: a
// further kind of field in PlatformColors needs an explicit decision here
// and in LerpPlatformColors.
func fillDistinct(t *testing.T, v reflect.Value, n *uint32) {
	t.Helper()
	switch {
	case v.Type() == nrgbaType:
		v.Set(reflect.ValueOf(color.NRGBA{
			R: uint8(*n), G: uint8(*n >> 8), B: uint8(*n >> 16), A: 0xFF,
		}))
		*n++
	case v.Kind() == reflect.Float32:
		// A measured shadow carries its reach and its offset in dp beside
		// its coverage, and a lerp that dropped one would cross-fade a
		// window onto the wrong shape.
		v.SetFloat(float64(*n))
		*n++
	case v.Kind() == reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fillDistinct(t, v.Field(i), n)
		}
	case v.Kind() == reflect.Array:
		for i := 0; i < v.Len(); i++ {
			fillDistinct(t, v.Index(i), n)
		}
	default:
		t.Fatalf("PlatformColors carries a leaf of type %v that is neither a colour nor a length; extend LerpPlatformColors and this test", v.Type())
	}
}

func diffLeaves(got, want reflect.Value) []string {
	var diffs []string
	var walk func(path string, g, w reflect.Value)
	walk = func(path string, g, w reflect.Value) {
		switch {
		case g.Type() == nrgbaType, g.Kind() == reflect.Float32:
			if !g.Equal(w) {
				diffs = append(diffs, path)
			}
		case g.Kind() == reflect.Struct:
			for i := 0; i < g.NumField(); i++ {
				walk(path+"."+g.Type().Field(i).Name, g.Field(i), w.Field(i))
			}
		case g.Kind() == reflect.Array:
			for i := 0; i < g.Len(); i++ {
				walk(fmt.Sprintf("%s[%d]", path, i), g.Index(i), w.Index(i))
			}
		}
	}
	walk("PlatformColors", got, want)
	return diffs
}

func TestPlatformColorsTweenSettlesAtTarget(t *testing.T) {
	tw := transition.PlatformColorsTween(tokens.PlatformLight, tokens.PlatformDark, 30)
	if got := tw.At(30); got != tokens.PlatformDark {
		t.Errorf("Tween.At(Frames) did not settle to target: got %+v, want %+v", got, tokens.PlatformDark)
	}
}
