package main

import (
	"fmt"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
	"strings"
)

const integrate action = -20

type integrationUI struct {
	pick, tab, ours, theirs, resolved, proceed, abort, confirm, cancel widget.Clickable
	stashAll, discardAll                                               widget.Clickable
	pending                                                            git.Integration
	prompt                                                             string
	root                                                               string
}

func (c *client) canIntegrate() bool {
	return !c.busy && c.status.Operation == "" && c.status.Conflicts == 0 && !c.status.Initial && c.remote.Branch != ""
}

func (c *client) askIntegration(verb, target string) {
	u := &c.integration
	c.browser.close()
	u.root = c.status.Root
	u.pending = git.Integration{Verb: verb, Target: target, Branch: c.status.Branch, Operation: c.status.Operation, Path: c.state.Selected}
	current, _, _ := strings.Cut(c.status.Branch, "...")
	switch verb {
	case "merge":
		u.prompt = "Merge " + target + " into " + current + " locally?"
	case "rebase":
		u.prompt = "Rebase " + current + " onto " + target + "? This rewrites local commits."
	case "cherry-pick":
		u.prompt = "Apply " + target[:min(10, len(target))] + " to " + current + " as a new commit?"
	case "abort":
		u.prompt = "Abort " + c.status.Operation + "? Resolution edits may be lost."
	case "continue":
		u.prompt = "Continue " + c.status.Operation + " with all staged changes?"
	case "resolved":
		u.prompt = "Stage the current file or its deletion as resolved? " + c.state.Selected
	default:
		a, b := c.sideNames()
		if verb == "theirs" {
			a = b
		}
		u.prompt = a + "? This replaces the entire file or accepts its deletion. " + c.state.Selected
	}
}

func (c *client) sideNames() (string, string) {
	if c.status.Operation == "rebase" {
		return "Use rebased base", "Use replayed commit"
	}
	return "Use current", "Use incoming"
}

func (c *client) updateIntegration(g ctx, blocked bool) bool {
	u := &c.integration
	if u.prompt != "" {
		if u.root != c.status.Root || u.pending.Branch != c.status.Branch || u.pending.Operation != c.status.Operation || u.cancel.Clicked(g) {
			u.prompt = ""
			return true
		}
		if u.confirm.Clicked(g) && !blocked {
			if u.pending.Verb == "stash-all" {
				u.prompt = ""
				c.load("", stashAll)
				return true
			}
			if u.pending.Verb == "discard-all" {
				u.prompt = ""
				c.load("", discardAll)
				return true
			}
			u.prompt = ""
			c.load(u.pending.Path, integrate)
		}
		return true
	}
	if c.browser.open || c.library.open || c.publish.open || c.fileMenu.open {
		return false
	}
	if u.tab.Clicked(g) {
		c.switchTab(git.Conflicts)
		return true
	}
	if blocked {
		return false
	}
	switch {
	case u.stashAll.Clicked(g) && c.view == git.Changes && c.state.ChangedCount > 0:
		u.root = c.status.Root
		u.pending = git.Integration{Verb: "stash-all", Branch: c.status.Branch}
		u.prompt = "Stash all local changes, including initialized submodule edits?"
	case u.discardAll.Clicked(g) && c.view == git.Changes && c.state.ChangedCount > 0:
		u.root = c.status.Root
		u.pending = git.Integration{Verb: "discard-all", Branch: c.status.Branch}
		u.prompt = "Permanently discard all staged, unstaged and untracked changes, including submodule edits?"
	case u.pick.Clicked(g) && commitTab(c.view) && c.canIntegrate():
		c.askIntegration("cherry-pick", c.revisions.data.selected.ID)
	case u.abort.Clicked(g):
		c.askIntegration("abort", "")
	case u.proceed.Clicked(g):
		c.askIntegration("continue", "")
	case c.view != git.Conflicts || c.state.Selected == "":
		return false
	case u.ours.Clicked(g):
		c.askIntegration("ours", "")
	case u.theirs.Clicked(g):
		c.askIntegration("theirs", "")
	case u.resolved.Clicked(g):
		c.askIntegration("resolved", "")
	default:
		return false
	}
	return true
}

func (c *client) integrationBar(g ctx) dim {
	u := &c.integration
	if u.prompt != "" {
		return horizontal.Layout(g, layout.Flexed(1, padding(10, 4, material.Label(c.theme, 14, u.prompt).Layout)),
			layout.Rigid(c.branchButton(&u.confirm, "Confirm", !c.busy)), layout.Rigid(c.branchButton(&u.cancel, "Cancel", true)))
	}
	n, operation := c.status.Conflicts, c.status.Operation
	if n == 0 && operation == "" && c.view != git.Conflicts {
		return dim{}
	}
	message := "All conflicts resolved"
	color := c.colors.added
	if n > 0 {
		message = "Unresolved files need your attention"
		color = c.colors.removed
	}
	if operation != "" {
		message = operation + " in progress · " + message
	}
	parts := []layout.FlexChild{layout.Rigid(c.branchButton(&u.tab, fmt.Sprintf("Conflicts (%d)", n), true)), layout.Flexed(1, padding(8, 4, c.title(message, 14, color)))}
	if operation != "" {
		parts = append(parts, layout.Rigid(c.branchButton(&u.proceed, "Continue", !c.busy && n == 0)), layout.Rigid(c.branchButton(&u.abort, "Abort…", !c.busy)))
	}
	return horizontal.Layout(g, parts...)
}

func (c *client) conflictPanel(g ctx) dim {
	u := &c.integration
	a, b := c.sideNames()
	enabled := !c.busy && c.state.Selected != ""
	return c.changesSplit.layout(g, c.colors, layout.Horizontal, .32, 210, 465, c.box(func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(c.title("Double-click to edit", 13, c.colors.muted)), layout.Flexed(1, func(g ctx) dim {
			return material.List(c.theme, &c.lists[0]).Layout(g, len(c.items), func(g ctx, i int) dim {
				f := c.state.Files[i]
				return c.revisionRow(g, &c.items[i].row, f.Path, f.Code, f.Path == c.state.Selected)
			})
		}))
	}), c.box(func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(c.title(c.state.Selected, 14, c.colors.ink)), layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g, layout.Rigid(c.branchButton(&u.ours, a, enabled)), layout.Rigid(c.branchButton(&u.theirs, b, enabled)), layout.Rigid(c.branchButton(&u.resolved, "Mark resolved", enabled)))
		}), layout.Flexed(1, c.diff))
	}))
}
