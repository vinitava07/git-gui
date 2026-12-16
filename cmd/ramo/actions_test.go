package main

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"ramo/internal/git"
)

func TestActionsUsesFreshPageCache(t *testing.T) {
	now := time.Now()
	c := client{}
	a := &c.actions
	a.root, a.branch, a.mode = "repo", "main", "runs"
	a.page = 1
	c.actionCache = map[actionsCacheKey]actionsCacheEntry{
		a.cacheKey("workflows", 1): {
			result:  git.ActionsResult{Workflows: []git.Workflow{{ID: 42}}},
			expires: now.Add(workflowCacheTTL),
		},
	}
	var ops op.Ops
	c.loadActionsPage(layout.Context{Now: now, Ops: &ops}, "workflows", 1, false)
	if a.cancelRequest != nil || len(a.workflows) != 1 || a.workflows[0].ID != 42 || !a.next.Equal(now.Add(workflowCacheTTL)) {
		t.Fatal("expected cached workflows without a request")
	}
}

func TestActionsConfirmation(t *testing.T) {
	c := client{view: git.ActionsView}
	a := &c.actions
	a.repo = "team/repo"
	a.mode = "runs"
	a.run = git.ActionRun{ID: 42, Name: "Build", Number: 8, Status: "completed", Conclusion: "failure"}
	g := layout.Context{Now: time.Now()}
	a.failedJobs.Click()
	c.updateActions(g)
	if a.prompt == "" || a.pending.ID != 42 || a.pending.Kind != "rerun-failed-jobs" || a.cancelRequest != nil {
		t.Fatal("expected confirmation before rerun")
	}
	a.back.Click()
	c.updateActions(g)
	if a.prompt != "" || a.pending.ID != 0 || a.cancelRequest != nil {
		t.Fatal("cancel left a pending operation")
	}
	a.mode = "workflows"
	a.workflow = git.Workflow{ID: 19, Name: "Build", State: "active"}
	a.ref.SetText("topic")
	a.inputs.SetText(`{"build":"debug"}`)
	a.dispatch.Click()
	c.updateActions(g)
	if a.prompt == "" || a.pending.Kind != "dispatch" || a.pending.ID != 19 || a.pending.Ref != "topic" || a.pending.Inputs != a.inputs.Text() {
		t.Fatal("incorrect workflow confirmation")
	}
	c.state.Root = "different"
	c.view = git.Changes
	c.syncActions(g)
	if a.prompt != "" || a.workflow.ID != 0 || a.repo != "" {
		t.Fatal("stale target survived repository switch")
	}
}
