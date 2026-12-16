package git

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestViews(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Ramo & café")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if Read(ctx, dir, Changes, "").Branch != "No repository" {
		t.Fatal("expected invalid repository")
	}
	git := func(args ...string) {
		t.Helper()
		if _, err := run(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	if s := Read(ctx, dir, History, ""); s.Preview != "No commits yet." {
		t.Fatal(s)
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "example.txt"), []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("first")
	if s := Read(ctx, dir, Changes, ""); s.Selected != "example.txt" || !strings.Contains(s.Preview, "+first") {
		t.Fatal(s)
	}
	git("add", "example.txt")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "initial")
	if s := Read(ctx, dir, History, ""); s.Branch != "main" || s.ChangedCount != 0 || !strings.Contains(s.Preview, "initial") {
		t.Fatal(s)
	}
	write("second")
	git("add", "example.txt")
	write("third")
	if s := Read(ctx, dir, Changes, ""); s.StagedCount != 1 || s.Selected != "example.txt" || !strings.Contains(s.Preview, "+third") {
		t.Fatal(s)
	}
	if s := Read(ctx, dir, Staged, ""); !strings.Contains(s.Preview, "+second") || strings.Contains(s.Preview, "+third") {
		t.Fatal(s)
	}
}
func TestLimit(t *testing.T) {
	var b output
	n, err := io.Copy(&b, bytes.NewReader(make([]byte, limit*2)))
	if err != nil || n != limit*2 || b.Len() != limit+1 {
		t.Fatal(n, b.Len(), err)
	}
}

func TestCommitSelected(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	for _, args := range [][]string{{"init", "-b", "main"}, {"config", "user.name", "Ramo Test"}, {"config", "user.email", "ramo@example.invalid"}, {"config", "commit.gpgsign", "false"}} {
		if _, err := run(ctx, dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"sample [1].txt", "sample 1.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	selected := "sample [1].txt"
	toggle := func(v View) {
		t.Helper()
		s := Read(ctx, dir, v, selected)
		if s.Selected != selected {
			t.Fatal(s)
		}
		if err := Toggle(ctx, s, v, []string{s.Selected}); err != nil {
			t.Fatal(err)
		}
	}
	toggle(Changes)
	toggle(Staged)
	if err := Commit(ctx, dir, "Nothing staged before first commit"); !errors.Is(err, ErrNothingStaged) {
		t.Fatalf("expected empty index error, got %v", err)
	}
	toggle(Changes)
	if err := Commit(ctx, dir, "  "); err == nil {
		t.Fatal("blank commit accepted")
	}
	profile := WithIdentity(ctx, Identity{Name: "Ramo Work", Email: "work@example.org"})
	if err := Commit(profile, dir, "Add first sample"); err != nil {
		t.Fatal(err)
	}
	if out, err := run(ctx, dir, "log", "-1", "--format=%an %ae %cn %ce"); err != nil || strings.TrimSpace(out) != "Ramo Work work@example.org Ramo Work work@example.org" {
		t.Fatal(out, err)
	}
	if out, err := run(ctx, dir, "config", "user.name"); err != nil || strings.TrimSpace(out) != "Ramo Test" {
		t.Fatal(out, err)
	}
	if s := Read(ctx, dir, History, ""); s.ChangedCount != 1 || s.StagedCount != 0 || !strings.Contains(s.Preview, "Add first sample") {
		t.Fatal(s)
	}
	if err := Commit(ctx, dir, "Nothing staged after first commit"); !errors.Is(err, ErrNothingStaged) {
		t.Fatalf("expected empty index error, got %v", err)
	}
	if out, err := run(ctx, dir, "ls-files"); err != nil || strings.TrimSpace(out) != selected {
		t.Fatal(out, err)
	}
	if err := os.Remove(filepath.Join(dir, selected)); err != nil {
		t.Fatal(err)
	}
	toggle(Changes)
	toggle(Staged)
	if s := Read(ctx, dir, Changes, selected); s.StagedCount != 0 || !strings.Contains(s.Preview, "deleted file") {
		t.Fatal(s)
	}
}

func TestBatchIndex(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := run(ctx, dir, "init", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	paths := []string{"-one.txt", "two [1].txt", "two 1.txt"}
	for _, p := range paths {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(p), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := Read(ctx, dir, Changes, "")
	if err := Toggle(ctx, s, Changes, nil); err == nil {
		t.Fatal("empty selection accepted")
	}
	if err := Toggle(ctx, s, Changes, paths[:2]); err != nil {
		t.Fatal(err)
	}
	s = Read(ctx, dir, Staged, "")
	if s.StagedCount != 2 || s.ChangedCount != 1 || s.Files[1].Path != paths[1] {
		t.Fatal(s)
	}
	if err := Toggle(ctx, s, Staged, paths[:2]); err != nil {
		t.Fatal(err)
	}
	s = Read(ctx, dir, Changes, "")
	if s.StagedCount != 0 || s.ChangedCount != 3 {
		t.Fatal(s)
	}
}
