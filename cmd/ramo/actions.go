package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ramo/internal/git"
)

type actionsResponse struct {
	query git.ActionsRequest
	data  git.ActionsResult
	err   error
}

const (
	workflowCacheTTL = 24 * time.Hour
	runCacheTTL      = 5 * time.Minute
)

// Drop expired entries and evict the next one to expire at capacity.
func trimCache[K comparable, V any](cache map[K]V, now time.Time, expiry func(V) time.Time) {
	var oldest K
	var earliest time.Time
	for key, value := range cache {
		until := expiry(value)
		if !now.Before(until) {
			delete(cache, key)
			continue
		}
		if earliest.IsZero() || until.Before(earliest) {
			oldest, earliest = key, until
		}
	}
	if len(cache) >= 32 {
		delete(cache, oldest)
	}
}

type actionsCacheKey struct {
	root, branch, kind string
	page               int
}
type actionsCacheEntry struct {
	result  git.ActionsResult
	expires time.Time
}

type actionsPanel struct {
	form                                                     dispatchState
	contextRun                                               git.ActionRun
	contextCancel, contextRerun, contextFailed, contextClose widget.Clickable
	root, branch, repo, mode, message                        string
	failed                                                   bool
	page, total                                              int
	runs                                                     []git.ActionRun
	workflows                                                []git.Workflow
	details                                                  git.ActionsResult
	run                                                      git.ActionRun
	workflow                                                 git.Workflow
	rows, jobs, artifacts                                    []widget.Clickable
	list, detailList, logList                                widget.List
	logs                                                     []string
	ref, inputs                                              widget.Editor
	runsTab, workflowsTab, refresh, prev, nextPage           widget.Clickable
	dispatch, toggle, cancel, rerun, failedJobs              widget.Clickable
	confirm, back                                            widget.Clickable
	pending                                                  git.ActionsRequest
	prompt                                                   string
	results                                                  chan actionsResponse
	cancelRequest                                            context.CancelFunc
	next                                                     time.Time
}

func (c *client) syncActions(g ctx) {
	a := &c.actions
	branch, _, _ := strings.Cut(c.state.Branch, "...")
	if a.root != c.state.Root || a.branch != branch || a.results == nil {
		if a.cancelRequest != nil {
			a.cancelRequest()
		}
		a.resetForm()
		*a = actionsPanel{root: c.state.Root, branch: branch, mode: "runs", page: 1, results: make(chan actionsResponse, 1)}
		a.list.Axis = layout.Vertical
		a.detailList.Axis = layout.Vertical
		a.logList.Axis = layout.Vertical
		a.ref.SingleLine = true
		a.inputs.SingleLine = true
	}
	select {
	case response := <-a.results:
		a.cancelRequest = nil
		if response.err == nil && (response.query.Kind == "runs" || response.query.Kind == "workflows") {
			key := a.cacheKey(response.query.Kind, response.query.Page)
			if c.actionCache == nil {
				c.actionCache = make(map[actionsCacheKey]actionsCacheEntry)
			}
			trimCache(c.actionCache, g.Now, func(e actionsCacheEntry) time.Time { return e.expires })
			c.actionCache[key] = actionsCacheEntry{response.data, g.Now.Add(actionsTTL(key.kind))}
		}
		if response.err == nil {
			var invalidate string
			switch response.query.Kind {
			case "enable", "disable":
				invalidate = "workflows"
			case "dispatch", "cancel", "rerun", "rerun-failed-jobs":
				invalidate = "runs"
			}
			for key := range c.actionCache {
				if key.root == a.root && key.kind == invalidate {
					delete(c.actionCache, key)
				}
			}
		}
		a.accept(response, g.Now)
		if response.err == nil && response.query.Kind == "runs" && a.run.ID != 0 && a.logs == nil && c.view == git.ActionsView {
			c.requestActions(git.ActionsRequest{Kind: "details", ID: a.run.ID})
		}
	default:
	}
	if c.view != git.ActionsView || a.root == "" || a.cancelRequest != nil || a.prompt != "" || a.contextRun.ID != 0 || a.logs != nil {
		return
	}
	if a.mode == "workflows" && a.workflow.ID != 0 {
		for {
			if _, ok := a.ref.Update(g); !ok {
				break
			}
		}
		c.syncForm(g)
	}
	if a.next.IsZero() || !g.Now.Before(a.next) {
		c.loadActionsPage(g, a.mode, a.page, false)
	} else {
		g.Execute(op.InvalidateCmd{At: a.next})
	}
}

func actionsTTL(kind string) time.Duration {
	if kind == "workflows" {
		return workflowCacheTTL
	}
	return runCacheTTL
}

