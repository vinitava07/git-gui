package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIntegrationConflicts(t *testing.T) {
	for _, verb := range []string{"merge", "rebase", "cherry-pick"} {
		t.Run(verb, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			must := func(args ...string) string {
				t.Helper()
				out, err := run(ctx, root, args...)
				if err != nil {
					t.Fatal(err)
				}
				return strings.TrimSpace(out)
			}
			must("init", "-b", "main")
			must("config", "user.name", "Ramo")
			must("config", "user.email", "test@example.invalid")
			must("config", "commit.gpgsign", "false")
			path := "test [1].txt"
			save := func(text string) {
				if err := os.WriteFile(filepath.Join(root, path), []byte(text+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				must("add", "--", path)
				must("commit", "-m", text)
			}
			save("base")
			must("switch", "-c", "topic")
			save("topic")
			target := "topic"
			if verb == "cherry-pick" {
				target = must("rev-parse", "HEAD")
			}
			must("switch", "main")
			save("local")
			do := func(action string) error {
				s := ReadStatus(ctx, root)
				return (Integration{Verb: action, Branch: s.Branch, Operation: s.Operation, Path: path, Target: target}).Run(ctx, root)
			}
			old := must("rev-parse", "HEAD")
			if err := do(verb); err == nil {
				t.Fatal("expected conflict")
			}
			s := ReadStatus(ctx, root)
			if s.Operation != verb || s.Conflicts != 1 || s.StagedCount != 0 || s.ForView(Conflicts, "").Selected != path {
				t.Fatalf("%+v", s)
			}
			if err := do("continue"); err == nil {
				t.Fatal("continued unresolved conflict")
			}
			if err := do("abort"); err != nil {
				t.Fatal(err)
			}
			if must("rev-parse", "HEAD") != old {
				t.Fatal("abort changed HEAD")
			}
			if err := do(verb); err == nil {
				t.Fatal("expected conflict")
			}
			if err := do("theirs"); err != nil {
				t.Fatal(err)
			}
			if err := do("continue"); err != nil {
				t.Fatal(err)
			}
			s = ReadStatus(ctx, root)
			if s.Operation != "" || s.Conflicts != 0 || s.Error != "" || must("branch", "--show-current") != "main" {
				t.Fatal(s)
			}
		})
	}
}
