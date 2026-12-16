package main

import (
	"context"
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestPushIndicator(t *testing.T) {
	c := client{state: git.Snapshot{Root: "repo"}, remote: git.RemoteInfo{Branch: "main", Upstream: "origin/main", Remotes: []string{"origin"}}}
	for _, tc := range []struct {
		ahead, behind int
		label         string
		enabled       bool
	}{
		{0, 0, "Up to date", false},
		{2, 0, "Push (2)", true},
		{0, 1, "Behind by 1", false},
		{2, 1, "Diverged ↑2 ↓1", false},
	} {
		c.status = git.Snapshot{Ahead: tc.ahead, Behind: tc.behind, StagedCount: 3}
		if c.pushLabel() != tc.label || c.canPush() != tc.enabled {
			t.Errorf("expected %+v, got %q enabled=%v", tc, c.pushLabel(), c.canPush())
		}
	}
}

func TestCanBrowseWhileSubmodulesUpdate(t *testing.T) {
	operation, cancel := context.WithCancel(context.Background())
	defer cancel()
	snapshot := git.Snapshot{Root: "repo"}
	c := client{
		view: git.SubmoduleView, state: snapshot, status: snapshot, busy: true,
		operationCancel: cancel, results: make(chan result, 1),
	}
	g := layout.Context{Now: time.Unix(100, 0)}
	c.tabCache.entries[git.Staged] = &tabData{snapshot: snapshot.ForView(git.Staged, "")}
	started := c.generation
	c.buttons[3].Click()
	c.buttons[fetchRemote].Click()
	c.update(g)
	if c.view != git.Staged || !c.busy || operation.Err() != nil {
		t.Fatal("switching tabs should keep the submodule operation running")
	}

	updated := snapshot
	updated.ChangedCount = 1
	updated.Files = []git.File{{Path: "dependency", Code: " M"}}
	c.results <- result{
		generation: started, view: git.SubmoduleView,
		status: updated, data: updated.ForView(git.SubmoduleView, ""),
		moduleEdit: moduleEdit{action: git.UpdateAllSubmodules},
	}
	c.update(g)
	if c.busy || c.view != git.Staged || c.state.ChangedCount != 1 || c.state.Preview != emptyTabMessage(git.Staged) {
		t.Fatal("operation completion should refresh the active tab without replacing it")
	}
	if c.notice != "All submodules updated to their recorded commits." {
		t.Fatalf("operation status should remain visible after navigation: %q", c.notice)
	}
}

func TestActivityBarKeepsItsHeightWhenDismissed(t *testing.T) {
	c := client{theme: material.NewTheme(), colors: darkPalette}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	g.Constraints.Min.Y = 0
	idle := c.activityBar(g).Size
	if idle.Y == 0 {
		t.Fatal("idle status row did not reserve space")
	}

	c.busy = true
	c.activity = "Fetching from remote…"
	ops.Reset()
	if size := c.activityBar(g).Size; size != idle {
		t.Fatalf("loading changed row size from %v to %v", idle, size)
	}

	c.busy = false
	c.notice = "Fetch complete."
	c.remoteOutcome = outcomeSuccess
	ops.Reset()
	if size := c.activityBar(g).Size; size != idle {
		t.Fatalf("completion changed row size from %v to %v", idle, size)
	}
	c.dismissNotice.Click()
	c.update(g)
	if c.notice != "" || c.remoteOutcome != outcomeNeutral {
		t.Fatal("dismiss should clear the status message and its color")
	}
}

func TestRemoteClicksAreDiscardedDuringOperationAndCooldown(t *testing.T) {
	snapshot := git.Snapshot{Root: "repo"}
	remote := git.RemoteInfo{Branch: "main", Remotes: []string{"origin"}}
	c := client{
		state:   snapshot,
		remote:  remote,
		busy:    true,
		results: make(chan result, 1),
	}
	g := layout.Context{Now: time.Unix(100, 0)}

	c.buttons[pushRemote].Click()
	c.update(g)
	if c.publish.open {
		t.Fatal("publish opened during an operation")
	}

	c.buttons[fetchRemote].Click()
	c.buttons[pullRemote].Click()
	c.buttons[pushRemote].Click()
	c.results <- result{action: fetchRemote, data: snapshot, status: snapshot, remote: remote}
	c.update(g)
	if c.busy || c.publish.open || c.notice != "Fetch complete." {
		t.Fatal("queued clicks interfered with the completion status")
	}

	g.Now = g.Now.Add(500 * time.Millisecond)
	c.buttons[pushRemote].Click()
	c.update(g)
	if c.publish.open {
		t.Fatal("publish opened during the cooldown")
	}

	g.Now = c.remoteReadyAt
	c.update(g)
	if c.busy || c.publish.open {
		t.Fatal("a blocked click was replayed after the cooldown")
	}
	c.buttons[pushRemote].Click()
	c.update(g)
	if !c.publish.open {
		t.Fatal("a fresh click should open the publish menu")
	}
}
