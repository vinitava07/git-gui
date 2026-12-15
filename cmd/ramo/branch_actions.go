package main

import (
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ramo/internal/git"
)

type branchRow struct{ selectBranch widget.Clickable }

func (c *client) selectBranch(target git.Branch) {
	c.browser.close()
	c.runAction("", reload, branchEdit{kind: "Switch", target: target.Name, remote: target.Remote})
}

type branchActions struct {
	open                              bool
	target                            git.Branch
	position                          image.Point
	pointer                           byte
	panel                             widget.Clickable
	rename, remove, outside, checkout widget.Clickable
}

func (c *client) updateBranchActions(g ctx) {
	b := &c.browser
	menu := &b.actions
	for {
		raw, ok := g.Event(pointer.Filter{Target: &menu.pointer, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := raw.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
			menu.position = e.Position.Round()
		}
	}
	if menu.open {
		switch {
		case menu.checkout.Clicked(g) && !menu.target.Current:
			c.selectBranch(menu.target)
			return
		case menu.rename.Clicked(g) && !menu.target.Remote:
			b.form.start("Rename", menu.target.Name)
		case menu.remove.Clicked(g) && !menu.target.Current && !menu.target.Remote:
			b.form.start("Delete", menu.target.Name)
		case menu.outside.Clicked(g):
			menu.open = false
			return
		default:
			return
		}
		menu.open = false
		return
	}
	for i := range b.rows {
		if b.rows[i].selectBranch.Clicked(g) && !b.refs[i].Current {
			c.selectBranch(b.refs[i])
			return
		}
		for {
			raw, ok := g.Event(pointer.Filter{Target: &b.rows[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := raw.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
				menu.target = b.refs[i]
				menu.open = true
				return
			}
		}
	}
}

func (c *client) drawBranchActions(g ctx) {
	menu := &c.browser.actions
	menu.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	width := g.Dp(192)
	x := max(0, min(menu.position.X, g.Constraints.Max.X-width-g.Dp(6)))
	y := max(0, min(menu.position.Y, g.Constraints.Max.Y-g.Dp(140)))
	defer op.Offset(image.Pt(x, y)).Push(g.Ops).Pop()
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, g.Dp(140))}
	menu.panel.Layout(g, surface(c.colors.raised, c.colors.border, 6, padding(4, 4, func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(c.branchButton(&menu.checkout, "Switch to branch", !menu.target.Current)),
			layout.Rigid(c.branchButton(&menu.rename, "Rename…", !menu.target.Remote)),
			layout.Rigid(c.branchButton(&menu.remove, "Delete…", !menu.target.Current && !menu.target.Remote)))
	})))
}

func (c *client) newBranchButton(g ctx) dim {
	enabled := !c.state.Initial
	bg, fg := c.colors.ink, c.colors.panel
	if !enabled {
		g = g.Disabled()
		bg, fg = c.colors.canvas, c.colors.muted
	} else if c.browser.create.Hovered() {
		bg = c.colors.muted
	}
	return padding(4, 4, func(g ctx) dim {
		g.Constraints.Min.X = g.Constraints.Max.X
		return c.browser.create.Layout(g, surface(bg, c.colors.border, 5, padding(12, 10, func(g ctx) dim {
			return horizontal.Layout(g, layout.Rigid(glyph(buttonIcons[toggle], 17, fg)), layout.Rigid(c.title("  New branch", 14, fg)))
		})))
	})(g)
}
