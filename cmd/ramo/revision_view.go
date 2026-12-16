package main

import (
	"context"
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func commitTab(view git.View) bool {
	return view == git.History || view == git.Committed || view == git.CommitGraphView
}
func revisionTab(view git.View) bool { return commitTab(view) || view == git.Stashes }

func (c *client) committedCount() string {
	if c.status.LocalCount < 0 {
		return "—"
	}
	return fmt.Sprint(c.status.LocalCount)
}

type revisionData struct {
	page            int
	more            bool
	loading, stash  bool
	entries         []git.Revision
	graph           []git.GraphRow
	selected        git.Revision
	files           []git.File
	file, diff, err string
}

func readRevisions(ctx context.Context, root string, view git.View, previous git.Revision, file string, page int) revisionData {
	data := revisionData{page: page, stash: view == git.Stashes}
	var err error
	if view == git.CommitGraphView {
		data.entries, data.graph, err = git.CommitGraph(ctx, root)
	} else {
		data.entries, data.more, err = git.RevisionPage(ctx, root, view, page)
	}
	if err != nil {
		data.err = err.Error()
		return data
	}
	if len(data.entries) == 0 {
		return data
	}
	data.selected = selectRevision(data.entries, previous)
	return readRevisionDetails(ctx, root, data, file, false)
}

func selectRevision(entries []git.Revision, previous git.Revision) git.Revision {
	// Two stash entries can point at the same commit. Prefer the exact ref when it
	// still matches, then the object ID if an external operation moved the refs.
	for _, entry := range entries {
		if entry == previous {
			return entry
		}
	}
	for _, entry := range entries {
		if entry.ID == previous.ID {
			return entry
		}
	}
	for _, entry := range entries {
		if entry.Ref == previous.Ref {
			return entry
		}
	}
	return entries[0]
}

func readRevisionDetails(ctx context.Context, root string, data revisionData, file string, filesLoaded bool) revisionData {
	data.err, data.diff = "", ""
	var err error
	if !filesLoaded {
		if data.stash {
			data.files, err = git.StashFiles(ctx, root, data.selected.ID)
		} else {
			data.files, err = git.RevisionFiles(ctx, root, data.selected.ID)
		}
	}
	if err != nil {
		data.err = err.Error()
		return data
	}
	if len(data.files) == 0 {
		data.diff = "No changed files."
		return data
	}
	selected := data.files[0]
	for _, item := range data.files {
		if item.Path == file {
			selected = item
			break
		}
	}
	data.file = selected.Path
	if data.stash {
		data.diff, err = git.StashDiff(ctx, root, data.selected.ID, selected)
	} else {
		data.diff, err = git.RevisionDiff(ctx, root, data.selected.ID, data.file)
	}
	if err != nil {
		data.err = err.Error()
	}
	return data
}

type revisionView struct {
	prev, next               widget.Clickable
	menu                     commitMenu
	data                     revisionData
	entries, files           []widget.Clickable
	list, fileList           widget.List
	apply, pop, drop, cancel widget.Clickable
	confirmClear             bool
	clearAll, clearConfirmed widget.Clickable
	confirmDrop              bool
	confirmDropButton        widget.Clickable
	restoreIndex             widget.Bool
	uncommit                 widget.Clickable
	confirmUncommit          bool
	toggleGraph              widget.Clickable
}

func (v *revisionView) populate(data revisionData) {
	v.menu.target = git.Revision{}
	v.data = data
	v.entries = make([]widget.Clickable, len(data.entries))
	v.files = make([]widget.Clickable, len(data.files))
	v.list.Axis = layout.Vertical
	v.fileList.Axis = layout.Vertical
	v.confirmClear = false
	v.confirmDrop = false
	v.confirmUncommit = false
}

func stashVerb(action action) string {
	switch action {
	case stashApply:
		return "apply"
	case stashPop:
		return "pop"
	default:
		return "drop"
	}
}

func (c *client) updateRevisions(g ctx, actionsBlocked bool) bool {
	if !revisionTab(c.view) {
		return false
	}
	v := &c.revisions
	if (c.view == git.History || c.view == git.Committed) && !v.data.loading {
		page := v.data.page
		if v.prev.Clicked(g) && page > 0 {
			page--
		} else if v.next.Clicked(g) && v.data.more {
			page++
		}
		if page != v.data.page {
			snapshot, view := c.state, c.view
			v.populate(revisionData{loading: true, page: page})
			v.list.Position = layout.Position{}
			c.setLines("Loading commits…")
			c.requestTab(func(ctx context.Context) tabData {
				return tabData{snapshot: snapshot, revisions: readRevisions(ctx, snapshot.Root, view, git.Revision{}, "", page)}
			})
			return true
		}
	}
	if commitTab(c.view) && c.updateCommitMenu(g, actionsBlocked) {
		return true
	}
	if (c.view == git.History || c.view == git.CommitGraphView) && v.toggleGraph.Clicked(g) {
		view := git.CommitGraphView
		if c.view == git.CommitGraphView {
			view = git.History
		}
		c.switchTab(view)
		return true
	}
	for i := range v.entries {
		if v.entries[i].Clicked(g) {
			selected := v.data.entries[i]
			if selected == v.data.selected {
				return true
			}
			v.confirmUncommit = false
			v.data.selected = selected
			v.data.err = ""
			v.confirmClear = false
			v.confirmDrop = false
			v.data.file = ""
			v.data.files = nil
			v.files = nil
			v.fileList.Position = layout.Position{}
			c.requestRevision(false)
			return true
		}
	}
	if !actionsBlocked && c.updateUncommit(g) {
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
	if c.view == git.Stashes && !actionsBlocked {
		c.updateStash(g)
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
	if c.view == git.CommitGraphView {
		title = "Commit graph"
	}
	return c.revisionsSplit.layout(g, c.colors, layout.Horizontal, .34, 200, 410,
		c.box(func(g ctx) dim {
			return vertical.Layout(g,
				layout.Rigid(func(g ctx) dim {
					heading := padding(4, 6, c.title(title, 15, c.colors.ink))
					if c.view == git.History || c.view == git.CommitGraphView {
						label := "Commit graph"
						if c.view == git.CommitGraphView {
							label = "Commit list"
						}
						return horizontal.Layout(g, layout.Flexed(1, heading),
							layout.Rigid(c.branchButton(&v.toggleGraph, label, c.state.Root != "")))
					}
					if c.view == git.Stashes {
						return horizontal.Layout(g, layout.Flexed(1, heading), layout.Rigid(c.branchButton(&v.clearAll, "Clear all…", len(v.data.entries) > 0 && !c.busy && !v.confirmClear)))
					}
					return heading(g)
				}),
				layout.Rigid(func(g ctx) dim {
					if (c.view == git.History || c.view == git.Committed) && (v.data.page > 0 || v.data.more) {
						return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.prev, "Prev", !v.data.loading && v.data.page > 0)), layout.Flexed(1, c.label(fmt.Sprintf("Page %d", v.data.page+1), 12, c.colors.muted)), layout.Rigid(c.branchButton(&v.next, "Next", !v.data.loading && v.data.more)))
					}
					if c.view == git.CommitGraphView && len(v.entries) > 0 {
						scope := fmt.Sprintf("Up to %d commits across branches and tags", git.CommitGraphLimit)
						return padding(4, 5, c.label(scope, 12, c.colors.muted))(g)
					}
					return dim{}
				}),
				layout.Rigid(func(g ctx) dim {
					if !commitTab(c.view) || v.data.selected.ID == "" {
						return dim{}
					}
					return c.cherryPickButton(g, v.data.selected.Ref)
				}),
				layout.Flexed(1, func(g ctx) dim {
					if len(v.entries) == 0 {
						message := "No entries."
						if c.view == git.Committed {
							message = "No local commits outside remote-tracking branches."
						}
						if c.view == git.Stashes {
							message = "No stashes saved."
						}
						if v.data.loading {
							message = "Loading…"
						}
						return c.label(message, 13, c.colors.muted)(g)
					}
					if c.view == git.CommitGraphView {
						return c.commitGraphList(g)
					}
					return material.List(c.theme, &v.list).Layout(g, len(v.entries), func(g ctx, i int) dim {
						entry := v.data.entries[i]
						row := c.revisionRow(g, &v.entries[i], entry.Subject, entry.Ref, entry == v.data.selected)
						return c.commitTarget(g, i, row)
					})
				}))
		}),
		c.box(c.revisionDetails))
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
			if v.data.file == "" {
				return subject(g)
			}
			mode := "Side by side"
			if c.split {
				mode = "Unified"
			}
			return horizontal.Layout(g, layout.Flexed(1, subject), c.button(changeLayout, mode))
		}),
		layout.Rigid(func(g ctx) dim {
			if c.view == git.CommitGraphView {
				for i, row := range v.data.graph {
					if row.Refs != "" && v.data.entries[i] == v.data.selected {
						return padding(4, 4, c.label(row.Refs, 12, c.colors.muted))(g)
					}
				}
			}
			return dim{}
		}),
		layout.Rigid(c.uncommitControls),
		layout.Rigid(c.stashControls),
		layout.Flexed(1, func(g ctx) dim {
			if v.data.selected.ID == "" {
				return dim{}
			}
			return c.revisionDiffSplit.layout(g, c.colors, layout.Horizontal, .32, 145, 240,
				func(g ctx) dim {
					return vertical.Layout(g, layout.Rigid(padding(4, 4, c.title("Changed files", 13, c.colors.ink))),
						layout.Flexed(1, func(g ctx) dim {
							return material.List(c.theme, &v.fileList).Layout(g, len(v.files), func(g ctx, i int) dim {
								file := v.data.files[i]
								return c.revisionRow(g, &v.files[i], file.Path, file.Code, file.Path == v.data.file)
							})
						}))
				}, c.diff)
		}))
}

func (c *client) canUncommit() bool {
	data := c.revisions.data
	return data.page == 0 && c.view == git.Committed && c.remote.Branch != "" && len(data.entries) > 0 && data.entries[0].ID == data.selected.ID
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
		return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.uncommit, "Uncommit latest…", !c.busy && c.canUncommit())))
	}
	return vertical.Layout(g,
		layout.Rigid(padding(4, 5, c.label("Undo the latest commit and return its files to Staged?", 13, c.colors.ink))),
		layout.Rigid(func(g ctx) dim {
			return horizontal.Layout(g, layout.Rigid(c.branchButton(&v.uncommit, "Uncommit", !c.busy && c.canUncommit())), layout.Rigid(c.branchButton(&v.cancel, "Cancel", !c.busy)))
		}))
}
