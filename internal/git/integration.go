package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (f File) Conflicted() bool {
	switch f.Code {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

func operationAt(root string) string {
	dir := filepath.Join(root, ".git")
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		data, err := os.ReadFile(dir)
		if err != nil {
			return ""
		}
		path, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
		if !ok {
			return ""
		}
		dir = filepath.FromSlash(path)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
	}
	for _, entry := range []struct{ path, kind string }{
		{"rebase-merge", "rebase"}, {"rebase-apply/rebasing", "rebase"}, {"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"},
	} {
		if _, err := os.Stat(filepath.Join(dir, entry.path)); err == nil {
			return entry.kind
		}
	}
	return ""
}

type Integration struct {
	Verb, Target, Branch, Operation, Path string
}

func (i Integration) Run(ctx context.Context, root string) error {
	s := ReadStatusAtRoot(ctx, root)
	if s.Error != "" {
		return fmt.Errorf("%s", s.Error)
	}
	if s.Operation != i.Operation || s.Branch != i.Branch {
		return fmt.Errorf("Repository state changed. Review the current branch and retry.")
	}
	var args []string
	switch i.Verb {
	case "merge", "rebase", "cherry-pick":
		if s.Operation != "" || s.Conflicts > 0 || s.Initial || strings.HasPrefix(s.Branch, "HEAD (") {
			return fmt.Errorf("Start from a local branch with no pending operation.")
		}
		for _, f := range s.Files {
			if f.Code != "??" {
				return fmt.Errorf("Commit or stash tracked changes first.")
			}
		}
		if i.Verb == "cherry-pick" {
			if len(i.Target) != 40 && len(i.Target) != 64 {
				return fmt.Errorf("Select a commit.")
			}
			args = []string{"cherry-pick", "--no-edit", i.Target}
		} else {
			ref := "refs/heads/" + i.Target
			if _, err := run(ctx, root, "show-ref", "--verify", "--quiet", ref); err != nil {
				return fmt.Errorf("Choose an existing local branch.")
			}
			args = []string{"merge", "--no-edit", "--no-autostash", "--", ref}
			if i.Verb == "rebase" {
				args = []string{"rebase", "--no-autostash", ref}
			}
		}
	case "continue", "abort":
		if s.Operation == "" {
			return fmt.Errorf("No operation in progress.")
		}
		if i.Verb == "continue" && s.Conflicts != 0 {
			return fmt.Errorf("Resolve all conflicts first.")
		}
		args = []string{"-c", "core.editor=true", s.Operation, "--" + i.Verb}
		if s.Operation == "merge" && i.Verb == "continue" {
			args = []string{"commit", "--no-edit"}
		}
	case "ours", "theirs", "resolved":
		return resolveConflict(ctx, root, s, i)
	default:
		return fmt.Errorf("Unknown integration action.")
	}
	_, err := run(ctx, root, args...)
	return err
}

func resolveConflict(ctx context.Context, root string, s Snapshot, i Integration) error {
	for _, f := range s.Files {
		if f.Path != i.Path || !f.Conflicted() {
			continue
		}
		if i.Verb != "resolved" {
			deleted := i.Verb == "ours" && (f.Code == "DU" || f.Code == "UA" || f.Code == "DD") || i.Verb == "theirs" && (f.Code == "UD" || f.Code == "AU" || f.Code == "DD")
			if deleted {
				_, err := run(ctx, root, "rm", "--", i.Path)
				return err
			}
			if _, err := run(ctx, root, "checkout", "--"+i.Verb, "--", i.Path); err != nil {
				return err
			}
		}
		_, err := run(ctx, root, "add", "--", i.Path)
		return err
	}
	return fmt.Errorf("This file is no longer conflicted.")
}
