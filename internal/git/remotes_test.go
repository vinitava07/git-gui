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
	commit(work, "local change")
	local := must(work, "rev-parse", "HEAD")
	publish("diverging remote change")
	if err := Pull(ctx, work); err == nil {
		t.Fatal("pull accepted divergent history")
	}
	if must(work, "rev-parse", "HEAD") != local || must(work, "status", "--porcelain") != "" {
		t.Fatal("failed pull changed the local history or working tree")
	}
}
