package main

import (
	"testing"
	"time"

	"gioui.org/layout"
	"ramo/internal/git"
)

func TestRefreshFailurePreservesLastGoodSnapshot(t *testing.T) {
	status := git.Snapshot{Root: "repo", ChangedCount: 1}
	c := client{status: status, state: status, generation: 2}
	now := time.Now()
	c.applyRefresh(autoRefreshResult{generation: 1, err: "old failure"}, now)
	if c.refresh.failure != "" {
		t.Fatal("stale error was shown")
	}
	c.applyRefresh(autoRefreshResult{generation: 2, err: "timeout"}, now)
	if c.refresh.failure != "timeout" || c.state.Root != "repo" {
		t.Fatal("failure should preserve the current repository")
	}
	c.applyRefresh(autoRefreshResult{generation: 2, status: status, files: status}, now)
	if c.refresh.failure != "" || !c.refresh.lastSuccess.Equal(now) {
		t.Fatal("successful refresh should clear the warning")
	}
}

func TestAutoRefreshPreservesReviewState(t *testing.T) {
	status := git.Snapshot{Root: "repo", ChangedCount: 2, Files: []git.File{
		{Path: "a.txt", Code: " M"}, {Path: "b.txt", Code: " M"},
	}}
	c := client{status: status, generation: 2}
	files := status.ForView(git.Changes, "a.txt")
	files.Preview = "old diff"
	c.applyTab(tabData{snapshot: files})
	c.message.SetText("Draft subject")
	c.marks.selectAll(files.Files)
	c.lists[1].Position = layout.Position{First: 2}
	row := &c.items[0]

	files.Preview = "new diff with the same Git status"
	c.applyRefresh(autoRefreshResult{generation: 2, status: status, files: files, previewRead: true}, time.Now())
	if c.state.Preview != files.Preview || c.state.Selected != "a.txt" || c.lists[1].Position.First != 2 || &c.items[0] != row {
		t.Fatal("refresh should update the diff while preserving the selected file, scroll, and row widgets")
	}

	next := git.Snapshot{Root: "repo", ChangedCount: 2, Files: []git.File{
		{Path: "a.txt", Code: " M"}, {Path: "new.txt", Code: "??"},
	}}
	newFiles := next.ForView(git.Changes, c.state.Selected)
	newFiles.Preview = files.Preview
	c.applyRefresh(autoRefreshResult{generation: c.generation, status: next, files: newFiles}, time.Now())
	if c.state.Files[1].Path != "new.txt" || len(c.marks.checked) != 1 || !c.marks.checked["a.txt"] || c.message.Text() != "Draft subject" {
		t.Fatal("refresh should add new files, keep surviving checks, and preserve the commit draft")
	}

	c.applyRefresh(autoRefreshResult{generation: c.generation - 1, status: status, files: files}, time.Now())
	if c.state.Files[1].Path != "new.txt" {
		t.Fatal("a result from an earlier selection should be discarded")
	}
}
