package main

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func (c *client) updateStash(g ctx) {
	v := &c.revisions
	if v.data.selected.ID == "" {
		return
	}
	if v.confirmDrop {
		if _, ok := g.Event(key.Filter{Name: key.NameEscape}); ok || v.cancel.Clicked(g) {
			v.confirmDrop = false
			return
		}
		if v.confirmDropButton.Clicked(g) {
			c.load("", stashDrop)
		}
		return
	}
	switch {
	case v.apply.Clicked(g):
		c.load(v.data.file, stashApply)
	case v.pop.Clicked(g):
		c.load(v.data.file, stashPop)
	case v.drop.Clicked(g):
		v.confirmDrop = true
	}
}

func (c *client) stashControls(g ctx) dim {
	v := &c.revisions
	if c.view != git.Stashes || v.data.selected.ID == "" {
		return dim{}
	}
	return padding(4, 6, func(g ctx) dim {
		if v.confirmDrop {
			return vertical.Layout(g,
				layout.Rigid(c.label("Permanently drop "+v.data.selected.Ref+"?", 14, c.colors.ink)),
				layout.Rigid(func(g ctx) dim {
					return horizontal.Layout(g,
						layout.Rigid(c.branchButton(&v.confirmDropButton, "Drop stash", !c.busy)),
						layout.Rigid(c.branchButton(&v.cancel, "Cancel", !c.busy)))
				}))
		}
		return vertical.Layout(g,
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g,
					layout.Rigid(c.branchButton(&v.apply, "Apply", !c.busy)),
					layout.Rigid(c.branchButton(&v.pop, "Pop", !c.busy)),
					layout.Rigid(c.branchButton(&v.drop, "Drop…", !c.busy)))
			}),
			layout.Rigid(func(g ctx) dim {
				checkbox := material.CheckBox(c.theme, &v.restoreIndex, "Restore staged changes")
				checkbox.TextSize = 13
				return checkbox.Layout(g)
			}))
	})(g)
}
