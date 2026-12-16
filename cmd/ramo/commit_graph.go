package main

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func (c *client) commitGraphList(g ctx) dim {
	v := &c.revisions
	laneCount := 1
	for _, row := range v.data.graph {
		laneCount = max(laneCount, row.Lane+1)
		for _, link := range row.Links {
			laneCount = max(laneCount, link.From+1, link.To+1)
		}
	}
	return material.List(c.theme, &v.list).Layout(g, len(v.data.graph), func(g ctx, i int) dim {
		row := v.data.graph[i]
		height := g.Dp(28)
		g.Constraints = layout.Exact(image.Pt(g.Constraints.Max.X, height))
		defer clip.Rect{Max: g.Constraints.Max}.Push(g.Ops).Pop()
		entry, button := v.data.entries[i], &v.entries[i]
		selected := entry == v.data.selected
		bg := c.colors.panel
		if selected || button.Hovered() || g.Focused(button) {
			bg = c.colors.selected
		}
		subject := entry.Subject
		if row.Refs != "" {
			subject += "  ·  " + row.Refs
		}
		d := button.Layout(g, surface(bg, 0, 3, padding(4, 0, func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Rigid(func(g ctx) dim { return c.drawGraphLanes(g, row, laneCount, selected) }),
				layout.Flexed(1, padding(4, 0, c.label(subject, 13, c.colors.ink))),
				layout.Rigid(c.label(entry.Ref, 11, c.colors.muted)))
		})))
		return c.commitTarget(g, i, d)
	})
}

func (c *client) drawGraphLanes(g ctx, row git.GraphRow, laneCount int, selected bool) dim {
	width := min(laneCount*g.Dp(15), g.Constraints.Max.X/2)
	height := g.Constraints.Max.Y
	if width <= 0 || height <= 0 {
		return dim{}
	}
	step := float32(width) / float32(laneCount)
	x := func(lane int) float32 { return (float32(lane) + .5) * step }
	y := float32(height)
	mid := y / 2
	colors := [...]uint32{c.colors.added, c.colors.hunk, c.colors.modified, c.colors.removed}
	colorFor := func(index int) uint32 { return colors[index%len(colors)] }
	drawLine := func(from, to int, top, bottom float32, color uint32) {
		start, end := x(from), x(to)
		var trace clip.Path
		trace.Begin(g.Ops)
		trace.MoveTo(f32.Pt(start, top))
		if from == to {
			trace.LineTo(f32.Pt(end, bottom))
		} else {
			turn := (top + bottom) / 2
			trace.CubeTo(f32.Pt(start, turn), f32.Pt(end, turn), f32.Pt(end, bottom))
		}
		stroke := clip.Stroke{Path: trace.End(), Width: max(1, min(float32(g.Dp(2)), step/3))}
		paint.FillShape(g.Ops, rgb(color), stroke.Op())
	}
	for _, link := range row.Links {
		var top float32
		if link.FromCommit {
			top = mid
		}
		drawLine(link.From, link.To, top, y, colorFor(link.Color))
	}
	nodeColor := colorFor(row.Color)
	if row.Incoming {
		drawLine(row.Lane, row.Lane, 0, mid, nodeColor)
	}
	center := image.Pt(int(x(row.Lane)+.5), height/2)
	radius := max(1, min(g.Dp(4), int(step/3)))
	dot := func(radius int, color uint32) {
		bounds := image.Rectangle{Min: center.Sub(image.Pt(radius, radius)), Max: center.Add(image.Pt(radius, radius))}
		paint.FillShape(g.Ops, rgb(color), clip.Ellipse(bounds).Op(g.Ops))
	}
	if selected && step >= float32(g.Dp(10)) {
		dot(radius+g.Dp(2), c.colors.ink)
	}
	dot(radius, nodeColor)
	return dim{Size: image.Pt(width, height)}
}
