package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwitchBranchWithLocalChanges(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	must := func(args ...string) string {
		t.Helper()
		out, err := run(ctx, dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	must("init", "-b", "main")
	must("config", "user.name", "Test")
	must("config", "user.email", "test@example.invalid")
	must("config", "commit.gpgsign", "false")
	write("tracked.txt", "base")
	must("add", "tracked.txt")
	must("commit", "-m", "Base")
	must("branch", "topic")
	write("tracked.txt", "staged")
	must("add", "tracked.txt")
	write("tracked.txt", "unstaged")
	write("draft.txt", "untracked")
	topic := Branch{Name: "topic"}
	before := must("status", "--porcelain")
	if _, err := SwitchBranchWithChanges(ctx, dir, topic, CheckBranchChanges); !errors.Is(err, ErrBranchHasChanges) {
		t.Fatalf("expected a choice before switching, got %v", err)
	}
	if must("branch", "--show-current") != "main" || must("status", "--porcelain") != before {
		t.Fatal("asking for a choice changed the checkout")
	}
	if stashed, err := SwitchBranchWithChanges(ctx, dir, topic, MoveBranchChanges); err != nil || stashed {
		t.Fatalf("move failed: stashed=%t err=%v", stashed, err)
	}
	if must("branch", "--show-current") != "topic" || must("status", "--porcelain") != before {
		t.Fatal("move lost local changes")
	}
	if stashed, err := SwitchBranchWithChanges(ctx, dir, Branch{Name: "main"}, StashBranchChanges); err != nil || !stashed {
		t.Fatalf("stash and switch failed: stashed=%t err=%v", stashed, err)
	}
	if must("branch", "--show-current") != "main" || must("status", "--porcelain") != "" {
		t.Fatal("stash and switch should leave a clean checkout on main")
	}
	if !strings.Contains(must("stash", "list"), "Ramo: before switching to main") ||
		must("show", "stash@{0}^3:draft.txt") != "untracked" {
		t.Fatal("stash did not retain the untracked draft")
	}
}

func TestPublishSwitchHistoryAndStashes(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	repo := filepath.Join(parent, "work")
	remote := filepath.Join(parent, "remote.git")
	must := func(dir string, args ...string) string {
		t.Helper()
		out, err := run(ctx, dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	must(parent, "init", "-b", "main", repo)
	must(parent, "init", "--bare", remote)
	must(repo, "remote", "add", "origin", remote)
	name := "notes [1].txt"
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save := func(message string) {
		t.Helper()
		must(repo, "add", "--", name)
		must(repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", message)
	}
	write("base")
	save("Initial commit")
	entries, err := Revisions(ctx, repo, History)
	if err != nil || len(entries) != 1 || entries[0].Subject != "Initial commit" {
		t.Fatal(entries, err)
	}
	files, err := RevisionFiles(ctx, repo, entries[0].ID)
	if err != nil || len(files) != 1 || files[0].Path != name || files[0].Code != "A" {
		t.Fatal(files, err)
	}
	diff, err := RevisionDiff(ctx, repo, entries[0].ID, name)
	if err != nil || !strings.Contains(diff, "+base") {
		t.Fatal(diff, err)
	}

	if err := Publish(ctx, repo, "origin"); err != nil {
		t.Fatal(err)
	}
	if status := RemoteStatus(ctx, repo); status.Upstream != "origin/main" {
		t.Fatal(status)
	}
	write("next")
	save("Update notes")
	if status := ReadStatus(ctx, repo); status.Ahead != 1 || status.Behind != 0 {
		t.Fatalf("expected one outgoing commit, got %+v", status)
	}
	if err := Push(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if must(remote, "rev-parse", "main") != must(repo, "rev-parse", "HEAD") {
		t.Fatal("push did not update remote")
	}
	if status := ReadStatus(ctx, repo); status.Error != "" || status.Ahead != 0 || status.Behind != 0 {
		t.Fatalf("expected synchronized branch after push, got %+v", status)
	}
	must(repo, "branch", "topic")
	must(repo, "push", "origin", "topic")
	must(repo, "branch", "-d", "topic")
	if err := SwitchBranch(ctx, repo, Branch{Name: "origin/topic", Remote: true}); err != nil {
		t.Fatal(err)
	}
	if status := RemoteStatus(ctx, repo); status.Branch != "topic" || status.Upstream != "origin/topic" {
		t.Fatal(status)
	}
	if err := SwitchBranch(ctx, repo, Branch{Name: "main"}); err != nil {
		t.Fatal(err)
	}

	write("stash me")
	if err := StashFile(ctx, repo, name); err != nil {
		t.Fatal(err)
	}
	stashes, err := Revisions(ctx, repo, Stashes)
	if err != nil || len(stashes) != 1 {
		t.Fatal(stashes, err)
	}
	if err := UseStash(ctx, repo, "apply", stashes[0], false); err != nil {
		t.Fatal(err)
	}
	if out := must(repo, "diff"); !strings.Contains(out, "+stash me") {
		t.Fatal(out)
	}
	must(repo, "restore", "--", name)
	if err := UseStash(ctx, repo, "pop", stashes[0], false); err != nil {
		t.Fatal(err)
	}
	if remaining, _ := Revisions(ctx, repo, Stashes); len(remaining) != 0 {
		t.Fatal(remaining)
	}
	if err := StashFile(ctx, repo, name); err != nil {
		t.Fatal(err)
	}
	stashes, err = Revisions(ctx, repo, Stashes)
	if err != nil || len(stashes) != 1 {
		t.Fatal(stashes, err)
	}
	wrong := stashes[0]
	wrong.ID = "invalid"
	if err := UseStash(ctx, repo, "drop", wrong, false); err == nil {
		t.Fatal("stale stash selector accepted")
	}
	if err := UseStash(ctx, repo, "drop", stashes[0], false); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"first", "second"} {
		write(text)
		if err := StashFile(ctx, repo, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := ClearStashes(ctx, repo, stashes); err == nil {
		t.Fatal("cleared an outdated list")
	}
	current, err := Revisions(ctx, repo, Stashes)
	if err != nil || len(current) != 2 {
		t.Fatal(current, err)
	}
	if err := ClearStashes(ctx, repo, current); err != nil {
		t.Fatal(err)
	}
	if remaining, _ := Revisions(ctx, repo, Stashes); len(remaining) != 0 {
		t.Fatal(remaining)
	}
}
