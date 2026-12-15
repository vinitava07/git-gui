package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
)

func TestPaneSplitDragAndClamp(t *testing.T) {
	for _, axis := range []layout.Axis{layout.Horizontal, layout.Vertical} {
		t.Run(axis.String(), func(t *testing.T) {
			var split paneSplit
			var router input.Router
			var ops op.Ops
			frame := func() int {
				ops.Reset()
				g := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(axis.Convert(image.Pt(500, 300)))}
				var firstSize int
				split.layout(g, darkPalette, axis, .5, 100, 120, func(g ctx) dim {
					firstSize = axis.Convert(g.Constraints.Max).X
					return dim{Size: g.Constraints.Max}
				}, func(g ctx) dim {
					return dim{Size: g.Constraints.Max}
				})
				router.Frame(&ops)
				return firstSize
			}
			initial := frame()
			at := func(main float32) f32.Point { return axis.FConvert(f32.Pt(main, 150)) }
			router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(float32(initial + 4))})
			frame()
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(float32(initial + 54))})
			if got := frame(); got != initial+50 {
				t.Fatalf("drag moved divider to %d, want %d", got, initial+50)
			}
			router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(490)})
			if got := frame(); got != 500-8-120 {
				t.Fatalf("divider failed to preserve minimum trailing pane: %d", got)
			}
		})
	}
}
