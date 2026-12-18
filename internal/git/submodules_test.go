package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParentChangesHideSubmoduleWorkingTreeEdits(t *testing.T) {
	ctx := context.Background()
	parent, source := t.TempDir(), t.TempDir()
	must := func(dir string, args ...string) {
		t.Helper()
		if _, err := run(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(dir, message string) {
		t.Helper()
		must(dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", message)
	}
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	must(source, "init", "-b", "main")
	write(source, "tracked.txt", "original")
	must(source, "add", "tracked.txt")
	commit(source, "Initial")
	must(parent, "init", "-b", "main")
	for _, name := range []string{"tracked-edit", "untracked-edit"} {
		must(parent, "-c", "protocol.file.allow=always", "submodule", "add", "--", source, name)
	}
	commit(parent, "Add submodules")
	must(parent, "submodule", "deinit", "--all")
	must(parent, "config", "submodule.active", "tracked-edit")
	if err := EditSubmodule(ctx, parent, UpdateAllSubmodules, "", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := Submodules(ctx, parent); err != nil || len(got) != 2 || !got[0].Initialized || !got[1].Initialized {
		t.Fatalf("update all must initialize both submodules: %+v, %v", got, err)
	}
	tracked := filepath.Join(parent, "tracked-edit")
	write(tracked, "tracked.txt", "edited")
	write(filepath.Join(parent, "untracked-edit"), "draft.txt", "new file")
	if got := Read(ctx, parent, Changes, ""); got.Error != "" || got.ChangedCount != 0 || len(got.Files) != 0 {
		t.Fatalf("submodule working tree edits appeared in the parent: %+v", got)
	}
	if got := Read(ctx, tracked, Changes, ""); got.ChangedCount != 1 || got.Selected != "tracked.txt" {
		t.Fatalf("working tree edits should still be visible inside the submodule: %+v", got)
	}

	workspace := ReadWorkspace(ctx, parent)
	if !workspace.LocalEditsOnly("tracked-edit") || !workspace.LocalEditsOnly("untracked-edit") {
		t.Fatalf("missing local edits in Changes: %+v", workspace)
	}
	snapshot := CaptureModuleEdits(ctx, parent, "tracked-edit")
	if snapshot.Err != nil {
		t.Fatal(snapshot.Err)
	}
	write(tracked, "tracked.txt", "changed during confirmation")
	if err := snapshot.DiscardModuleEdits(ctx, parent, "tracked-edit"); err == nil {
		t.Fatal("discard accepted stale confirmation")
	}
	if err := CaptureModuleEdits(ctx, parent, "tracked-edit").DiscardModuleEdits(ctx, parent, "tracked-edit"); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(parent, "untracked-edit")
	must(child, "config", "user.name", "Test")
	must(child, "config", "user.email", "test@example.invalid")
	if err := EditSubmodule(ctx, parent, StashModuleFiles, "untracked-edit", ""); err != nil {
		t.Fatal(err)
	}
	must(child, "rev-parse", "--verify", "refs/stash")
	if got := ReadWorkspace(ctx, parent); got.Error != "" || got.ChangedCount != 0 {
		t.Fatalf("cleanup left changes: %+v", got)
	}
	write(tracked, "tracked.txt", "edited")
	commit(source, "Advance the commit without changing files")
	must(tracked, "fetch", "origin")
	must(tracked, "switch", "--detach", "FETCH_HEAD")
	changed := Read(ctx, parent, Changes, "tracked-edit")
	if changed.ChangedCount != 1 || changed.Selected != "tracked-edit" || !strings.Contains(changed.Preview, "+Subproject commit") || strings.Contains(changed.Preview, "-dirty") {
		t.Fatalf("the parent should display only the real commit pointer change: %+v", changed)
	}
	if err := StashFile(ctx, parent, changed.Selected); err == nil || !strings.Contains(err.Error(), "Submodules") {
		t.Fatalf("stash should direct the user to the submodule: %v", err)
	}
	if err := Toggle(ctx, changed, Changes, []string{changed.Selected}); err != nil {
		t.Fatal(err)
	}
	if got := Read(ctx, parent, Staged, "tracked-edit"); got.StagedCount != 1 || got.ChangedCount != 0 || got.Selected != "tracked-edit" {
		t.Fatalf("the commit pointer should be stageable without showing local submodule edits: %+v", got)
	}
}

func TestSubmoduleLifecycle(t *testing.T) {
	ctx := context.Background()
	parent, source := t.TempDir(), t.TempDir()
	must := func(dir string, args ...string) string {
		t.Helper()
		out, err := run(ctx, dir, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, dir := range []string{parent, source} {
		must(dir, "init", "-b", "main")
		must(dir, "config", "user.name", "Ramo Test")
		must(dir, "config", "user.email", "test@example.invalid")
		must(dir, "config", "commit.gpgsign", "false")
	}
	for name, content := range map[string]string{"tracked.txt": "original\n", ".gitignore": "ignored.txt\n"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	must(source, "add", ".")
	must(source, "commit", "-m", "Initial")
	name := "lib [1]"
	must(parent, "-c", "protocol.file.allow=always", "submodule", "add", "--", source, name)
	must(parent, "commit", "-m", "Add dependency")

	read := func(initialized bool) {
		t.Helper()
		got, err := Submodules(ctx, parent)
		if err != nil || len(got) != 1 || got[0].Path != name || got[0].Initialized != initialized || got[0].Revision != strings.TrimSpace(must(source, "rev-parse", "HEAD")) {
			t.Fatalf("unexpected submodule list: %+v, %v", got, err)
		}
	}
	read(true)
	for _, action := range []SubmoduleAction{SyncSubmodule, UpdateSubmodule} {
		if err := EditSubmodule(ctx, parent, action, name, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := EditSubmodule(ctx, parent, RemoveSubmodule, "unrelated", ""); err == nil {
		t.Fatal("untracked path accepted for removal")
	}
	if err := EditSubmodule(ctx, parent, AddSubmodule, "../escape", "https://example.invalid/repo.git"); err == nil {
		t.Fatal("path outside the repository accepted")
	}
	marker := filepath.Join(parent, name, "local.txt")
	if err := os.WriteFile(marker, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EditSubmodule(ctx, parent, RemoveSubmodule, name, ""); err == nil {
		t.Fatal("dirty submodule removal should fail")
	}
	worktree := filepath.Join(parent, name)
	head, parentIndex := must(worktree, "rev-parse", "HEAD"), must(parent, "ls-files", "--stage")
	tracked, ignored := filepath.Join(worktree, "tracked.txt"), filepath.Join(worktree, "ignored.txt")
	for file, content := range map[string]string{tracked: "staged\n", ignored: "keep this\n"} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	must(worktree, "add", "tracked.txt")
	if err := os.WriteFile(tracked, []byte("unstaged\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EditSubmodule(ctx, parent, CleanSubmodule, name, ""); err != nil {
		t.Fatal(err)
	}
	if got := must(worktree, "status", "--porcelain"); got != "" {
		t.Fatalf("cleanup left local changes: %q", got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("untracked file still exists: %v", err)
	}
	if got, err := os.ReadFile(ignored); err != nil || string(got) != "keep this\n" {
		t.Fatalf("cleanup should preserve ignored files: %q, %v", got, err)
	}
	if must(worktree, "rev-parse", "HEAD") != head || must(parent, "ls-files", "--stage") != parentIndex {
		t.Fatal("cleanup changed the submodule commit or the parent index")
	}
	if err := os.Remove(ignored); err != nil {
		t.Fatal(err)
	}
	must(parent, "submodule", "deinit", "--", name)
	read(false)
	if err := EditSubmodule(ctx, parent, UpdateSubmodule, name, ""); err != nil {
		t.Fatal(err)
	}
	read(true)
	if err := EditSubmodule(ctx, parent, RemoveSubmodule, name, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := Submodules(ctx, parent); err != nil || len(got) != 0 {
		t.Fatalf("submodule should be staged for removal: %+v, %v", got, err)
	}
}
