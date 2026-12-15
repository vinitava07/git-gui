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
	if err != nil || len(refs) != 3 || refs[0].Name != "feature/sidebar" || refs[1].Name != "main" || !refs[1].Current || refs[2].Name != "origin/main" || !refs[2].Remote {
		t.Fatal(refs, err)
	}
	if must("branch", "--show-current") != "main\n" || must("status", "--porcelain") != "" {
		t.Fatal("repository changed")
	}
}
