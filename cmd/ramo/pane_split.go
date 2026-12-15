package main

import (
	"image"
	"math"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

type paneSplit struct {
	drag       gesture.Drag
	fraction   float32
	grabOffset float32
}

func (s *paneSplit) layout(g ctx, colors palette, axis layout.Axis, defaultFraction float32, firstMin, secondMin unit.Dp, first, second layout.Widget) dim {
	size := g.Constraints.Max
	extent := axis.Convert(size)
	handle := min(g.Dp(8), extent.X)
	available := extent.X - handle
	low, trailing := g.Dp(firstMin), g.Dp(secondMin)
	if available < low+trailing {
		low = available * low / (low + trailing)
		trailing = available - low
	}
	high := available - trailing
	fraction := s.fraction
	if fraction == 0 {
		fraction = defaultFraction
	}
	position := min(high, max(low, int(math.Round(float64(fraction*float32(available))))))
	dragAxis, cursor := gesture.Horizontal, pointer.CursorColResize
	if axis == layout.Vertical {
		dragAxis, cursor = gesture.Vertical, pointer.CursorRowResize
	}
	for g.Enabled() && available > 0 {
		e, ok := s.drag.Update(g.Metric, g.Source, dragAxis)
		if !ok {
			break
		}
		coordinate := axis.FConvert(e.Position).X
		switch e.Kind {
		case pointer.Press:
			s.grabOffset = coordinate - float32(position)
		case pointer.Drag:
			position = min(high, max(low, int(math.Round(float64(coordinate-s.grabOffset)))))
			s.fraction = float32(position) / float32(available)
		}
	}

	draw := func(start, length int, pane layout.Widget) {
		if length == 0 {
			return
		}
		offset := op.Offset(axis.Convert(image.Pt(start, 0))).Push(g.Ops)
		defer offset.Pop()
		paneSize := axis.Convert(image.Pt(length, extent.Y))
		defer clip.Rect{Max: paneSize}.Push(g.Ops).Pop()
		paneContext := g
		paneContext.Constraints = layout.Exact(paneSize)
		pane(paneContext)
	}
	draw(0, position, first)
	draw(position+handle, available-position, second)

	// Keep the pointer coordinates relative to the whole split as the handle moves.
	handleStart := axis.Convert(image.Pt(position, 0))
	handleEnd := axis.Convert(image.Pt(position+handle, extent.Y))
	if g.Enabled() && handle > 0 {
		area := clip.Rect{Min: handleStart, Max: handleEnd}.Push(g.Ops)
		cursor.Add(g.Ops)
		s.drag.Add(g.Ops)
		area.Pop()
	}
	mid := position + handle/2
	halfGrip := min(g.Dp(18), extent.Y/2)
	center := extent.Y / 2
	grip := image.Rectangle{
		Min: axis.Convert(image.Pt(mid-1, center-halfGrip)),
		Max: axis.Convert(image.Pt(mid+1, center+halfGrip)),
	}
	color := colors.border
	if s.drag.Dragging() && g.Enabled() {
		color = colors.muted
	}
	paint.FillShape(g.Ops, rgb(color), clip.Rect(grip).Op())
	return dim{Size: size}
}
