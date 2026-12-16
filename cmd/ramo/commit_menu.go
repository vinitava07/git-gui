package main

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"ramo/internal/git"
)

type commitMenu struct {
	target        git.Revision
	point         image.Point
	pointer       byte
	pick, outside widget.Clickable
}

func (c *client) cherryPickButton(g ctx, ref string) dim {
	b := &c.integration.pick
	bg, fg := c.colors.primary, c.colors.primaryInk
	if !c.canIntegrate() {
		g = g.Disabled()
		bg, fg = c.colors.raised, c.colors.muted
	} else if b.Hovered() || g.Focused(b) {
		bg = c.colors.primaryHover
	}
	return layout.Inset{Top: 4, Bottom: 8}.Layout(g, func(g ctx) dim {
		g.Constraints.Min.X = g.Constraints.Max.X
		return b.Layout(g, surface(bg, 0, 5, padding(8, 8, func(g ctx) dim {
			return layout.Center.Layout(g, func(g ctx) dim {
				return horizontal.Layout(g, layout.Rigid(glyph(branchIcon, 17, fg)), layout.Rigid(c.title("  Cherry-pick "+ref+"…", 14, fg)))
			})
		})))
	})
}

func (c *client) commitTarget(g ctx, i int, row dim) dim {
	if commitTab(c.view) && c.canIntegrate() && g.Enabled() {
		defer clip.Rect{Max: row.Size}.Push(g.Ops).Pop()
		defer pointer.PassOp{}.Push(g.Ops).Pop()
		event.Op(g.Ops, &c.revisions.data.entries[i])
	}
	return row
}

func (c *client) updateCommitMenu(g ctx, blocked bool) bool {
	v := &c.revisions
	m := &v.menu
	if blocked || !c.canIntegrate() {
		m.target = git.Revision{}
		return false
	}
	if m.target.ID != "" {
		_, esc := g.Event(key.Filter{Name: key.NameEscape})
		if esc || m.outside.Clicked(g) {
			m.target = git.Revision{}
		} else if m.pick.Clicked(g) {
			c.askIntegration("cherry-pick", m.target.ID)
			m.target = git.Revision{}
		}
		return true
	}
	for {
		raw, ok := g.Event(pointer.Filter{Target: &m.pointer, Kinds: pointer.Press})
		if !ok {
			break
		}
		if p, ok := raw.(pointer.Event); ok && p.Buttons.Contain(pointer.ButtonSecondary) {
			m.point = p.Position.Round()
		}
	}
	for i := range v.data.entries {
		for {
			raw, ok := g.Event(pointer.Filter{Target: &v.data.entries[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			if p, ok := raw.(pointer.Event); ok && p.Buttons.Contain(pointer.ButtonSecondary) {
				m.target = v.data.entries[i]
				return true
			}
		}
	}
	return false
}

func (c *client) drawCommitMenu(g ctx) {
	m := &c.revisions.menu
	if m.target.ID == "" {
		defer clip.Rect{Max: g.Constraints.Max}.Push(g.Ops).Pop()
		defer pointer.PassOp{}.Push(g.Ops).Pop()
		event.Op(g.Ops, &m.pointer)
		return
	}
	m.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width, height := g.Dp(240), g.Dp(86)
	x := max(0, min(m.point.X, g.Constraints.Max.X-width))
	y := max(0, min(m.point.Y, g.Constraints.Max.Y-height))
	defer op.Offset(image.Pt(x, y)).Push(g.Ops).Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	surface(c.colors.raised, c.colors.buttonEdge, 6, padding(6, 6, func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(padding(4, 4, c.title(m.target.Subject, 13, c.colors.muted))),
			layout.Rigid(c.branchButton(&m.pick, "Cherry-pick "+m.target.Ref+"…", c.canIntegrate())))
	}))(g)
}
