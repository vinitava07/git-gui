package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStashPreviewAndRestore(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := run(ctx, root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	write("tracked.txt", "base")
	git("add", "tracked.txt")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "base")
	write("tracked.txt", "staged edit")
	git("add", "tracked.txt")
	write("tracked.txt", "stashed edit")
	write("new [1].txt", "untracked content")
	git("stash", "push", "--include-untracked", "-m", "mixed")
	entries, err := Revisions(ctx, root, Stashes)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	entry := entries[0]
	files, err := StashFiles(ctx, root, entry.ID)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		diff, err := StashDiff(ctx, root, entry.ID, file)
		if err != nil {
			t.Fatal(err)
		}
		switch file.Path {
		case "tracked.txt":
			if !strings.Contains(diff, "+stashed edit") {
				t.Fatal(diff)
			}
		case "new [1].txt":
			if file.Code != "??" || !strings.Contains(diff, "+untracked content") {
				t.Fatal(file, diff)
			}
		default:
			t.Fatal(file)
		}
	}
	if err := UseStash(ctx, root, "apply", entry, true); err != nil {
		t.Fatal(err)
	}
	if got := git("show", ":tracked.txt"); got != "staged edit\n" {
		t.Fatal(got)
	}
	if got := git("diff", "--", "tracked.txt"); !strings.Contains(got, "+stashed edit") {
		t.Fatal(got)
	}
	git("reset", "--hard", "HEAD")
	if err := os.Remove(filepath.Join(root, "new [1].txt")); err != nil {
		t.Fatal(err)
	}
	write("tracked.txt", "conflicting change")
	git("add", "tracked.txt")
	git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "conflicting change")
	if err := UseStash(ctx, root, "pop", entry, false); err == nil {
		t.Fatal("conflicting pop reported success")
	}
	remaining, err := Revisions(ctx, root, Stashes)
	if err != nil || len(remaining) != 1 || remaining[0] != entry {
		t.Fatal(remaining, err)
	}
}
