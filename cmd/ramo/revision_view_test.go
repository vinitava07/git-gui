package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestCommitGraphToggleAndLayout(t *testing.T) {
	c := client{theme: material.NewTheme(), view: git.History}
	c.state.Root = "repo"
	snapshot := c.state
	entry := git.Revision{ID: "commit-object", Ref: "123abc", Subject: "Merge topic"}
	c.tabCache.entries[git.History] = &tabData{snapshot: snapshot}
	c.tabCache.entries[git.CommitGraphView] = &tabData{snapshot: snapshot, revisions: revisionData{
		entries: []git.Revision{entry}, selected: entry,
		graph: []git.GraphRow{{Refs: "HEAD -> main", Links: []git.GraphLink{
			{From: 0, To: 0, FromCommit: true}, {From: 0, To: 1, Color: 1, FromCommit: true},
		}}},
	}}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.revisions.toggleGraph.Click()
	c.update(g)
	c.draw(g)
	if c.view != git.CommitGraphView || c.revisions.list.Position.Count != 1 || len(c.revisions.entries) != 1 {
		t.Fatal("graph should show one selectable row for the merge")
	}
	c.revisions.toggleGraph.Click()
	c.update(g)
	if c.view != git.History || c.busy {
		t.Fatal("Commit list should return to History")
	}
}

func TestRevisionViews(t *testing.T) {
	c := client{theme: material.NewTheme(), view: git.History}
	commit := git.Revision{ID: "test-id", Ref: "short", Subject: "Update notes"}
	c.revisions.populate(revisionData{
		entries:  []git.Revision{commit},
		selected: commit,
		files:    []git.File{{Path: "notes.txt", Code: "M"}},
		file:     "notes.txt",
	})
	c.lists[1].Axis = layout.Vertical
	c.setLines("diff --git a/notes.txt b/notes.txt\n@@ -1 +1 @@\n-old\n+new")
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.draw(g)
	if c.revisions.list.Position.Count != 1 || c.revisions.fileList.Position.Count != 1 || c.lists[1].Position.Count != 3 {
		t.Fatal("history should show commits, files and diff together")
	}
	c.view = git.Stashes
	commit.Ref = "stash@{0}"
	c.revisions.populate(revisionData{entries: []git.Revision{commit}, selected: commit})
	ops.Reset()
	c.draw(g)
	c.revisions.drop.Click()
	c.update(g)
	if !c.revisions.confirmDrop || c.busy {
		t.Fatal("stash drop must wait for confirmation")
	}
	c.revisions.cancel.Click()
	c.update(g)
	if c.revisions.confirmDrop || c.busy {
		t.Fatal("cancel must close confirmation")
	}
	c.revisions.clearAll.Click()
	c.update(g)
	if !c.revisions.confirmClear || c.busy {
		t.Fatal("clear all must wait for confirmation")
	}
	c.revisions.cancel.Click()
	c.update(g)
	if c.revisions.confirmClear || c.busy {
		t.Fatal("cancel should leave stashes intact")
	}
}

func TestUncommitConfirmationAndStagedTransition(t *testing.T) {
	c := client{view: git.Committed, results: make(chan result, 1)}
	c.remote.Branch = "main"
	tip := git.Revision{ID: "tip", Subject: "Update project"}
	older := git.Revision{ID: "older"}
	c.revisions.populate(revisionData{entries: []git.Revision{tip, older}, selected: older})
	if c.canUncommit() {
		t.Fatal("older commit should not be eligible")
	}
	c.revisions.data.selected = tip
	c.revisions.uncommit.Click()
	c.update(layout.Context{})
	if !c.revisions.confirmUncommit || c.busy {
		t.Fatal("expected confirmation before Git runs")
	}
	c.revisions.cancel.Click()
	c.update(layout.Context{})
	if c.revisions.confirmUncommit {
		t.Fatal("cancel did not clear confirmation")
	}
	snapshot := git.Snapshot{StagedCount: 1, Files: []git.File{{Path: "project.txt", Code: "M "}}, Selected: "project.txt"}
	c.results <- result{view: git.Staged, uncommitted: true, uncommitMessage: tip.Subject, data: snapshot}
	c.update(layout.Context{})
	if c.view != git.Staged || c.state.Selected != "project.txt" || c.message.Text() != tip.Subject {
		t.Fatal("uncommit did not return to staged files with the previous summary")
	}
}

func TestStashSelectionUsesExactRef(t *testing.T) {
	first := git.Revision{ID: "same", Ref: "stash@{0}", Subject: "one"}
	second := git.Revision{ID: "same", Ref: "stash@{1}", Subject: "one"}
	if got := selectRevision([]git.Revision{first, second}, second); got != second {
		t.Fatal(got)
	}
	moved := git.Revision{ID: "other", Ref: "stash@{2}", Subject: "two"}
	prior := moved
	prior.Ref = "stash@{1}"
	if got := selectRevision([]git.Revision{first, moved}, prior); got != moved {
		t.Fatal(got)
	}
}

func TestStashDiffLayout(t *testing.T) {
	c := client{view: git.Stashes, theme: material.NewTheme()}
	c.lists[1].Axis = layout.Vertical
	entry := git.Revision{ID: "stash", Ref: "stash@{0}", Subject: "WIP on main"}
	c.applyTab(tabData{revisions: revisionData{stash: true, entries: []git.Revision{entry}, selected: entry, files: []git.File{{Path: "notes.txt", Code: "M"}}, file: "notes.txt", diff: "diff --git a/notes.txt b/notes.txt\n@@ -1 +1 @@\n-old\n+new"}})
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.draw(g)
	if c.revisions.fileList.Position.Count != 1 || c.lists[1].Position.Count != 3 {
		t.Fatal("stash file list or diff is clipped")
	}
	c.revisions.drop.Click()
	c.update(g)
	c.revisions.drop.Click()
	c.update(g)
	if !c.revisions.confirmDrop || c.busy {
		t.Fatal("repeating the initial drop click bypassed confirmation")
	}
	ops.Reset()
	c.draw(g)
	if c.lists[1].Position.Count != 3 {
		t.Fatal("confirmation hid the diff")
	}
}
