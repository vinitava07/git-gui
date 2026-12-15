package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileActions(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	must := func(args ...string) string {
		t.Helper()
		out, err := run(ctx, root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	must("init", "-b", "main")
	name := "file [1].txt"
	write(name, "base")
	write("other.txt", "base")
	must("add", "--", name, "other.txt")
	must("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "initial")
	write(name, "index")
	must("add", "--", name)
	write(name, "working")
	write("other.txt", "keep")
	write("new [1].txt", "new")
	write("unrelated.txt", "keep")
	if err := DiscardFile(ctx, root, File{Code: "MM", Path: name}); err != nil {
		t.Fatal(err)
	}
	if got := must("status", "--porcelain", "--", name); !strings.HasPrefix(got, "M ") {
		t.Fatal(got)
	}
	if err := StashFile(ctx, root, name); err != nil {
		t.Fatal(err)
	}
	if got := must("status", "--porcelain", "--", name); got != "" {
		t.Fatal(got)
	}
	if err := StashFile(ctx, root, "new [1].txt"); err != nil {
		t.Fatal(err)
	}
	if got := must("status", "--porcelain"); !strings.Contains(got, " M other.txt") || !strings.Contains(got, "?? unrelated.txt") || strings.Contains(got, "new [1].txt") {
		t.Fatal(got)
	}
	if err := DiscardFile(ctx, root, File{Code: "??", Path: "unrelated.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := must("status", "--porcelain"); got != " M other.txt\n" {
		t.Fatal(got)
	}
	if got := must("stash", "list"); strings.Count(got, "Ramo:") != 2 {
		t.Fatal(got)
	}
}
