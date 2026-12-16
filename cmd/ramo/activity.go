package main

import (
	"gioui.org/io/clipboard"
	"image"
	"io"
	"regexp"
	"strings"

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

func actionActivity(action action, view git.View, branchAction branchOperation) string {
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
	case stashClear:
		return "Clearing all stashes…"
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

var remoteURL = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s<>'"]+`)

func (c *client) updateErrorDetails(g ctx) {
	if c.detailsButton.Clicked(g) {
		c.showErrorDetail = !c.showErrorDetail
	}
	if c.copyError.Clicked(g) && c.errorDetail != "" {
		g.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(c.errorDetail))})
	}
}

func (c *client) activityBar(g ctx) dim {
	if c.showErrorDetail && c.errorDetail != "" && !c.busy {
		return vertical.Layout(g,
			layout.Rigid(c.branchButton(&c.detailsButton, "Close details", true)),
			layout.Rigid(c.branchButton(&c.copyError, "Copy error", true)),
			layout.Rigid(func(g ctx) dim {
				label := material.Label(c.theme, 13, c.errorDetail)
				label.MaxLines = 5
				label.Color = rgb(c.colors.ink)
				return label.Layout(g)
			}))
	}
	message := c.notice
	if message == "" && c.refresh.failure != "" {
		message = "Automatic refresh failed. Use Refresh to retry."
		if !c.refresh.lastSuccess.IsZero() {
			message += " Last updated " + c.refresh.lastSuccess.Format("15:04:05") + "."
		}
	}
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
			return layout.E.Layout(g, func(g ctx) dim {
				g.Constraints.Min.Y = 0
				return c.pullRequestStatus(g)
			})
		}
		return surface(bg, c.colors.border, 4, padding(12, 0, func(g ctx) dim {
			return layout.Center.Layout(g, func(g ctx) dim {
				g.Constraints.Min.X = g.Constraints.Max.X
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
						if c.busy || c.errorDetail == "" {
							return dim{}
						}
						return c.branchButton(&c.detailsButton, "Details", true)(g)
					}),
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
			})
		}))(g)
	})
}
