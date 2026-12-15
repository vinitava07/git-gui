package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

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
