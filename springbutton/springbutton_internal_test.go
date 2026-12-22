package springbutton

import (
	"image/color"
	"reflect"
	"testing"

	"github.com/vibrantgio/components/button"
)

// SpringButton renders through button.Render, the pure renderer, so a field
// present on both button.Props and button.RenderState must be copied
// across, and the failure mode is silence. So the test names no field. It
// asks reflection which fields the two structs share, by name and type,
// which is what makes Props.Disabled (rx.Observable[bool]) correctly not
// one of them. A field added to the pair and not forwarded fails this test,
// whatever the field is called.
func TestRenderStateForwardsEveryFieldPropsCarries(t *testing.T) {
	stateT := reflect.TypeOf(button.RenderState{})
	propsT := reflect.TypeOf(button.Props{})

	var props button.Props
	pv := reflect.ValueOf(&props).Elem()

	var shared []string
	for i := range stateT.NumField() {
		f := stateT.Field(i)
		pf, ok := propsT.FieldByName(f.Name)
		if !ok || pf.Type != f.Type {
			continue
		}
		dst := pv.FieldByName(f.Name)
		if !setDistinctive(dst) {
			t.Fatalf("button.Props.%s is a %s, which this test does not know how to "+
				"fill; teach setDistinctive that kind so the field stays guarded", f.Name, f.Type)
		}
		shared = append(shared, f.Name)
	}

	if len(shared) == 0 {
		t.Fatal("button.Props and button.RenderState share no field by name and type; " +
			"either components' API changed shape or this test no longer guards anything")
	}

	got := reflect.ValueOf(renderState(props, button.RenderState{}))
	for _, name := range shared {
		want := pv.FieldByName(name).Interface()
		have := got.FieldByName(name).Interface()
		if want != have {
			t.Errorf("renderState dropped button.Props.%s: RenderState.%s = %v, want %v — "+
				"copy it in renderState, or a spring button will silently ignore it",
				name, name, have, want)
		}
	}
}

// Which fields come off the live clickable is asked of reflection rather
// than listed: a RenderState field that Props also carries by name and type
// is Props' to supply, and the test above guards it.
func TestRenderStateKeepsTheInteractionHalf(t *testing.T) {
	in := button.RenderState{Hovered: true, Focused: true, Pressed: true, Disabled: true}
	got := renderState(button.Props{}, in)

	propsT := reflect.TypeOf(button.Props{})
	iv, gv := reflect.ValueOf(in), reflect.ValueOf(got)
	st := iv.Type()
	for i := range st.NumField() {
		f := st.Field(i)
		if f.Type.Kind() != reflect.Bool {
			continue
		}
		if pf, ok := propsT.FieldByName(f.Name); ok && pf.Type == f.Type {
			continue
		}
		if !gv.Field(i).Bool() {
			t.Errorf("renderState dropped the interaction field %s", f.Name)
		}
	}
}

// An unknown kind fails the test loudly rather than silently skipping a
// field.
func setDistinctive(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	case reflect.String:
		v.SetString("x")
	case reflect.Struct:
		if v.Type() != reflect.TypeOf(color.NRGBA{}) {
			return false
		}
		v.Set(reflect.ValueOf(color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x44}))
	default:
		return false
	}
	return true
}
