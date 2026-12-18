package main

import (
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

type moduleEdit struct {
	action       git.SubmoduleAction
	path, remote string
}

func (e moduleEdit) progress() string {
	switch e.action {
	case git.StashModuleFiles:
		return "Stashing submodule edits…"
	case git.AddSubmodule:
		return "Adding submodule…"
	case git.UpdateSubmodule:
		return "Updating submodule…"
	case git.SetSubmoduleBranch:
		return "Saving tracking branch…"
	case git.RestoreSubmodule:
		return "Restoring recorded commit…"
	case git.UpdateAllSubmodules:
		return "Updating all submodules…"
	case git.SyncSubmodule:
		return "Syncing submodule URLs…"
	case git.CleanSubmodule:
		return "Cleaning submodule…"
	default:
		return "Removing submodule…"
	}
}

func (e moduleEdit) completed() string {
	switch e.action {
	case git.AddSubmodule:
		return "Submodule added and staged."
	case git.StashModuleFiles:
		return "Local edits saved. Open the submodule to access its Stashes."
	case git.UpdateSubmodule:
		return "Submodule updated. Review parent changes."
	case git.SetSubmoduleBranch:
		return "Tracking saved in .gitmodules. Click Update to apply."
	case git.RestoreSubmodule:
		return "Recorded commit restored."
	case git.UpdateAllSubmodules:
		return "All submodules updated. Review parent changes."
	case git.SyncSubmodule:
		return "Submodule URLs synced."
	case git.CleanSubmodule:
		return "Submodule cleanup complete."
	default:
		return "Submodule removal staged."
	}
}

type moduleData struct {
	entries []git.Submodule
	err     error
}

type moduleRow struct {
	open, update, sync, clean, remove, branch, restore, stash widget.Clickable
}

type moduleView struct {
	errorText         widget.Selectable
	data              moduleData
	loading           bool
	rows              []moduleRow
	list              widget.List
	err               error
	adding            bool
	pending           moduleEdit
	url, path, branch widget.Editor
	add               widget.Clickable
	updateAll         widget.Clickable
	confirm           widget.Clickable
	cancel            widget.Clickable
}

func (v *moduleView) populate(data moduleData) {
	if !slices.Equal(v.data.entries, data.entries) {
		v.rows = make([]moduleRow, len(data.entries))
	}
	v.data = data
	v.loading = false
	v.list.Axis = layout.Vertical
}

func (v *moduleView) finish(edit moduleEdit, err error) {
	v.err = err
	if err == nil {
		v.closeForm()
	} else if edit.action == git.RemoveSubmodule || edit.action == git.CleanSubmodule {
		v.pending = moduleEdit{}
	}
}

func (v *moduleView) closeForm() {
	v.adding, v.pending = false, moduleEdit{}
	v.url.SetText("")
	v.path.SetText("")
	v.err = nil
}

func (c *client) updateSubmodules(g ctx) bool {
	if c.view != git.SubmoduleView {
		return false
	}
	v := &c.modules
	if c.state.Root == "" || v.loading {
		return true
	}
	submit := func(edit moduleEdit) {
		c.runRepositoryAction("", reload, branchEdit{}, edit)
	}
	if v.adding || v.pending.action != 0 {
		switch {
		case v.cancel.Clicked(g):
			v.closeForm()
		case v.confirm.Clicked(g):
			if v.adding {
				if remote := strings.TrimSpace(v.url.Text()); remote != "" {
					submit(moduleEdit{action: git.AddSubmodule, remote: remote, path: strings.TrimSpace(v.path.Text())})
				}
			} else {
				edit := v.pending
				if edit.action == git.SetSubmoduleBranch {
					edit.remote = strings.TrimSpace(v.branch.Text())
				}
				submit(edit)
			}
		}
		return true
	}
	if v.add.Clicked(g) {
		v.adding, v.err = true, nil
		v.url.SingleLine, v.path.SingleLine = true, true
		return true
	}
	if v.updateAll.Clicked(g) && v.data.err == nil && len(v.data.entries) > 0 {
		submit(moduleEdit{action: git.UpdateAllSubmodules})
		return true
	}
	for i, entry := range v.data.entries {
		row := &v.rows[i]
		switch {
		case row.open.Clicked(g) && entry.Initialized:
			c.openRepository(filepath.Join(c.state.Root, filepath.FromSlash(entry.Path)), "")
		case row.branch.Clicked(g):
			v.pending, v.err = moduleEdit{action: git.SetSubmoduleBranch, path: entry.Path}, nil
			v.branch.SingleLine = true
			v.branch.SetText(entry.Branch)
		case row.restore.Clicked(g):
			submit(moduleEdit{action: git.RestoreSubmodule, path: entry.Path})
		case row.update.Clicked(g):
			submit(moduleEdit{action: git.UpdateSubmodule, path: entry.Path})
		case row.sync.Clicked(g) && entry.Initialized:
			submit(moduleEdit{action: git.SyncSubmodule, path: entry.Path})
		case row.stash.Clicked(g) && entry.Initialized:
			submit(moduleEdit{action: git.StashModuleFiles, path: entry.Path})
		case row.clean.Clicked(g) && entry.Initialized:
			v.pending, v.err = moduleEdit{action: git.CleanSubmodule, path: entry.Path}, nil
		case row.remove.Clicked(g):
			v.pending, v.err = moduleEdit{action: git.RemoveSubmodule, path: entry.Path}, nil
		default:
			continue
		}
		break
	}
	return true
}

func (c *client) submodulePanel(g ctx) dim {
	v := &c.modules
	button := func(b *widget.Clickable, label string, enabled bool) layout.FlexChild {
		return layout.Rigid(c.branchButton(b, label, enabled && !c.busy))
	}
	return c.box(func(g ctx) dim {
		return vertical.Layout(g,
			layout.Rigid(func(g ctx) dim {
				ready := c.state.Root != "" && !v.loading && !v.adding && v.pending.action == 0
				return horizontal.Layout(g, layout.Flexed(1, c.title("Submodules", 15, c.colors.ink)),
					button(&v.updateAll, "Update all", ready && v.data.err == nil && len(v.data.entries) > 0),
					button(&v.add, "Add submodule…", ready))
			}),
			layout.Rigid(func(g ctx) dim {
				err := v.err
				if err == nil {
					err = c.moduleOperationErr
				}
				if err == nil {
					err = v.data.err
				}
				if err == nil {
					return dim{}
				}
				label := material.Label(c.theme, 13, err.Error())
				label.State = &v.errorText
				label.Color, label.MaxLines = rgb(c.colors.removed), 5
				return padding(4, 8, label.Layout)(g)
			}),
			layout.Flexed(1, func(g ctx) dim {
				switch {
				case c.state.Root == "":
					return padding(4, 8, c.label("Open a repository to view its submodules.", 13, c.colors.muted))(g)
				case v.adding:
					return c.submoduleAddForm(g)
				case v.pending.action == git.SetSubmoduleBranch:
					return vertical.Layout(g,
						layout.Rigid(c.title("Tracking branch · "+v.pending.path, 15, c.colors.ink)),
						layout.Rigid(padding(3, 6, c.label("Enter a branch without origin/. Use . to follow the parent branch.", 13, c.colors.muted))),
						layout.Rigid(c.workflowField(&v.branch, "Leave empty to use the recorded commit")),
						layout.Rigid(padding(3, 6, c.label("Save edits .gitmodules. Click Update afterwards to check out the revision.", 13, c.colors.muted))),
						layout.Rigid(func(g ctx) dim {
							return horizontal.Layout(g, button(&v.confirm, "Save branch", true), button(&v.cancel, "Cancel", true))
						}))
				case v.pending.action != 0:
					title, label := "Remove "+v.pending.path+"?", "Remove submodule"
					detail := "This removes the checkout and stages changes in the parent repository."
					if v.pending.action == git.CleanSubmodule {
						title, label = "Clean local changes in "+v.pending.path+"?", "Discard changes and clean"
						detail = "Discard staged and unstaged edits and delete untracked files in this submodule. This keeps its current commit, ignored untracked files, and nested checkouts."
					}
					description := material.Label(c.theme, 13, detail)
					description.Color = rgb(c.colors.muted)
					return vertical.Layout(g,
						layout.Rigid(padding(4, 8, c.title(title, 15, c.colors.ink))),
						layout.Rigid(padding(4, 4, description.Layout)),
						layout.Rigid(func(g ctx) dim {
							return horizontal.Layout(g, button(&v.confirm, label, true), button(&v.cancel, "Cancel", true))
						}))
				case v.loading:
					return padding(4, 8, c.label("Reading submodules…", 13, c.colors.muted))(g)
				case len(v.data.entries) == 0:
					if v.data.err != nil {
						return dim{}
					}
					return padding(4, 8, c.label("No submodules in this repository.", 13, c.colors.muted))(g)
				}
				return material.List(c.theme, &v.list).Layout(g, len(v.rows), func(g ctx, i int) dim {
					entry, row := v.data.entries[i], &v.rows[i]
					state, update := "Not initialized", "Initialize"
					if entry.Initialized {
						state, update = "Initialized", "Update"
					}
					tracking := "Pinned"
					if entry.Branch != "" {
						tracking = "Tracking " + entry.Branch
						if entry.Branch == "." {
							tracking = "Tracking parent branch"
						}
						update = "Update branch"
					}
					revision := entry.Revision[:min(12, len(entry.Revision))]
					return surface(c.colors.panel, c.colors.border, 4, padding(8, 5, func(g ctx) dim {
						return vertical.Layout(g,
							layout.Rigid(c.title(entry.Path, 14, c.colors.ink)),
							layout.Rigid(c.label(tracking+" · "+state+" · Recorded commit "+revision, 12, c.colors.muted)),
							layout.Rigid(func(g ctx) dim {
								return horizontal.Layout(g,
									button(&row.branch, "Branch…", true), button(&row.open, "Open", entry.Initialized),
									button(&row.update, update, true),
									button(&row.restore, "Restore recorded", entry.Initialized))
							}),
							layout.Rigid(func(g ctx) dim {
								return horizontal.Layout(g, button(&row.sync, "Sync URL", entry.Initialized),
									button(&row.stash, "Stash local edits", entry.Initialized), button(&row.clean, "Clean local changes…", entry.Initialized),
									button(&row.remove, "Remove…", true))
							}))
					}))(g)
				})
			}))
	})(g)
}

func (c *client) submoduleAddForm(g ctx) dim {
	v := &c.modules
	field := func(e *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(g ctx) dim {
			editor := material.Editor(c.theme, e, hint)
			editor.HintColor = rgb(c.colors.muted)
			g.Constraints.Min.X = g.Constraints.Max.X
			return padding(4, 4, surface(c.colors.canvas, c.colors.border, 4, padding(8, 8, editor.Layout)))(g)
		})
	}
	return vertical.Layout(g,
		field(&v.url, "Repository URL (HTTPS, HTTP, or SSH)"),
		field(&v.path, "Path inside this repository (optional)"),
		layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Rigid(c.branchButton(&v.confirm, "Add and stage", !c.busy && strings.TrimSpace(v.url.Text()) != "")),
				layout.Rigid(c.branchButton(&v.cancel, "Cancel", !c.busy)))
		}))
}
