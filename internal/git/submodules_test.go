package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
