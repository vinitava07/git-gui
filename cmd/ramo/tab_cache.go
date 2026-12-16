package main

import (
	"context"
	"slices"
	"time"

	"gioui.org/layout"
	"ramo/internal/git"
)

type tabData struct {
	snapshot  git.Snapshot
	revisions revisionData
	modules   moduleData
}
type tabResult struct {
	generation int
	data       tabData
}
type tabCache struct {
	entries [git.CommitGraphView + 1]*tabData
	results chan tabResult
}

func (t *tabCache) clear() {
	t.entries = [git.CommitGraphView + 1]*tabData{}
}

func readTab(ctx context.Context, status git.Snapshot, view git.View, path string, previous git.Revision, file string) tabData {
	data := tabData{snapshot: status.ForView(view, path)}
	if status.Root == "" {
		return data
	}
	switch view {
	case git.SubmoduleView:
		data.modules.entries, data.modules.err = git.Submodules(ctx, status.Root)
	case git.History, git.Stashes, git.Committed, git.CommitGraphView:
		if view == git.Stashes || !status.Initial {
			data.revisions = readRevisions(ctx, status.Root, view, previous, file, 0)
		}
	case git.Changes, git.Staged, git.Conflicts:
		if data.snapshot.Selected != "" {
			data.snapshot.Preview = git.Preview(ctx, data.snapshot, view)
		} else {
			data.snapshot.Preview = emptyTabMessage(view)
		}
	}
	return data
}

func emptyTabMessage(view git.View) string {
	if view == git.Conflicts {
		return "No unresolved files. Review Staged before continuing."
	}
	if view == git.Staged {
		return "No staged changes. Check files in Changes and click Stage selected."
	}
	return "No unstaged changes."
}

func (c *client) applyTab(data tabData) {
	if !slices.Equal(c.state.Files, data.snapshot.Files) || len(c.items) != len(data.snapshot.Files) {
		c.items = make([]fileRow, len(data.snapshot.Files))
	}
	c.state = data.snapshot
	c.marks.retain(c.state.Files)
	c.lists[0].Axis = layout.Vertical
	c.lists[1].Axis = layout.Vertical
	c.lists[1].Position = layout.Position{}
	c.revisions.populate(data.revisions)
	c.modules.populate(data.modules)
	text := c.state.Preview
	if c.state.Error != "" {
		text = c.state.Error
	}
	if revisionTab(c.view) {
		text = data.revisions.diff
	}
	c.setLines(text)
}

func (c *client) applyOperationTab(r result, navigated bool) {
	if !navigated && c.view == r.view {
		if r.data.Selected != c.state.Selected {
			c.lists[0].Position = layout.Position{}
		}
		tab := tabData{snapshot: r.data, revisions: r.revisions, modules: r.modules}
		c.tabCache.entries[c.view] = &tab
		c.applyTab(tab)
		return
	}

	// The operation started on an older view or selection. Reload what the
	// user is looking at now, using the status returned by the operation.
	view, path := c.view, c.state.Selected
	selected, file := c.revisions.data.selected, c.revisions.data.file
	fresh := r.status.ForView(view, path)
	if r.status.Root == "" || fileTab(view) && fresh.Selected == "" {
		if r.status.Root != "" {
			fresh.Preview = emptyTabMessage(view)
		}
		tab := tabData{snapshot: fresh}
		c.tabCache.entries[view] = &tab
		c.applyTab(tab)
		return
	}
	if fileTab(view) {
		if fresh.Selected == path {
			fresh.Preview = c.state.Preview
		}
		scroll := c.lists[1].Position
		c.applyTab(tabData{snapshot: fresh})
		if fresh.Selected == path {
			c.lists[1].Position = scroll
		}
	} else {
		c.state = fresh
	}
	c.requestTab(func(ctx context.Context) tabData {
		return readTab(ctx, r.status, view, path, selected, file)
	})
}

type reviewPosition struct {
	path        string
	marks       marks
	files, diff layout.Position
}

func (c *client) switchTab(view git.View) {
	if c.view == view {
		return
	}
	if c.view == git.ActionsView {
		c.actions.prompt = ""
		c.actions.pending = git.ActionsRequest{}
		c.actions.contextRun = git.ActionRun{}
	}
	if fileTab(c.view) {
		c.reviewPositions[c.view] = reviewPosition{c.state.Selected, c.marks, c.lists[0].Position, c.lists[1].Position}
	}
	c.stopPreview()
	c.browser.close()
	c.fileMenu.open = false
	c.view = view
	c.items = nil
	c.marks = marks{}
	c.lists[0].Position = layout.Position{}
	c.revisions = revisionView{}
	c.modules = moduleView{}
	if cached := c.tabCache.entries[view]; cached != nil {
		c.applyTab(*cached)
		if fileTab(view) {
			c.restoreReviewPosition()
		}
		return
	}
	status := c.status
	path := ""
	if fileTab(view) {
		path = c.reviewPositions[view].path
	}
	c.applyTab(tabData{snapshot: status.ForView(view, path)})
	if fileTab(view) {
		c.restoreReviewPosition()
	}
	if status.Root == "" || view == git.ActionsView {
		return
	}
	if fileTab(view) {
		if c.state.Selected == "" {
			c.setLines(emptyTabMessage(view))
			return
		}
		c.setLines("Loading diff…")
	} else if view == git.SubmoduleView {
		c.modules.loading = true
	} else {
		c.revisions.data.loading = true
	}
	c.requestTab(func(ctx context.Context) tabData {
		return readTab(ctx, status, view, path, git.Revision{}, "")
	})
}

func (c *client) restoreReviewPosition() {
	saved := c.reviewPositions[c.view]
	c.marks = saved.marks
	c.marks.retain(c.state.Files)
	c.lists[0].Position = saved.files
	if c.state.Selected == saved.path {
		c.lists[1].Position = saved.diff
	}
}

func (c *client) requestRevision(filesLoaded bool) {
	snapshot, data := c.state, c.revisions.data
	c.setLines("Loading diff…")
	c.requestTab(func(ctx context.Context) tabData {
		return tabData{snapshot: snapshot, revisions: readRevisionDetails(ctx, snapshot.Root, data, data.file, filesLoaded)}
	})
}

func (c *client) requestTab(read func(context.Context) tabData) {
	c.stopPreview()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancel = cancel
	if c.tabCache.results == nil {
		c.tabCache.results = make(chan tabResult, 4)
	}
	results, generation := c.tabCache.results, c.generation
	go func() {
		defer cancel()
		result := tabResult{generation: generation, data: read(ctx)}
		select {
		case results <- result:
			c.win.Invalidate()
		case <-ctx.Done():
			if ctx.Err() == context.DeadlineExceeded {
				select {
				case results <- result:
					c.win.Invalidate()
				default:
				}
			}
		}
	}()
}
