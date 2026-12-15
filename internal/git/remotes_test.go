package git

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFetchAndPull(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	source, remote, work := filepath.Join(dir, "source"), filepath.Join(dir, "remote.git"), filepath.Join(dir, "work")
	must := func(root string, args ...string) string {
		t.Helper()
		out, err := run(ctx, root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	commit := func(root, message string) {
		t.Helper()
		must(root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", message)
	}
	must(dir, "init", "-b", "main", source)
	commit(source, "base")
	if err := Fetch(ctx, source); err == nil {
		t.Fatal("fetch without a remote succeeded")
	}
	if err := Pull(ctx, source); err == nil {
		t.Fatal("pull without an upstream succeeded")
	}
	must(dir, "clone", "--bare", source, remote)
	must(dir, "clone", remote, work)
	initial := must(work, "rev-parse", "HEAD")
	publish := func(message string) string {
		t.Helper()
		commit(source, message)
		must(source, "push", remote, "main")
		return must(source, "rev-parse", "HEAD")
	}
	next := publish("remote update")
	if err := Fetch(ctx, work); err != nil {
		t.Fatal(err)
	}
	if must(work, "rev-parse", "HEAD") != initial || must(work, "rev-parse", "origin/main") != next {
		t.Fatal("fetch changed HEAD or failed to update origin/main")
	}
	if err := Pull(ctx, work); err != nil {
		t.Fatal(err)
	}
	if must(work, "rev-parse", "HEAD") != next {
		t.Fatal("pull did not fast-forward")
	}

	// Simulate switching back after a collaborator pushes, then deleting
	// the upstream branch as a hosting service would after merging a PR.
	must(source, "switch", "-c", "test-branch")
	must(source, "push", remote, "test-branch")
	if err := Fetch(ctx, work); err != nil {
		t.Fatal(err)
	}
	if err := SwitchBranch(ctx, work, Branch{Name: "origin/test-branch", Remote: true}); err != nil {
		t.Fatal(err)
	}
	must(work, "switch", "main")
	commit(source, "Advance pull request branch")
	must(source, "push", remote, "test-branch")
	must(work, "switch", "test-branch")
	if got, err := SyncBranch(ctx, work, "test-branch"); err != nil || got != BranchPulled {
		t.Fatalf("branch switch sync did not pull: %v, %v", got, err)
	}
	tip := must(work, "rev-parse", "HEAD")
	if tip != must(source, "rev-parse", "HEAD") {
		t.Fatal("branch switch sync left the local branch behind")
	}
	must(source, "push", remote, "--delete", "test-branch")
	if got, err := SyncBranch(ctx, work, "test-branch"); err != nil || got != BranchUpstreamMissing {
		t.Fatalf("branch switch sync did not report the removed upstream: %v, %v", got, err)
	}
	refs, err := Branches(ctx, work)
	if err != nil {
		t.Fatal(err)
	}
	foundLocal := false
	for _, ref := range refs {
		if ref.Remote && ref.Name == "origin/test-branch" {
			t.Fatal("deleted remote branch was not pruned")
		}
		if !ref.Remote && ref.Name == "test-branch" {
			foundLocal = ref.UpstreamGone
		}
	}
	if !foundLocal || must(work, "rev-parse", "HEAD") != tip {
		t.Fatal("local branch should retain its commits and report a missing upstream")
	}
	must(source, "switch", "main")
	must(work, "switch", "main")

	commit(work, "local change")
	local := must(work, "rev-parse", "HEAD")
	publish("diverging remote change")
	if err := Pull(ctx, work); err == nil {
		t.Fatal("pull accepted divergent history")
	}
	if _, err := SyncBranch(ctx, work, "main"); err == nil {
		t.Fatal("branch switch sync accepted divergent history")
	}
	if must(work, "rev-parse", "HEAD") != local || must(work, "status", "--porcelain") != "" {
		t.Fatal("failed pull changed the local history or working tree")
	}
}
