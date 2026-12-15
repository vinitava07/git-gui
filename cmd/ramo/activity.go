package main

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	"ramo/internal/git"
)

var dismissIcon = symbol(icons.NavigationClose)

type operationOutcome int

const (
	outcomeNeutral operationOutcome = iota
	outcomeSuccess
	outcomeFailure
)

func actionActivity(action action, view git.View, branchAction string) string {
	switch branchAction {
	case "Create":
		return "Creating branch…"
	case "Switch":
		return "Switching branches…"
	case "Rename":
		return "Renaming branch…"
	case "Delete":
		return "Deleting branch…"
	}
	switch action {
	case fetchRemote:
		return "Fetching from remote…"
	case syncAfterSwitch, syncAfterStashSwitch:
		return "Branch switched. Syncing with remote…"
	case pullRemote:
		return "Pulling from upstream…"
	case pushRemote:
		return "Pushing commits…"
	case publishRemote:
		return "Publishing branch…"
	case toggle:
		if view == git.Staged {
			return "Unstaging selected files…"
		}
		return "Staging selected files…"
	case commit:
		return "Creating commit…"
	case uncommit:
		return "Undoing last commit…"
	case stashFile:
		return "Stashing file changes…"
	case stashApply:
		return "Applying stash…"
	case stashPop:
		return "Popping stash…"
	case stashDrop:
		return "Dropping stash…"
	case discardFile:
		return "Discarding file changes…"
	case openFile:
		return "Opening file…"
	default:
		return "Reading repository…"
	}
}

func (c *client) activityBar(g ctx) dim {
	message := c.notice
	bg, fg := c.colors.raised, c.colors.ink
	switch {
	case c.busy:
		message = c.activity
	case c.remoteOutcome == outcomeSuccess:
		bg, fg = c.colors.addBG, c.colors.added
	case c.remoteOutcome == outcomeFailure:
		bg, fg = c.colors.removeBG, c.colors.removed
	}
	return layout.Inset{Left: 6, Right: 6, Bottom: 8}.Layout(g, func(g ctx) dim {
		size := g.Constraints.Constrain(image.Pt(g.Constraints.Max.X, g.Dp(38)))
		g.Constraints = layout.Exact(size)
		if message == "" {
			return layout.E.Layout(g, c.pullRequestStatus)
		}
		return surface(bg, c.colors.border, 4, padding(12, 4, func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Rigid(func(g ctx) dim {
					if !c.busy {
						return dim{}
					}
					loader := material.Loader(c.theme)
					return layout.Inset{Right: 8}.Layout(g, func(g ctx) dim {
						size := g.Dp(16)
						g.Constraints = layout.Exact(image.Pt(size, size))
						return loader.Layout(g)
					})
				}),
				layout.Flexed(1, c.title(message, 14, fg)),
				layout.Rigid(func(g ctx) dim {
					if c.busy {
						return dim{}
					}
					return c.dismissNotice.Layout(g, func(g ctx) dim {
						semantic.LabelOp("Dismiss status message").Add(g.Ops)
						buttonBG := bg
						if c.dismissNotice.Hovered() || g.Focused(&c.dismissNotice) {
							buttonBG = c.colors.selected
						}
						return surface(buttonBG, 0, 4, padding(6, 6, glyph(dismissIcon, 16, c.colors.ink)))(g)
					})
				}),
				layout.Rigid(c.pullRequestStatus))
		}))(g)
	})
}
