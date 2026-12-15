package main

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type branchSwitchPrompt struct {
	edit                branchEdit
	err                 error
	move, stash, cancel widget.Clickable
}

func (c *client) updateBranchSwitchPrompt(g ctx) {
	p := &c.browser.switchPrompt
	edit := p.edit
	switch {
	case p.cancel.Clicked(g):
		c.browser.switchPrompt = branchSwitchPrompt{}
		return
	case p.move.Clicked(g):
		edit.switchMode = git.MoveBranchChanges
	case p.stash.Clicked(g):
		edit.switchMode = git.StashBranchChanges
	default:
		return
	}
	c.browser.close()
	c.runAction("", reload, edit)
}

func (c *client) branchSwitchContents(g ctx) dim {
	p := &c.browser.switchPrompt
	return vertical.Layout(g,
		layout.Rigid(padding(4, 6, c.title("Switch to "+p.edit.target+"?", 15, c.colors.ink))),
		layout.Rigid(func(g ctx) dim {
			description := material.Label(c.theme, 13, "Move your local changes with you, or save them in Stashes before switching.")
			description.Color = rgb(c.colors.muted)
			return padding(4, 6, description.Layout)(g)
		}),
		layout.Rigid(func(g ctx) dim {
			if p.err == nil {
				return dim{}
			}
			label := material.Label(c.theme, 13, p.err.Error())
			label.Color, label.MaxLines = rgb(c.colors.removed), 5
			return padding(4, 4, label.Layout)(g)
		}),
		layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Rigid(c.branchButton(&p.move, "Move changes", !c.busy)),
				layout.Rigid(c.branchButton(&p.stash, "Stash and switch", !c.busy)),
				layout.Rigid(c.branchButton(&p.cancel, "Cancel", !c.busy)))
		}))
}
