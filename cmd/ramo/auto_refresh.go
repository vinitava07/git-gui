package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ramo/internal/git"
)

const autoRefreshInterval = 10 * time.Second

type refreshStamp struct{ fileTime, fileSize, indexTime, indexSize int64 }

type autoRefreshResult struct {
	generation   int
	status       git.Snapshot
	files        git.Snapshot
	stamp        refreshStamp
	previewRead  bool
	metadataRead bool
	branches     []git.Branch
	branchErr    error
	remote       git.RemoteInfo
	tab          *tabData
	err          string
}

type autoRefresh struct {
	next         time.Time
	cancel       context.CancelFunc
	results      chan autoRefreshResult
	stamp        refreshStamp
	failure      string
	lastSuccess  time.Time
	lastDiff     time.Time
	lastMetadata time.Time
}

func stampFile(path string) (int64, int64) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0
	}
	return info.ModTime().UnixNano(), info.Size()
}

func repositoryIndexPath(root string) string {
	gitPath := filepath.Join(root, ".git")
	info, err := os.Stat(gitPath)
	if err == nil && info.IsDir() {
		return filepath.Join(gitPath, "index")
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.TrimPrefix(string(data), "gitdir:"))
	if line == string(data) {
		return ""
	}
	if !filepath.IsAbs(line) {
		line = filepath.Join(root, line)
	}
	return filepath.Join(line, "index")
}

func currentRefreshStamp(root, selected string) refreshStamp {
	stamp := refreshStamp{}
	if selected != "" {
		stamp.fileTime, stamp.fileSize = stampFile(filepath.Join(root, filepath.FromSlash(selected)))
	}
	stamp.indexTime, stamp.indexSize = stampFile(repositoryIndexPath(root))
	return stamp
}

func fileTab(view git.View) bool {
	return view == git.Changes || view == git.Staged || view == git.Conflicts
}

// scheduleRefresh runs on the frame loop. Git work runs in a single worker.
func (c *client) refreshInterval() time.Duration {
	if !c.windowFocused {
		return 30 * time.Second
	}
	return autoRefreshInterval
}

func (c *client) scheduleRefresh(g ctx) {
	r := &c.refresh
	if c.busy || c.state.Root == "" || r.cancel != nil {
		return
	}
	if r.next.IsZero() {
		r.next = g.Now.Add(c.refreshInterval())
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
	root, view, path, generation, results, previousStamp := c.state.Root, c.view, c.state.Selected, c.generation, r.results, r.stamp
	reconcile := g.Now.Sub(r.lastDiff) >= time.Minute
	metadataDue := g.Now.Sub(r.lastMetadata) >= time.Minute
	previous := c.status
	previousBranch := previous.Branch
	previousHead, localCount, page := c.status.Head, c.status.LocalCount, c.revisions.data.page
	revision, revisionFile := c.revisions.data.selected, c.revisions.data.file
	go func() {
		defer cancel()
		res := autoRefreshResult{generation: generation, status: git.ReadWorkspaceAtRoot(ctx, root)}
		res.err = res.status.Error
		res.status.LocalCount = localCount
		metadataDue = metadataDue || res.status.Branch != previousBranch || res.status.Head != previousHead
		res.stamp = currentRefreshStamp(root, path)
		if res.status.Root != "" && fileTab(view) {
			res.files = res.status.ForView(view, path)
			if res.files.Selected == "" {
				res.files.Preview = emptyTabMessage(view)
			} else if !previous.SameIndex(res.status) || previousHead != res.status.Head || previous.ModuleEdits(path) != res.status.ModuleEdits(path) || previous.ModulePointer(path) != res.status.ModulePointer(path) || reconcile || res.files.Selected != path || res.stamp != previousStamp {
				res.files.Preview = git.Preview(ctx, res.files, view)
				res.previewRead = true
			}
		}
		if res.status.Root != "" && metadataDue {
			res.status.CountLocal(ctx)
			res.files.LocalCount = res.status.LocalCount
			res.metadataRead = true
			res.branches, res.branchErr = git.Branches(ctx, root)
			res.remote = git.RemoteStatus(ctx, root)
			if revisionTab(view) || view == git.SubmoduleView {
				var tab tabData
				if page > 0 && (view == git.History || view == git.Committed) && previousHead == res.status.Head && previousBranch == res.status.Branch {
					tab.snapshot = res.status.ForView(view, "")
					tab.revisions = readRevisions(ctx, root, view, revision, revisionFile, page)
				} else {
					tab = readTab(ctx, res.status, view, "", revision, revisionFile)
				}
				res.tab = &tab
			}
		}
		if ctx.Err() != nil {
			res.status = git.Snapshot{}
			res.err = ""
			if ctx.Err() == context.DeadlineExceeded {
				res.err = ctx.Err().Error()
			}
		}
		results <- res
		c.win.Invalidate()
	}()
}

func (c *client) applyRefresh(r autoRefreshResult, now time.Time) {
	c.refresh.cancel = nil
	c.refresh.next = now.Add(c.refreshInterval())
	if r.generation == c.generation && !c.busy {
		if r.err != "" {
			c.refresh.failure = r.err
		} else if r.status.Root != "" {
			c.refresh.failure = ""
			c.refresh.lastSuccess = now
		}
	}
	if c.busy || c.fileMenu.open || r.generation != c.generation || r.status.Root == "" || r.status.Root != c.state.Root {
		return
	}
	statusChanged := !r.status.SameModules(c.status) || !r.status.SameIndex(c.status) || r.status.Operation != c.status.Operation || r.status.Branch != c.status.Branch || r.status.Initial != c.status.Initial ||
		!slices.Equal(r.status.Files, c.status.Files)
	if statusChanged {
		c.tabCache.clear()
	}
	if r.metadataRead {
		c.refresh.lastMetadata = now
		if r.branchErr == nil {
			if !c.browser.open || c.status.Branch != r.status.Branch || c.status.Head != r.status.Head {
				c.browser.populate(r.branches, nil)
			}
			c.remote = r.remote
		}
		c.tabCache.clear()
	}
	if c.status.Branch != r.status.Branch || c.status.Head != r.status.Head {
		c.stopPreview()
		c.browser.close()
		c.publish.open = false
		c.integration.prompt = ""
		c.modules.closeForm()
		c.marks = marks{}
		c.reviewPositions = [git.CommitGraphView + 1]reviewPosition{}
	}
	c.status = r.status
	if !fileTab(c.view) {
		if r.tab != nil {
			files, diff := c.lists[0].Position, c.lists[1].Position
			c.applyTab(*r.tab)
			c.lists[0].Position, c.lists[1].Position = files, diff
			c.tabCache.entries[c.view] = r.tab
		}
		c.state.Head = r.status.Head
		c.state.Branch = r.status.Branch
		c.state.ChangedCount = r.status.ChangedCount
		c.state.StagedCount = r.status.StagedCount
		return
	}
	before := c.state
	c.refresh.stamp = r.stamp
	if r.previewRead {
		c.refresh.lastDiff = now
	}
	if !r.previewRead && r.files.Selected == before.Selected {
		r.files.Preview = before.Preview
	}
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
