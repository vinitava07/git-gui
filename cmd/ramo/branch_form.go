package main

import (
	"context"
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type branchOperation string

type branchEdit struct {
	kind         branchOperation
	target, name string
	remote       bool
	switchMode   git.BranchSwitchMode
}

func (e branchEdit) run(ctx context.Context, root string) error {
	switch e.kind {
	case "Create":
		return git.CreateBranch(ctx, root, e.name)
	case "Rename":
		return git.RenameBranch(ctx, root, e.target, e.name)
	case "Delete":
		return git.DeleteBranch(ctx, root, e.target)
	default:
		return fmt.Errorf("Unknown branch action %q", e.kind)
	}
}

type branchForm struct {
	kind            branchOperation
	target, err     string
	name            widget.Editor
	confirm, cancel widget.Clickable
	focus           bool
}

func (f *branchForm) reset() { *f = branchForm{} }

func (f *branchForm) start(kind branchOperation, target string) {
	f.reset()
	f.kind, f.target = kind, target
	f.name.SingleLine = true
	f.name.Submit = true
	f.name.SetText(target)
	f.focus = kind != "Delete"
}

func (f *branchForm) ready() bool {
	name := strings.TrimSpace(f.name.Text())
	return f.kind == "Delete" || name != "" && name != f.target
}

func (c *client) updateBranchForm(g ctx) {
	f := &c.browser.form
	if f.cancel.Clicked(g) {
		f.reset()
		c.browser.searchFocus = true
		return
	}
	submit := f.confirm.Clicked(g)
	if f.kind != "Delete" {
		for {
			event, ok := f.name.Update(g)
			if !ok {
				break
			}
			if _, ok := event.(widget.SubmitEvent); ok {
				submit = true
			}
		}
	}
	if submit && f.ready() {
		f.err = ""
		c.runAction(c.state.Selected, reload, branchEdit{kind: f.kind, target: f.target, name: strings.TrimSpace(f.name.Text())})
	}
}

func (c *client) branchButton(button *widget.Clickable, title string, enabled bool) layout.Widget {
	return func(g ctx) dim {
		bg, fg, edge := c.colors.buttonFill, c.colors.ink, c.colors.buttonEdge
		if !enabled {
			g = g.Disabled()
			bg, fg, edge = c.colors.canvas, c.colors.muted, c.colors.border
		}
		if enabled && button.Hovered() {
			bg = c.colors.selected
		}
		return padding(3, 3, func(g ctx) dim {
			return button.Layout(g, surface(bg, edge, 4, padding(8, 5, c.title(title, 13, fg))))
		})(g)
	}
}

func (c *client) branchContents(g ctx) dim {
	if c.browser.switchPrompt.edit.kind != "" {
		return c.branchSwitchContents(g)
	}
	f := &c.browser.form
	if f.kind == "" {
		return vertical.Layout(g,
			layout.Rigid(c.branchPickerHeader),
			layout.Rigid(func(g ctx) dim {
				if c.lastFetch.IsZero() {
					return dim{}
				}
				return padding(6, 4, c.label("Last fetched "+c.lastFetch.Format("15:04:05"), 12, c.colors.muted))(g)
			}),
			layout.Rigid(c.branchList))
	}
	message := "Create a branch from HEAD."
	if f.kind == "Rename" {
		message = "Rename " + f.target
	}
	if f.kind == "Delete" {
		message = "Delete " + f.target + "?"
	}
	return padding(5, 5, func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(padding(4, 6, c.title(message, 15, c.colors.ink))),
			layout.Rigid(func(g ctx) dim {
				if f.kind == "Delete" {
					return c.label("Git will reject deletion of an unmerged branch.", 13, c.colors.muted)(g)
				}
				if f.focus {
					g.Execute(key.FocusCmd{Tag: &f.name})
					f.focus = false
				}
				editor := material.Editor(c.theme, &f.name, "Branch name")
				editor.HintColor = rgb(c.colors.muted)
				g.Constraints.Min.X = g.Constraints.Max.X
				return surface(c.colors.canvas, c.colors.border, 4, padding(9, 7, editor.Layout))(g)
			}),
			layout.Rigid(func(g ctx) dim {
				if f.err == "" {
					return dim{}
				}
				message := material.Label(c.theme, 13, f.err)
				message.MaxLines = 6
				message.Color = rgb(c.colors.removed)
				return padding(4, 6, message.Layout)(g)
			}),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g,
					layout.Rigid(c.branchButton(&f.confirm, string(f.kind), !c.busy && f.ready())),
					layout.Rigid(c.branchButton(&f.cancel, "Cancel", !c.busy)))
			}))
	})(g)
}
