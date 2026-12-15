package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestUncommitPreservesIndexAndWorkingTree(t *testing.T) {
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
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) {
		t.Helper()
		git("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", message)
	}
	git("init", "-b", "main")
	write("project.txt", "base")
	git("add", "project.txt")
	commit("Initial project")
	first := git("rev-parse", "HEAD")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	write("project.txt", "second")
	git("add", "project.txt")
	commit("Update project")
	entries, err := Revisions(ctx, root, Committed)
	if err != nil || len(entries) != 1 || entries[0].Subject != "Update project" {
		t.Fatal(entries, err)
	}
	tip := entries[0].ID
	write("project.txt", "working copy")
	write("staged.txt", "extra staged file")
	git("add", "staged.txt")
	write("untracked.txt", "untracked")
	beforeIndex := git("ls-files", "--stage")
	beforeWork := git("diff")
	if _, err := Uncommit(ctx, root, "wrong-tip"); err == nil {
		t.Fatal("stale selection accepted")
	}
	git("update-ref", "refs/remotes/another/main", "HEAD")
	if _, err := Uncommit(ctx, root, tip); err == nil {
		t.Fatal("remotely tracked commit was undone")
	}
	git("update-ref", "-d", "refs/remotes/another/main")
	message, err := Uncommit(ctx, root, tip)
	if err != nil || message != "Update project" {
		t.Fatal(message, err)
	}
	if git("rev-parse", "HEAD") != first || git("rev-parse", "ORIG_HEAD") != tip+"\n" {
		t.Fatal("unexpected branch or recovery ref")
	}
	if git("ls-files", "--stage") != beforeIndex || git("diff") != beforeWork {
		t.Fatal("index or unstaged changes were altered")
	}
	if content, err := os.ReadFile(filepath.Join(root, "untracked.txt")); err != nil || string(content) != "untracked\n" {
		t.Fatal(string(content), err)
	}
	git("update-ref", "-d", "refs/remotes/origin/main")
	entries, err = Revisions(ctx, root, Committed)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if _, err := Uncommit(ctx, root, entries[0].ID); err != nil {
		t.Fatal(err)
	}
	status := ReadStatus(ctx, root)
	if !status.Initial || status.StagedCount != 2 || git("rev-parse", "ORIG_HEAD") != first {
		t.Fatal(status)
	}
	if git("ls-files", "--stage") != beforeIndex || git("diff") != beforeWork {
		t.Fatal("uncommitting the first commit altered files")
	}
}
