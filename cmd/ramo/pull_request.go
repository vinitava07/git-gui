package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"ramo/internal/git"
)

type pullRequestKey struct{ root, branch string }

type pullRequestResult struct {
	key        pullRequestKey
	generation int
	status     git.PullRequestStatus
	err        error
}

type pullRequestBadge struct {
	key        pullRequestKey
	generation int
	next       time.Time
	cancel     context.CancelFunc
	results    chan pullRequestResult
	status     git.PullRequestStatus
	err        error
	open       widget.Clickable
}

func (c *client) activePullRequestKey() pullRequestKey {
	branch, _, _ := strings.Cut(c.state.Branch, "...")
	if c.state.Root == "" || c.state.Initial || branch == "" || strings.HasPrefix(branch, "HEAD (") {
		return pullRequestKey{}
	}
	return pullRequestKey{c.state.Root, branch}
}

func (b *pullRequestBadge) refresh() {
	b.generation++
	b.next = time.Time{}
	if b.cancel != nil {
		b.cancel()
	}
}

func (c *client) schedulePullRequest(g ctx) {
	b := &c.pullRequest
	key := c.activePullRequestKey()
	if key != b.key {
		b.refresh()
		b.key, b.status, b.err = key, git.PullRequestStatus{}, nil
	}
	if key.root == "" || c.busy || b.cancel != nil {
		return
	}
	if g.Now.Before(b.next) {
		g.Execute(op.InvalidateCmd{At: b.next})
		return
	}
	if b.results == nil {
		b.results = make(chan pullRequestResult, 1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	b.cancel = cancel
	results, generation := b.results, b.generation
	go func() {
		defer cancel()
		status, err := git.GitHubPullRequest(ctx, key.root, key.branch)
		results <- pullRequestResult{key, generation, status, err}
		c.win.Invalidate()
	}()
}

func (c *client) applyPullRequest(r pullRequestResult, now time.Time) {
	b := &c.pullRequest
	b.cancel = nil
	if r.generation != b.generation || r.key != c.activePullRequestKey() {
		return
	}
	interval := 2 * time.Minute
	if r.err != nil {
		interval = 5 * time.Minute
	}
	b.next = now.Add(interval)
	b.status, b.err = r.status, r.err
}

func (c *client) updatePullRequest(g ctx) {
	b := &c.pullRequest
	if b.open.Clicked(g) && !c.busy && b.key == c.activePullRequestKey() && b.status.URL != "" {
		if err := openDefault(b.status.URL); err != nil {
			c.notice = "Could not open the pull request in your browser."
			c.remoteOutcome = outcomeNeutral
		}
	}
}

func (c *client) pullRequestStatus(g ctx) dim {
	b := &c.pullRequest
	if b.key != c.activePullRequestKey() || !b.status.Supported {
		return dim{}
	}
	if b.status.Number == 0 {
		label := "No open PR"
		if b.err != nil {
			label = "PR status unavailable"
		}
		return padding(8, 0, c.label(label, 13, c.colors.muted))(g)
	}
	pipeline := b.status.Pipeline
	if b.err != nil {
		pipeline = "Pipeline unavailable"
	}
	fg := c.colors.ink
	switch pipeline {
	case "Passed":
		fg = c.colors.added
	case "Failed":
		fg = c.colors.removed
	case "Running", "Queued", "Canceled":
		fg = c.colors.modified
	}
	if c.busy {
		g = g.Disabled()
	}
	return layout.Inset{Left: 8}.Layout(g, func(g ctx) dim {
		bg := c.colors.canvas
		if b.open.Hovered() || g.Focused(&b.open) {
			bg = c.colors.selected
		}
		return b.open.Layout(g, surface(bg, c.colors.border, 4, padding(8, 5, func(g ctx) dim {
			return horizontal.Layout(g,
				layout.Rigid(c.title(fmt.Sprintf("PR #%d", b.status.Number), 13, c.colors.ink)),
				layout.Rigid(c.label("  ·  "+pipeline, 13, fg)))
		})))
	})
}
