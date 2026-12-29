package main

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestSwitchRepositoriesWhilePushRunsInBackground(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	repoA := filepath.Join(config, "repo-a")
	repoB := filepath.Join(config, "repo-b")
	snapA := git.Snapshot{Root: repoA, Branch: "main"}
	snapB := git.Snapshot{Root: repoB, Branch: "feature", ChangedCount: 2, Files: []git.File{{Path: "a.go", Code: " M"}, {Path: "b.go", Code: " M"}}}

	pushCtx, pushCancel := context.WithCancel(context.Background())
	defer pushCancel()

	c := client{
		theme:   material.NewTheme(),
		dir:     repoA,
		state:   snapA,
		status:  snapA,
		results: make(chan result, 8),
		picked:  make(chan selection, 4),
	}
	c.rememberRepository(repoA)
	c.rememberRepository(repoB)

	// Start a push on repo A.
	pushID := c.startTask(repoA, "Pushing commits…", "Pushing…", pushCancel)
	if !c.busy || c.activity != "Pushing commits…" {
		t.Fatalf("expected repo A to be busy pushing: busy=%v activity=%q", c.busy, c.activity)
	}

	// Repositories toolbar button must remain usable while repo A is pushing.
	c.buttons[0].Click()
	c.update(layout.Context{Now: time.Unix(100, 0)})
	if !c.library.open {
		t.Fatal("Repositories menu should open while current repo is pushing")
	}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560)), Now: time.Unix(100, 0)}
	c.draw(g)

	// Switch to repo B while repo A's push is still running.
	c.picked <- selection{path: repoB, previous: repoB}
	c.update(g)
	if pushCtx.Err() != nil {
		t.Fatal("switching to repo B should not cancel repo A's push")
	}
	if !sameRepository(c.dir, repoB) {
		t.Fatalf("expected active dir %q, got %q", repoB, c.dir)
	}
	if c.taskFor(repoA) == nil {
		t.Fatal("repo A task should still be tracked in background")
	}

	// Simulate repo B finishing its reload (replacing whatever reload task started on repo B).
	reloadTask := c.taskFor(repoB)
	reloadID := 0
	if reloadTask != nil {
		reloadID = reloadTask.id
	}
	c.results <- result{
		taskID:   reloadID,
		repoRoot: repoB,
		action:   reload,
		status:   snapB,
		data:     snapB.ForView(git.Changes, ""),
	}
	c.update(g)
	if c.busy {
		t.Fatal("repo B should be idle and interactive while repo A pushes in background")
	}
	if c.state.Root != repoB || c.state.ChangedCount != 2 {
		t.Fatalf("repo B state not loaded cleanly: root=%q changed=%d", c.state.Root, c.state.ChangedCount)
	}
	if summary := c.backgroundActivitySummary(); !strings.Contains(summary, "repo-a") {
		t.Fatalf("expected background summary to mention repo-a, got %q", summary)
	}

	// Activity bar keeps its exact fixed height while displaying background progress.
	g.Constraints.Min.Y = 0
	ops.Reset()
	bgBarSize := c.activityBar(g).Size
	if bgBarSize.Y == 0 {
		t.Fatal("background activity bar did not reserve height")
	}

	// Repo A's push completes while user is still working in repo B.
	c.results <- result{
		taskID:   pushID,
		repoRoot: repoA,
		action:   pushRemote,
		status:   snapA,
		data:     snapA,
	}
	c.update(g)
	if c.taskFor(repoA) != nil {
		t.Fatal("repo A task should be cleared after completion")
	}
	if c.state.Root != repoB || c.state.ChangedCount != 2 {
		t.Fatalf("background completion overwrote repo B state: root=%q changed=%d", c.state.Root, c.state.ChangedCount)
	}
	if c.notice != "Push complete · repo-a." || c.remoteOutcome != outcomeSuccess {
		t.Fatalf("unexpected background completion notice: %q outcome=%v", c.notice, c.remoteOutcome)
	}
}

