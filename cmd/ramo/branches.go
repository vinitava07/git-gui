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
	matches      []int
	pinned       int
	local        int
	highlight    int
	search       widget.Editor
	query        string
	searchFocus  bool
	clearSearch  widget.Clickable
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
	b.filterBranches()
}

func (b *branchBrowser) filterBranches() {
	b.query = branchQuery(b.search.Text())
	b.matches = b.matches[:0]
	b.list.Position = layout.Position{}
	b.local = 0
	b.pinned = 0
	b.highlight = -1
	for i, ref := range b.refs {
		if ref.Default && strings.Contains(strings.ToLower(ref.Name), b.query) {
			b.matches = append(b.matches, i)
			b.pinned = 1
			break
		}
	}
	for i, ref := range b.refs {
		if b.pinned == 1 && b.matches[0] == i {
			continue
		}
		if !strings.Contains(strings.ToLower(ref.Name), b.query) {
			continue
		}
		b.matches = append(b.matches, i)
		if !ref.Remote {
			b.local++
		}
	}
	if b.query != "" && len(b.matches) > 0 {
		b.highlight = 0
	}
}

func (b *branchBrowser) show() {
	b.open = true
	b.search.SingleLine = true
	b.search.Submit = true
	b.searchFocus = true
	b.search.SetText("")
	b.filterBranches()
}

func (b *branchBrowser) close() {
	b.open = false
	b.actions.open = false
	b.form.reset()
	b.switchPrompt = branchSwitchPrompt{}
	b.searchFocus = false
}

func (c *client) updateMenu(g ctx, actionsBlocked bool) bool {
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
			b.searchFocus = true
		} else if b.form.kind != "" {
			b.form.reset()
			b.searchFocus = true
		} else if b.switchPrompt.edit.kind == "" && b.search.Text() != "" {
			b.search.SetText("")
			b.filterBranches()
			b.searchFocus = true
		} else {
			b.close()
		}
		return true
	}
	if b.form.kind != "" {
		if !actionsBlocked {
			c.updateBranchForm(g)
		}
		return true
	}
	if b.switchPrompt.edit.kind != "" {
		if !actionsBlocked {
			c.updateBranchSwitchPrompt(g)
		}
		return true
	}
	if b.actions.open {
		if !actionsBlocked {
			c.updateBranchActions(g)
		}
		return true
	}
	if c.updateBranchSearch(g, actionsBlocked) || actionsBlocked {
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
	if len(b.matches) == 0 {
		return padding(8, 8, c.label("No matching branches", 13, c.colors.muted))(g)
	}
	return vertical.Layout(g,
		layout.Rigid(func(g ctx) dim {
			if b.pinned == 0 {
				return dim{}
			}
			return layout.Inset{Top: 4, Bottom: 4}.Layout(g, func(g ctx) dim {
				return c.branchEntry(g, 0)
			})
		}),
		layout.Rigid(func(g ctx) dim {
			count := len(b.matches) - b.pinned
			return material.List(c.theme, &b.list).Layout(g, count, func(g ctx, i int) dim {
				visible := i + b.pinned
				return vertical.Layout(g, layout.Rigid(func(g ctx) dim {
					if i != 0 && i != b.local {
						return dim{}
					}
					ref := b.refs[b.matches[visible]]
					title, n := "Local", b.local
					if ref.Remote {
						title, n = "Remote tracking", count-b.local
					}
					return padding(9, 7, c.title(fmt.Sprintf("%s   %d", title, n), 12, c.colors.muted))(g)
				}), layout.Rigid(func(g ctx) dim { return c.branchEntry(g, visible) }))
			})
		}))
}

func (c *client) branchEntry(g ctx, visible int) dim {
	b := &c.browser
	i := b.matches[visible]
	ref := b.refs[i]
	bg, fg, icon := c.colors.raised, c.colors.ink, branchIcon
	if ref.Current {
		bg, icon = c.colors.selected, buttonIcons[commit]
	}
	var edge uint32
	switch {
	case b.highlight == visible && g.Focused(&b.search):
		bg, edge = c.colors.selected, c.colors.muted
	case b.rows[i].selectBranch.Hovered():
		bg = c.colors.selected
	case ref.Default && !ref.Current:
		bg = c.colors.panel
	}
	g.Constraints.Min.X = g.Constraints.Max.X
	rowContext := g
	if c.busy {
		rowContext = g.Disabled()
	}
	row := b.rows[i].selectBranch.Layout(rowContext, surface(bg, edge, 6, padding(9, 9, func(g ctx) dim {
		return horizontal.Layout(g,
			layout.Rigid(glyph(icon, 16, fg)),
			layout.Flexed(1, padding(9, 0, func(g ctx) dim {
				if ref.Default {
					return c.title(ref.Name, 14, fg)(g)
				}
				return c.label(ref.Name, 14, fg)(g)
			})),
			layout.Rigid(func(g ctx) dim {
				if !ref.Default {
					return dim{}
				}
				return layout.Inset{Right: 8}.Layout(g, surface(c.colors.addBG, 0, 4, padding(6, 3, c.title("Default", 12, c.colors.added))))
			}),
			layout.Rigid(func(g ctx) dim {
				if !ref.UpstreamGone {
					return dim{}
				}
				return padding(6, 0, c.label("Upstream missing", 12, c.colors.modified))(g)
			}),
			layout.Rigid(c.label(ref.Hash, 12, c.colors.muted)))
	})))
	if rowContext.Enabled() {
		defer clip.Rect{Max: row.Size}.Push(g.Ops).Pop()
		pass := pointer.PassOp{}.Push(g.Ops)
		event.Op(g.Ops, &b.rows[i])
		pass.Pop()
	}
	return row
}