func (a *actionsPanel) cacheKey(kind string, page int) actionsCacheKey {
	return actionsCacheKey{a.root, a.branch, kind, page}
}

func (c *client) loadActionsPage(g ctx, kind string, page int, force bool) {
	a := &c.actions
	q := git.ActionsRequest{Kind: kind, Page: page}
	if entry, ok := c.actionCache[a.cacheKey(kind, page)]; ok && !force && g.Now.Before(entry.expires) {
		a.accept(actionsResponse{query: q, data: entry.result}, g.Now)
		a.next = entry.expires
		g.Execute(op.InvalidateCmd{At: a.next})
		return
	}
	c.requestActions(q)
}

func (c *client) requestActions(q git.ActionsRequest) {
	a := &c.actions
	if a.cancelRequest != nil || a.root == "" {
		return
	}
	q.Repo = a.repo
	root, branch, owner, results := a.root, a.branch, c.owner, a.results
	timeout := 30 * time.Second
	if q.Kind == "download" {
		timeout = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	a.cancelRequest = cancel
	a.failed = false
	a.message = "Loading GitHub Actions…"
	if q.Kind == "download" {
		a.message = "Downloading artifact…"
	}
	go func() {
		defer cancel()
		var data git.ActionsResult
		var err error
		if q.Kind == "download" {
			q.Folder, err = choose(owner)
		}
		if err == nil && (q.Kind != "download" || q.Folder != "") {
			data, err = git.GitHubActions(ctx, root, branch, q)
		}
		results <- actionsResponse{q, data, err}
		c.win.Invalidate()
	}()
}

func (a *actionsPanel) accept(r actionsResponse, now time.Time) {
	a.message = ""
	if r.query.Kind == "runs" || r.err != nil {
		a.next = now.Add(runCacheTTL)
	}
	q, d := r.query, r.data
	if r.err != nil {
		a.failed = true
		a.message = r.err.Error()
		return
	}
	if d.Repo != "" {
		a.repo = d.Repo
	}
	switch q.Kind {
	case "runs", "workflows":
		samePage := a.mode == q.Kind && a.page == q.Page
		a.next = now.Add(actionsTTL(q.Kind))
		a.failed = false
		if !samePage {
			a.list.Position = layout.Position{}
		}
		a.mode, a.page, a.total = q.Kind, q.Page, d.Total
		a.runs, a.workflows = d.Runs, d.Workflows
		a.rows = make([]widget.Clickable, len(a.runs)+len(a.workflows))
		if q.Kind == "workflows" {
			if !samePage || a.ref.Len() == 0 {
				a.ref.SetText(d.Ref)
			}
			selected := git.Workflow{}
			for _, workflow := range a.workflows {
				if workflow.ID == a.workflow.ID {
					selected = workflow
					break
				}
			}
			a.workflow = selected
		} else {
			previous := a.run.ID
			a.run = git.ActionRun{}
			for _, run := range a.runs {
				if run.ID == previous {
					a.run = run
					break
				}
			}
			if a.run.ID == 0 {
				a.details = git.ActionsResult{}
				a.jobs, a.artifacts = nil, nil
			}
		}
	case "details":
		if q.ID != a.run.ID {
			return
		}
		a.details = d
		a.jobs = make([]widget.Clickable, len(d.Jobs))
		a.artifacts = make([]widget.Clickable, len(d.Artifacts))
	case "logs":
		a.logs = strings.Split(d.Log, "\n")
		a.logList.Position = layout.Position{}
	case "download":
		if d.File != "" {
			a.message = "Saved " + d.File
		} else {
			a.message = "Download canceled."
		}
	default:
		a.message = "GitHub accepted the request. Refreshing…"
		if q.Kind == "dispatch" {
			a.mode = "runs"
		}
		a.runs = nil
		a.workflows = nil
		a.rows = nil
		a.total = 0
		a.page = 1
		a.run = git.ActionRun{}
		a.workflow = git.Workflow{}
		a.next = now.Add(2 * time.Second)
	}
}

func (c *client) updateActions(g ctx) {
	a := &c.actions
	if a.cancelRequest != nil {
		return
	}
	_, esc := g.Event(key.Filter{Name: key.NameEscape})
	if a.prompt != "" {
		if esc || a.back.Clicked(g) {
			a.prompt = ""
			a.pending = git.ActionsRequest{}
			return
		}
		if a.confirm.Clicked(g) {
			q := a.pending
			a.prompt = ""
			a.pending = git.ActionsRequest{}
			c.requestActions(q)
		}
		return
	}
	if a.logs != nil {
		if esc || a.back.Clicked(g) {
			a.logs = nil
		}
		return
	}
	if a.contextRun.ID != 0 {
		run := a.contextRun
		switch {
		case esc || a.contextClose.Clicked(g):
		case a.contextRerun.Clicked(g):
			a.confirmRun(run, "rerun", "Re-run all jobs")
		case a.contextFailed.Clicked(g):
			a.confirmRun(run, "rerun-failed-jobs", "Re-run failed jobs")
		case a.contextCancel.Clicked(g):
			a.confirmRun(run, "cancel", "Cancel run")
		default:
			return
		}
		a.contextRun = git.ActionRun{}
		return
	}
	for i := range a.runs {
		for {
			raw, ok := g.Event(pointer.Filter{Target: &a.runs[i], Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := raw.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
				a.contextRun = a.runs[i]
				return
			}
		}
	}
	mode, page := a.mode, a.page
	force := false
	switch {
	case a.runsTab.Clicked(g):
		mode, page = "runs", 1
	case a.workflowsTab.Clicked(g):
		mode, page = "workflows", 1
	case a.prev.Clicked(g) && page > 1:
		page--
	case a.nextPage.Clicked(g) && page*50 < a.total:
		page++
	case a.refresh.Clicked(g):
		if a.mode == "workflows" {
			a.resetForm()
			clear(a.form.cache)
		}
		force = true
	default:
		mode = ""
	}
	if mode != "" {

		if mode != a.mode || page != a.page {
			a.run = git.ActionRun{}
			a.workflow = git.Workflow{}
			a.resetForm()
		}
		c.loadActionsPage(g, mode, page, force)
		return
	}
	for i := range a.rows {
		if !a.rows[i].Clicked(g) {
			continue
		}
		a.detailList.Position = layout.Position{}
		if a.mode == "workflows" {
			if a.workflow.ID != a.workflows[i].ID {
				a.workflow = a.workflows[i]
				a.resetForm()
				c.syncForm(g)
			}
		} else {
			c.selectActionRun(a.runs[i])
		}
		return
	}
	if a.mode == "workflows" {
		w := a.workflow
		if w.ID == 0 {
			return
		}
		if a.dispatch.Clicked(g) && w.State == "active" && strings.TrimSpace(a.ref.Text()) != "" {
			ref := strings.TrimSpace(a.ref.Text())
			inputs, problem := a.dispatchValues()
			if problem != "" {
				return
			}
			a.pending = git.ActionsRequest{Kind: "dispatch", ID: w.ID, Ref: ref, Inputs: inputs}
			a.prompt = fmt.Sprintf("Run %s on %s in %s?", w.Name, ref, a.repo)
		} else if a.toggle.Clicked(g) {
			verb := "enable"
			if w.State == "active" {
				verb = "disable"
			}
			a.pending = git.ActionsRequest{Kind: verb, ID: w.ID}
			a.prompt = fmt.Sprintf("%s · %s %s for everyone?", a.repo, verb, w.Name)
		}
		return
	}
	if a.run.ID == 0 {
		return
	}
	for i := range a.jobs {
		if a.jobs[i].Clicked(g) {
			c.requestActions(git.ActionsRequest{Kind: "logs", ID: a.details.Jobs[i].ID})
			return
		}
	}
	for i := range a.artifacts {
		if a.artifacts[i].Clicked(g) && !a.details.Artifacts[i].Expired {
			file := a.details.Artifacts[i]
			c.requestActions(git.ActionsRequest{Kind: "download", ID: file.ID, Digest: file.Digest, Size: file.Size})
			return
		}
	}
	verb, label := "", ""
	switch {
	case a.rerun.Clicked(g):
		verb, label = "rerun", "Re-run all jobs"
	case a.failedJobs.Clicked(g):
		verb, label = "rerun-failed-jobs", "Re-run failed jobs"
	case a.cancel.Clicked(g):
		verb, label = "cancel", "Cancel run"
	default:
		return
	}
	a.confirmRun(a.run, verb, label)
}
func (a *actionsPanel) confirmRun(run git.ActionRun, verb, label string) {
	a.prompt = fmt.Sprintf("%s · %s for %s #%d on %s?", a.repo, label, run.Name, run.Number, run.Branch)
	a.pending = git.ActionsRequest{Kind: verb, ID: run.ID}
}

func (c *client) selectActionRun(run git.ActionRun) {
	a := &c.actions
	a.run = run
	a.details = git.ActionsResult{}
	a.jobs = nil
	a.artifacts = nil
	c.requestActions(git.ActionsRequest{Kind: "details", ID: run.ID})
}
