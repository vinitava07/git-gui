package main

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var branchSearchIcon = symbol(icons.ActionSearch)

func branchQuery(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

func (b *branchBrowser) moveHighlight(step int) {
	if len(b.matches) == 0 {
		return
	}
	if b.highlight < 0 && step < 0 {
		b.highlight = len(b.matches) - 1
	} else {
		b.highlight = min(len(b.matches)-1, max(0, b.highlight+step))
	}
	i := b.highlight - b.pinned
	if i < 0 {
		return
	}
	if i < b.list.Position.First || i >= b.list.Position.First+b.list.Position.Count {
		b.list.ScrollTo(i)
	}
}

func (c *client) updateBranchSearch(g ctx, actionsBlocked bool) bool {
	b := &c.browser
	if b.clearSearch.Clicked(g) {
		b.search.SetText("")
		b.searchFocus = true
	}
	var directions []int
	for {
		raw, ok := g.Event(
			key.Filter{Focus: &b.search, Name: key.NameDownArrow},
			key.Filter{Focus: &b.search, Name: key.NameUpArrow},
		)
		if !ok {
			break
		}
		if e, ok := raw.(key.Event); ok && e.State == key.Press {
			step := 1
			if e.Name == key.NameUpArrow {
				step = -1
			}
			directions = append(directions, step)
		}
	}
	submit := false
	for {
		e, ok := b.search.Update(g)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	if b.query != branchQuery(b.search.Text()) {
		b.filterBranches()
	}
	for _, step := range directions {
		b.moveHighlight(step)
	}
	if !actionsBlocked && submit && b.highlight >= 0 && b.highlight < len(b.matches) {
		target := b.refs[b.matches[b.highlight]]
		if !target.Current {
			c.selectBranch(target)
			return true
		}
	}
	return false
}

func (c *client) branchPickerHeader(g ctx) dim {
	b := &c.browser
	return horizontal.Layout(g,
		layout.Flexed(1, padding(3, 3, func(g ctx) dim {
			if b.searchFocus && g.Enabled() {
				g.Execute(key.FocusCmd{Tag: &b.search})
				b.searchFocus = false
			}
			g.Constraints.Min.X = g.Constraints.Max.X
			edge := c.colors.border
			if g.Focused(&b.search) {
				edge = c.colors.muted
			}
			return surface(c.colors.canvas, edge, 5, padding(8, 6, func(g ctx) dim {
				editor := material.Editor(c.theme, &b.search, "Find a branch")
				editor.TextSize = 14
				editor.HintColor = rgb(c.colors.muted)
				return horizontal.Layout(g,
					layout.Rigid(padding(2, 0, glyph(branchSearchIcon, 16, c.colors.muted))),
					layout.Flexed(1, padding(4, 0, editor.Layout)))
			}))(g)
		})),
		layout.Rigid(func(g ctx) dim {
			if b.search.Text() == "" {
				return dim{}
			}
			return c.branchButton(&b.clearSearch, "Clear", true)(g)
		}),
		layout.Rigid(c.branchButton(&b.create, "New branch", !c.busy && !c.state.Initial)),
	)
}
