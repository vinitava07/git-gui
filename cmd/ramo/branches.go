package main

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type branchBrowser struct {
	open         bool
	y            int
	outside      widget.Clickable
	list         widget.List
	panel        widget.Clickable
	refs         []git.Branch
	local        int
	form         branchForm
	switchPrompt branchSwitchPrompt
	create       widget.Clickable
	rows         []branchRow
	actions      branchActions
	err          error
}

func (b *branchBrowser) populate(refs []git.Branch, err error) {
	b.refs, b.err = slices.Clone(refs), err
	slices.SortStableFunc(b.refs, func(a, b git.Branch) int {
		if a.Remote != b.Remote {
			if a.Remote {
				return 1
			}
			return -1
		}
		if a.Default != b.Default {
			if a.Default {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})
	b.actions.open = false
	b.rows = make([]branchRow, len(refs))
	b.list.Axis = layout.Vertical
	b.list.Position = layout.Position{}
	b.local = 0
	for _, r := range refs {
		if !r.Remote {
			b.local++
		}
	}
}

func (b *branchBrowser) close() {
	b.open = false
	b.actions.open = false
	b.form.reset()
	b.switchPrompt = branchSwitchPrompt{}
}

func (c *client) updateMenu(g ctx) bool {
	b := &c.browser
	if !b.open {
		return false
	}
	if b.outside.Clicked(g) {
		b.close()
		return true
	}
	if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok {
		if b.actions.open {
			b.actions.open = false
		} else if b.form.kind != "" {
			b.form.reset()
		} else {
			b.close()
		}
		return true
	}
	if b.form.kind != "" {
		c.updateBranchForm(g)
		return true
	}
	if b.switchPrompt.edit.kind != "" {
		c.updateBranchSwitchPrompt(g)
		return true
	}
	if b.create.Clicked(g) && !c.state.Initial {
		b.actions.open = false
		b.form.start("Create", "")
		return true
	}
	c.updateBranchActions(g)
	return true
}

func (c *client) branchTitle() string {
	name, _, _ := strings.Cut(c.state.Branch, "...")
	if name == "" {
		return "Branches"
	}
	if r := []rune(name); len(r) > 28 {
		name = string(r[:25]) + "…"
	}
	return "Branches   ·   " + name
}

func (c *client) branchMenu(g ctx) {
	b := &c.browser
	width := min(g.Dp(480), g.Constraints.Max.X-g.Dp(32))
	height := min(g.Dp(396), g.Constraints.Max.Y-b.y-g.Dp(18))
	if width <= 0 || height <= 0 {
		return
	}
	// Consume the dismissal click before it can reach a file or staging control.
	b.outside.Layout(g, func(g ctx) dim { return dim{Size: g.Constraints.Max} })
	popup := op.Offset(image.Pt(g.Constraints.Max.X-g.Dp(8)-width, b.y)).Push(g.Ops)
	original := g

	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
	b.panel.Layout(g, layoutMenu(c))
	popup.Pop()
	if b.actions.open {
		c.drawBranchActions(original)
	}
	if g.Enabled() {
		area := clip.Rect{Max: original.Constraints.Max}.Push(g.Ops)
		pass := pointer.PassOp{}.Push(g.Ops)
		event.Op(g.Ops, &b.actions.pointer)
		pass.Pop()
		area.Pop()
	}
}

func layoutMenu(c *client) layout.Widget {
	return func(g ctx) dim {
		return layout.Background{}.Layout(g, func(g ctx) dim {
			r := image.Rectangle{Max: g.Constraints.Min}.Add(image.Pt(0, g.Dp(5))).Inset(-2)
			paint.FillShape(g.Ops, rgb(c.colors.shadow), clip.UniformRRect(r, g.Dp(12)).Op(g.Ops))
			return dim{Size: g.Constraints.Min}
		}, surface(c.colors.raised, c.colors.border, 10, padding(7, 7, c.branchContents)))
	}
}

func (c *client) branchList(g ctx) dim {
	b := &c.browser
	if b.err != nil {
		return padding(8, 8, c.label(b.err.Error(), 13, c.colors.removed))(g)
	}
	if len(b.refs) == 0 {
		return padding(8, 8, c.label("No branches yet", 13, c.colors.muted))(g)
	}
	return material.List(c.theme, &b.list).Layout(g, len(b.refs), func(g ctx, i int) dim {
		ref := b.refs[i]
		return vertical.Layout(g, layout.Rigid(func(g ctx) dim {
			if i != 0 && i != b.local {
				return dim{}
			}
			title, n := "Local", b.local
			if ref.Remote {
				title, n = "Remote tracking", len(b.refs)-b.local
			}
			return padding(9, 7, c.title(fmt.Sprintf("%s   %d", title, n), 12, c.colors.muted))(g)
		}), layout.Rigid(func(g ctx) dim {
			bg, fg, icon := uint32(c.colors.raised), uint32(c.colors.ink), branchIcon
			if ref.Current {
				bg, fg, icon = c.colors.selected, c.colors.ink, buttonIcons[commit]
			}
			g.Constraints.Min.X = g.Constraints.Max.X
			row := b.rows[i].selectBranch.Layout(g, surface(bg, 0, 6, padding(9, 9, func(g ctx) dim {
				return horizontal.Layout(g, layout.Rigid(glyph(icon, 16, fg)), layout.Flexed(1, padding(9, 0, func(g ctx) dim {
					if ref.Default {
						return c.title(ref.Name, 14, fg)(g)
					}
					name := material.Label(c.theme, 14, ref.Name)
					name.Color = rgb(fg)
					return name.Layout(g)
				})), layout.Rigid(func(g ctx) dim {
					if !ref.Default {
						return dim{}
					}
					return layout.Inset{Right: 8}.Layout(g, surface(c.colors.addBG, 0, 4, padding(6, 3, c.title("Default", 12, c.colors.added))))
				}), layout.Rigid(c.label(ref.Hash, 12, c.colors.muted)))
			})))
			if g.Enabled() {
				defer clip.Rect{Max: row.Size}.Push(g.Ops).Pop()
				pass := pointer.PassOp{}.Push(g.Ops)
				event.Op(g.Ops, &b.rows[i])
				pass.Pop()
			}
			return row
		}))
	})
}
