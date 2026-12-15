package main

import (
	"context"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ramo/internal/git"
)

const autoRefreshInterval = 3 * time.Second

type autoRefreshResult struct {
	generation int
	status     git.Snapshot
	files      git.Snapshot
}

type autoRefresh struct {
	next    time.Time
	cancel  context.CancelFunc
	results chan autoRefreshResult
}

func fileTab(view git.View) bool {
	return view == git.Changes || view == git.Staged
}

// scheduleRefresh runs on the frame loop. Git work runs in a single worker.
func (c *client) scheduleRefresh(g ctx) {
	r := &c.refresh
	if c.busy || c.state.Root == "" || r.cancel != nil {
		return
	}
	if r.next.IsZero() {
		r.next = g.Now.Add(autoRefreshInterval)
	}
	if g.Now.Before(r.next) {
		g.Execute(op.InvalidateCmd{At: r.next})
		return
	}
	if r.results == nil {
		r.results = make(chan autoRefreshResult, 1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	r.cancel = cancel
	root, view, path, generation, results := c.state.Root, c.view, c.state.Selected, c.generation, r.results
	go func() {
		defer cancel()
		res := autoRefreshResult{generation: generation, status: git.ReadStatus(ctx, root)}
		if res.status.Root != "" && fileTab(view) {
			res.files = res.status.ForView(view, path)
			if res.files.Selected == "" {
				res.files.Preview = emptyTabMessage(view)
			} else {
				res.files.Preview = git.Preview(ctx, res.files, view)
			}
		}
		if ctx.Err() != nil {
			res.status = git.Snapshot{}
		}
		results <- res
		c.win.Invalidate()
	}()
}

func (c *client) applyRefresh(r autoRefreshResult, now time.Time) {
	c.refresh.cancel = nil
	c.refresh.next = now.Add(autoRefreshInterval)
	if c.busy || c.fileMenu.open || r.generation != c.generation || r.status.Root == "" || r.status.Root != c.state.Root {
		return
	}
	statusChanged := r.status.Branch != c.status.Branch || r.status.Initial != c.status.Initial ||
		!slices.Equal(r.status.Files, c.status.Files)
	if statusChanged {
		c.tabCache.clear()
	}
	c.status = r.status
	if !fileTab(c.view) {
		c.state.Branch = r.status.Branch
		c.state.ChangedCount = r.status.ChangedCount
		c.state.StagedCount = r.status.StagedCount
		return
	}
	before := c.state
	sameRows := len(c.items) == len(r.files.Files) &&
		slices.EqualFunc(before.Files, r.files.Files, func(a, b git.File) bool { return a.Path == b.Path })
	if !sameRows {
		c.items = make([]fileRow, len(r.files.Files))
		c.marks.retain(r.files.Files)
	}
	c.state = r.files
	tab := tabData{snapshot: r.files}
	c.tabCache.entries[c.view] = &tab
	if before.Selected != r.files.Selected || before.Preview != r.files.Preview {
		// Retire any older preview that could replace the freshly read diff.
		c.stopPreview()
		if before.Selected != r.files.Selected {
			c.lists[1].Position = layout.Position{}
		}
		c.setLines(r.files.Preview)
	}
}
