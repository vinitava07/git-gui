package main

import (
	"testing"

	"gioui.org/layout"
	"ramo/internal/git"
)

func TestCachedTabsSwitchImmediately(t *testing.T) {
	c := client{view: git.Changes}
	c.status = git.Snapshot{Root: "repo", Files: []git.File{{Path: "staged.txt", Code: "M "}, {Path: "working.txt", Code: " M"}}}
	c.tabCache.entries[git.Changes] = &tabData{snapshot: c.status.ForView(git.Changes, "")}
	c.tabCache.entries[git.Staged] = &tabData{snapshot: c.status.ForView(git.Staged, "")}
	c.tabCache.entries[git.History] = &tabData{
		snapshot:  c.status.ForView(git.History, ""),
		revisions: revisionData{diff: "Commit diff"},
	}
	c.tabCache.entries[git.Stashes] = &tabData{snapshot: c.status.ForView(git.Stashes, "")}
	for _, view := range []git.View{git.Staged, git.History, git.Stashes, git.Changes} {
		c.switchTab(view)
		if c.busy || c.view != view || c.tabCache.results != nil {
			t.Fatalf("cached tab %d launched work or locked navigation", view)
		}
	}
	if c.state.Selected != "working.txt" {
		t.Fatal(c.state)
	}
	c.tabCache.clear()
	for _, entry := range c.tabCache.entries {
		if entry != nil {
			t.Fatal("cache survived invalidation")
		}
	}
}

func TestLateTabResultIsIgnored(t *testing.T) {
	c := client{view: git.Staged}
	c.tabCache.results = make(chan tabResult, 1)
	c.generation = 2
	c.state = git.Snapshot{Selected: "staged.txt"}
	c.tabCache.results <- tabResult{generation: 1, data: tabData{snapshot: git.Snapshot{Selected: "outdated.txt"}}}
	c.update(layout.Context{})
	if c.state.Selected != "staged.txt" || c.tabCache.entries[git.Staged] != nil {
		t.Fatal("late result overwrote current tab")
	}
}
