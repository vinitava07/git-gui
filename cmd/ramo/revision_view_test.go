package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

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
}
