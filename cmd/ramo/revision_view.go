package main

import (
	"context"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func commitTab(view git.View) bool   { return view == git.History || view == git.Committed }
func revisionTab(view git.View) bool { return commitTab(view) || view == git.Stashes }

type revisionData struct {
	loading         bool
	entries         []git.Revision
	selected        git.Revision
	files           []git.File
	file, diff, err string
}

func readRevisions(ctx context.Context, root string, view git.View, id, file string) revisionData {
	entries, err := git.Revisions(ctx, root, view)
	data := revisionData{entries: entries}
	if err != nil {
		data.err = err.Error()
		return data
	}
	if len(entries) == 0 {
		return data
	}
	data.selected = entries[0]
	for _, entry := range entries {
		if entry.ID == id {
			data.selected = entry
			break
		}
	}
	if view == git.Stashes {
		return data
	}
	return readRevisionDetails(ctx, root, data, file, false)
}

func readRevisionDetails(ctx context.Context, root string, data revisionData, file string, filesLoaded bool) revisionData {
	data.err, data.diff = "", ""
	var err error
	if !filesLoaded {
		data.files, err = git.RevisionFiles(ctx, root, data.selected.ID)
	}
	if err != nil {
		data.err = err.Error()
		return data
	}
	if len(data.files) == 0 {
		data.diff = "No changed files."
		return data
	}
	data.file = data.files[0].Path
	for _, item := range data.files {
		if item.Path == file {
			data.file = item.Path
			break
		}
	}
	data.diff, err = git.RevisionDiff(ctx, root, data.selected.ID, data.file)
	if err != nil {
		data.err = err.Error()
	}
	return data
}

type revisionView struct {
	data                     revisionData
	entries, files           []widget.Clickable
	list, fileList           widget.List
	apply, pop, drop, cancel widget.Clickable
	confirmDrop              bool
	uncommit                 widget.Clickable
	confirmUncommit          bool
}

func (v *revisionView) populate(data revisionData) {
	v.data = data
	v.entries = make([]widget.Clickable, len(data.entries))
	v.files = make([]widget.Clickable, len(data.files))
	v.list.Axis = layout.Vertical
	v.fileList.Axis = layout.Vertical
	v.confirmDrop = false
	v.confirmUncommit = false
}

func stashVerb(action int) string {
	switch action {
	case stashApply:
		return "apply"
	case stashPop:
		return "pop"
	default:
		return "drop"
	}
}

func (c *client) updateRevisions(g ctx) bool {
	if !revisionTab(c.view) {
		return false
	}
	v := &c.revisions
	for i := range v.entries {
		if v.entries[i].Clicked(g) {
			selected := v.data.entries[i]
			if selected == v.data.selected {
				return true
			}
			v.confirmUncommit = false
			v.data.selected = selected
			v.data.err = ""
			if commitTab(c.view) {
				v.data.file = ""
				v.data.files = nil
				v.files = nil
				v.fileList.Position = layout.Position{}
				c.requestRevision(false)
			} else {
				c.tabCache.entries[c.view] = &tabData{snapshot: c.state, revisions: v.data}
				v.confirmDrop = false
			}
			return true
		}
	}
	if c.updateUncommit(g) {
		return true
	}
	for i := range v.files {
		if v.files[i].Clicked(g) {
			path := v.data.files[i].Path
			if v.data.file != path {
				v.data.file = path
				c.requestRevision(true)
			}
			return true
		}
	}
	if c.view == git.Stashes && v.data.selected.ID != "" {
		switch {
		case v.cancel.Clicked(g):
			v.confirmDrop = false
		case v.apply.Clicked(g):
			c.load("", stashApply)
		case v.pop.Clicked(g):
			c.load("", stashPop)
		case v.drop.Clicked(g):
			if v.confirmDrop {
				c.load("", stashDrop)
			} else {
				v.confirmDrop = true
			}
		}
	}
	return true
}

func (c *client) revisionPanel(g ctx) dim {
	v := &c.revisions
	title := "Commits"
	if c.view == git.Committed {
		title = "Local commits"
	}
	if c.view == git.Stashes {
		title = "Stashes"
	}
	return horizontal.Layout(g,
		layout.Flexed(.34, c.box(func(g ctx) dim {
			return vertical.Layout(g,
				layout.Rigid(padding(4, 6, c.title(title, 15, c.colors.ink))),
				layout.Flexed(1, func(g ctx) dim {
					if len(v.entries) == 0 {
						message := "No entries."
						if c.view == git.Committed {
							message = "No local commits outside remote-tracking branches."
						}
						if v.data.loading {
							message = "Loading…"
						}
						return c.label(message, 13, c.colors.muted)(g)
					}
					return material.List(c.theme, &v.list).Layout(g, len(v.entries), func(g ctx, i int) dim {
						entry := v.data.entries[i]
						return c.revisionRow(g, &v.entries[i], entry.Subject, entry.Ref, entry.ID == v.data.selected.ID)
					})
				}))
		})),
		layout.Flexed(.66, c.box(c.revisionDetails)))
}

func (c *client) revisionRow(g ctx, button *widget.Clickable, title, detail string, selected bool) dim {
	bg := c.colors.panel
	if selected || button.Hovered() {
		bg = c.colors.selected
	}
	g.Constraints.Min.X = g.Constraints.Max.X
	return button.Layout(g, surface(bg, 0, 4, padding(6, 6, func(g ctx) dim {
		return vertical.Layout(g, layout.Rigid(c.title(title, 14, c.colors.ink)), layout.Rigid(c.label(detail, 12, c.colors.muted)))
	})))
}

func (c *client) revisionDetails(g ctx) dim {
	v := &c.revisions
	return vertical.Layout(g,
		layout.Rigid(func(g ctx) dim {
			if v.data.err == "" {
				return dim{}
			}
			label := material.Label(c.theme, 13, v.data.err)
			label.Color = rgb(c.colors.removed)
			label.MaxLines = 5
			return padding(4, 6, label.Layout)(g)
		}),
		layout.Rigid(func(g ctx) dim {
			subject := padding(4, 6, c.title(strings.TrimSpace(v.data.selected.Subject), 15, c.colors.ink))
			if !commitTab(c.view) || v.data.file == "" {
				return subject(g)
			}
			mode := "Side by side"
			if c.split {
				mode = "Unified"
			}
			return horizontal.Layout(g, layout.Flexed(1, subject), c.button(changeLayout, mode))
		}),
		layout.Rigid(c.uncommitControls),
		layout.Flexed(1, func(g ctx) dim {
			if v.data.selected.ID == "" {
				return dim{}
			}
			if c.view == git.Stashes {
				return c.stashControls(g)
			}
			return horizontal.Layout(g,
				layout.Flexed(.32, func(g ctx) dim {
					return vertical.Layout(g, layout.Rigid(padding(4, 4, c.title("Changed files", 13, c.colors.ink))),
						layout.Flexed(1, func(g ctx) dim {
							return material.List(c.theme, &v.fileList).Layout(g, len(v.files), func(g ctx, i int) dim {
								file := v.data.files[i]
								return c.revisionRow(g, &v.files[i], file.Path, file.Code, file.Path == v.data.file)
							})
						}))
				}),
				layout.Flexed(.68, c.diff))
		}))
}

func (c *client) stashControls(g ctx) dim {
	v := &c.revisions
	if v.confirmDrop {
		return vertical.Layout(g,
			layout.Rigid(padding(4, 6, c.title("Permanently drop "+v.data.selected.Ref+"?", 14, c.colors.ink))),
			layout.Rigid(func(g ctx) dim {
				return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.drop, "Drop stash", true)), layout.Rigid(c.branchButton(&v.cancel, "Cancel", true)))
			}))
	}
	return horizontal.Layout(g,
		layout.Rigid(c.branchButton(&v.apply, "Apply", true)),
		layout.Rigid(c.branchButton(&v.pop, "Pop", true)),
		layout.Rigid(c.branchButton(&v.drop, "Drop…", true)))
}

func (c *client) canUncommit() bool {
	data := c.revisions.data
	return c.view == git.Committed && c.remote.Branch != "" && len(data.entries) > 0 && data.entries[0].ID == data.selected.ID
}

func (c *client) updateUncommit(g ctx) bool {
	if c.view != git.Committed {
		return false
	}
	v := &c.revisions
	switch {
	case v.cancel.Clicked(g):
		v.confirmUncommit = false
		return true
	case v.uncommit.Clicked(g) && c.canUncommit():
		if v.confirmUncommit {
			c.load(v.data.file, uncommit)
		} else {
			v.confirmUncommit = true
		}
		return true
	}
	return false
}

func (c *client) uncommitControls(g ctx) dim {
	v := &c.revisions
	if c.view != git.Committed || v.data.selected.ID == "" {
		return dim{}
	}
	if !v.confirmUncommit {
		return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.uncommit, "Uncommit latest…", c.canUncommit())))
	}
	return vertical.Layout(g,
		layout.Rigid(padding(4, 5, c.label("Undo the latest commit and return its files to Staged?", 13, c.colors.ink))),
		layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.uncommit, "Uncommit", c.canUncommit())), layout.Rigid(c.branchButton(&v.cancel, "Cancel", true)))
		}))
}
