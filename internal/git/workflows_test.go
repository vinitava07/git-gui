package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	if err := Push(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if must(remote, "rev-parse", "main") != must(repo, "rev-parse", "HEAD") {
		t.Fatal("push did not update remote")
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
	if remaining, _ := Revisions(ctx, repo, Stashes); len(remaining) != 0 {
		t.Fatal(remaining)
	}
}