func TestBackgroundFailureShowsDetailsWithoutTouchingActiveRepo(t *testing.T) {
	repoA := filepath.Join(t.TempDir(), "repo-a")
	repoB := filepath.Join(t.TempDir(), "repo-b")
	snapB := git.Snapshot{Root: repoB, Branch: "main"}

	c := client{
		dir:     repoB,
		state:   snapB,
		status:  snapB,
		results: make(chan result, 4),
	}
	pushID := c.startTask(repoA, "Pushing commits…", "Pushing…", func() {})
	if c.busy {
		t.Fatal("task on repo A should not mark active repo B as busy")
	}

	c.results <- result{
		taskID:   pushID,
		repoRoot: repoA,
		action:   pushRemote,
		err:      errors.New("rejected https://token@example.com/org/repo-a.git"),
	}
	c.update(layout.Context{Now: time.Unix(200, 0)})
	if c.state.Root != repoB {
		t.Fatalf("active repo changed to %q", c.state.Root)
	}
	if c.notice != "Push failed · repo-a." || c.remoteOutcome != outcomeFailure {
		t.Fatalf("unexpected failure notice: %q outcome=%v", c.notice, c.remoteOutcome)
	}
	if strings.Contains(c.errorDetail, "token@") || !strings.Contains(c.errorDetail, "[remote URL]") {
		t.Fatalf("expected sanitized error detail, got %q", c.errorDetail)
	}
}

func TestSwitchingBackToBusyRepoRestoresBusyStateAndAppliesCompletion(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	repoA := filepath.Join(config, "repo-a")
	repoB := filepath.Join(config, "repo-b")
	snapA := git.Snapshot{Root: repoA, Branch: "main"}
	snapB := git.Snapshot{Root: repoB, Branch: "dev"}

	c := client{
		theme:   material.NewTheme(),
		dir:     repoB,
		state:   snapB,
		status:  snapB,
		results: make(chan result, 8),
		picked:  make(chan selection, 4),
	}
	c.rememberRepository(repoA)
	c.rememberRepository(repoB)

	pushID := c.startTask(repoA, "Pushing commits…", "Pushing…", func() {})
	if c.busy {
		t.Fatal("repo B should not be busy")
	}

	// Switch back to repo A while its push is still running.
	c.switchToRepository(repoA)
	if !c.busy || c.activity != "Pushing commits…" {
		t.Fatalf("switching back to busy repo A should restore busy state: busy=%v activity=%q", c.busy, c.activity)
	}
	if c.taskFor(repoA).id != pushID {
		t.Fatal("switching back to busy repo A should not replace its active task with a reload")
	}

	// Push completes while back on repo A -> populates repo A state cleanly.
	c.results <- result{
		taskID:   pushID,
		repoRoot: repoA,
		action:   pushRemote,
		status:   snapA,
		data:     snapA.ForView(git.Changes, ""),
	}
	c.update(layout.Context{Now: time.Unix(300, 0)})
	if c.busy || c.state.Root != repoA || c.notice != "Push complete." {
		t.Fatalf("completion on repo A failed: busy=%v root=%q notice=%q", c.busy, c.state.Root, c.notice)
	}
}

func TestCloneRunsInBackgroundWithoutBlockingCurrentRepo(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)

	repoA := filepath.Join(config, "repo-a")
	cloned := filepath.Join(config, "cloned-repo")
	snapA := git.Snapshot{Root: repoA, Branch: "main"}

	c := client{
		theme:   material.NewTheme(),
		dir:     repoA,
		state:   snapA,
		status:  snapA,
		results: make(chan result, 8),
		picked:  make(chan selection, 4),
	}
	c.rememberRepository(repoA)
	c.cloneTask = &repoTask{activity: "Cloning cloned-repo…", badge: "Cloning…", cancel: func() {}}

	// Active repo remains completely idle during clone.
	if c.busy {
		t.Fatal("background clone should not mark active repo busy")
	}
	if summary := c.backgroundActivitySummary(); !strings.Contains(summary, "Cloning cloned-repo") {
		t.Fatalf("expected background clone summary, got %q", summary)
	}

	// Clone completes while repo A is busy -> saves cloned repo without hijacking repo A.
	c.startTask(repoA, "Fetching from remote…", "Fetching…", func() {})
	c.picked <- selection{path: cloned, cloned: true}
	c.update(layout.Context{Now: time.Unix(400, 0)})
	if c.cloneTask != nil {
		t.Fatal("cloneTask was not cleared on completion")
	}
	if !sameRepository(c.dir, repoA) {
		t.Fatalf("clone completion should not hijack busy repo A, dir=%q", c.dir)
	}
	if c.notice != "Cloned cloned-repo." {
		t.Fatalf("expected clone completion notice, got %q", c.notice)
	}
}
