package git

import (
	"context"
	"testing"
)

func TestBranches(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	must := func(args ...string) string {
		t.Helper()
		out, err := run(ctx, root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	must("init", "-b", "main")
	if refs, err := Branches(ctx, root); err != nil || len(refs) != 0 {
		t.Fatal(refs, err)
	}
	must("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "start")
	must("branch", "feature/sidebar")
	must("update-ref", "refs/remotes/origin/main", "HEAD")
	must("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	refs, err := Branches(ctx, root)
	if err != nil || len(refs) != 3 || refs[0].Name != "feature/sidebar" || refs[0].Default ||
		refs[1].Name != "main" || !refs[1].Current || !refs[1].Default || refs[2].Name != "origin/main" || !refs[2].Remote || refs[2].Default {
		t.Fatal(refs, err)
	}
	must("update-ref", "refs/remotes/origin/trunk", "HEAD")
	must("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	must("update-ref", "refs/remotes/fork/main", "HEAD")
	must("symbolic-ref", "refs/remotes/fork/HEAD", "refs/remotes/fork/main")
	refs, err = Branches(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ref := range refs {
		if ref.Name == "origin/trunk" {
			found = true
		}
		if ref.Default != (ref.Name == "origin/trunk") {
			t.Fatalf("unexpected default marker on %+v", ref)
		}
	}
	if !found {
		t.Fatal("remote default branch is missing")
	}
	if must("branch", "--show-current") != "main\n" || must("status", "--porcelain") != "" {
		t.Fatal("repository changed")
	}
}

func TestBranchManagement(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	must := func(args ...string) {
		t.Helper()
		if _, err := run(ctx, root, args...); err != nil {
			t.Fatal(err)
		}
	}
	must("init", "-b", "main")
	must("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial")
	if err := CreateBranch(ctx, root, "topic/new"); err != nil {
		t.Fatal(err)
	}
	if err := CreateBranch(ctx, root, "topic/new"); err == nil {
		t.Fatal("duplicate branch created")
	}
	if err := RenameBranch(ctx, root, "topic/new", "main"); err == nil {
		t.Fatal("existing branch replaced")
	}
	if err := RenameBranch(ctx, root, "topic/new", "topic/review"); err != nil {
		t.Fatal(err)
	}
	if err := DeleteBranch(ctx, root, "main"); err == nil {
		t.Fatal("current branch deleted")
	}
	if err := DeleteBranch(ctx, root, "topic/review"); err != nil {
		t.Fatal(err)
	}
	must("switch", "-c", "unmerged")
	must("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "unmerged change")
	must("switch", "main")
	if err := DeleteBranch(ctx, root, "unmerged"); err == nil {
		t.Fatal("unmerged branch deleted")
	}
	refs, err := Branches(ctx, root)
	if err != nil || len(refs) != 2 || refs[0].Name != "main" || !refs[0].Current || refs[1].Name != "unmerged" {
		t.Fatal(refs, err)
	}
}
