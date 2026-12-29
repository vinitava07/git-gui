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
	case recoverIndex:
		return "Checking the Git index lock…"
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
		c.lockPrompt = false
	}
	if c.showErrorDetail && c.lock.Path != "" && !c.busy {
		switch {
		case c.cancelLock.Clicked(g):
			c.lockPrompt = false
		case c.recoverLock.Clicked(g):
			c.lockPrompt = true
		case c.confirmLock.Clicked(g) && c.lockPrompt:
			c.lockPrompt = false
			c.load(c.state.Selected, recoverIndex)
		}
	}
	if c.copyError.Clicked(g) && c.errorDetail != "" {
		g.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(c.errorDetail))})
	}
}

func (c *client) activityBar(g ctx) dim {
	if c.showErrorDetail && c.errorDetail != "" && !c.busy {
		return vertical.Layout(g,
			layout.Rigid(func(g ctx) dim {
				buttons := []layout.FlexChild{layout.Rigid(c.branchButton(&c.detailsButton, "Close details", true)), layout.Rigid(c.branchButton(&c.copyError, "Copy error", true))}
				if c.lock.Path != "" {
					if c.lockPrompt {
						buttons = append(buttons, layout.Rigid(c.branchButton(&c.confirmLock, "Move lock to backup", true)), layout.Rigid(c.branchButton(&c.cancelLock, "Cancel", true)))
					} else {
						buttons = append(buttons, layout.Rigid(c.branchButton(&c.recoverLock, "Recover index lock…", true)))
					}
				}
				return horizontal.Layout(g, buttons...)
			}),
			layout.Rigid(func(g ctx) dim {
				if !c.lockPrompt {
					return dim{}
				}
				return material.Label(c.theme, 13, "Close other Git tools first. Only continue if no Git task is running. Locks must be unchanged and at least five minutes old.\n"+c.lock.Path).Layout(g)
			}),
			layout.Rigid(func(g ctx) dim {
				ed := &c.errorEditor
				ed.ReadOnly = true
				if ed.Text() != c.errorDetail {
					ed.SetText(c.errorDetail)
					ed.SetCaret(0, 0)
				}
				g.Constraints.Max.Y = min(g.Constraints.Max.Y, g.Dp(140))
				g.Constraints.Min.X = g.Constraints.Max.X
				style := material.Editor(c.theme, ed, "")
				style.TextSize = 13
				style.Color = rgb(c.colors.ink)
				return padding(8, 5, style.Layout)(g)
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
	showingProgress := false
	switch {
	case c.busy:
		message = c.activity
		showingProgress = true
	case c.remoteOutcome == outcomeSuccess:
		bg, fg = c.colors.addBG, c.colors.added
	case c.remoteOutcome == outcomeFailure:
		bg, fg = c.colors.removeBG, c.colors.removed
	}
	if message == "" {
		if bgSummary := c.backgroundActivitySummary(); bgSummary != "" {
			message = bgSummary
			showingProgress = true
		}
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
						if !showingProgress {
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
						if showingProgress || c.errorDetail == "" {
							return dim{}
						}
						return c.branchButton(&c.detailsButton, "Details", true)(g)
					}),
					layout.Rigid(func(g ctx) dim {
						if showingProgress {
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
