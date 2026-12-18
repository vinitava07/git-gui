package git

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Revision struct{ ID, Ref, Subject string }

func Revisions(ctx context.Context, root string, view View) ([]Revision, error) {
	entries, _, err := RevisionPage(ctx, root, view, 0)
	return entries, err
}

func (s *Snapshot) CountLocal(ctx context.Context) {
	if s.Initial || s.Root == "" {
		return
	}
	out, err := run(ctx, s.Root, "rev-list", "--count", s.Head, "--not", "--remotes")
	if err != nil {
		s.LocalCount = -1
		return
	}
	s.LocalCount, err = strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		s.LocalCount = -1
	}
}

func RevisionPage(ctx context.Context, root string, view View, page int) ([]Revision, bool, error) {
	const size = 60
	args := []string{"log", fmt.Sprintf("--skip=%d", page*size), fmt.Sprintf("--max-count=%d", size+1), "--format=%H%x00%h%x00%s"}
	if view == Committed {
		args = append(args, "HEAD", "--not", "--remotes")
	}
	if view == Stashes {
		args = []string{"stash", "list", "--format=%H%x00%gd%x00%s"}
	}
	out, err := run(ctx, root, args...)
	if err != nil {
		return nil, false, err
	}
	if strings.HasSuffix(out, "[Preview limited to 512 KiB]") {
		return nil, false, fmt.Errorf("Commit list exceeds the display limit.")
	}
	var records []Revision
	for _, line := range strings.Split(out, "\n") {
		fields := strings.SplitN(line, "\x00", 3)
		if len(fields) == 3 {
			records = append(records, Revision{fields[0], fields[1], fields[2]})
		}
	}
	if view != Stashes && len(records) > size {
		return records[:size], true, nil
	}
	return records, false, nil
}

func RevisionFiles(ctx context.Context, root, id string) ([]File, error) {
	out, err := run(ctx, root, "diff-tree", "--root", "--no-commit-id", "--first-parent", "-m", "-r", "--no-renames", "--name-status", "-z", id, "--")
	if err != nil {
		return nil, err
	}
	return parseRevisionFiles(out)
}

func parseRevisionFiles(out string) ([]File, error) {
	records := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if out == "" {
		return nil, nil
	}
	if len(records)%2 != 0 || strings.Contains(out, "[Preview limited to") {
		return nil, fmt.Errorf("Too many changed files to display.")
	}
	files := make([]File, 0, len(records)/2)
	for i := 0; i < len(records); i += 2 {
		files = append(files, File{Code: records[i], Path: records[i+1]})
	}
	return files, nil
}

func RevisionDiff(ctx context.Context, root, id, path string) (string, error) {
	out, err := run(ctx, root, "diff-tree", "--root", "--no-commit-id", "--first-parent", "-m", "-r", "-p", "--no-renames", "--no-ext-diff", "--no-textconv", id, "--", path)
	return out, err
}

func ClearStashes(ctx context.Context, root string, expected []Revision) error {
	current, err := Revisions(ctx, root, Stashes)
	if err != nil {
		return err
	}
	if len(expected) == 0 || !slices.Equal(current, expected) {
		return fmt.Errorf("The stash list changed. Review it before clearing all stashes.")
	}
	_, err = run(ctx, root, "stash", "clear")
	return err
}

func UseStash(ctx context.Context, root, action string, stash Revision, restoreIndex bool) error {
	switch action {
	case "apply", "pop", "drop":
	default:
		return fmt.Errorf("Unknown stash action")
	}
	// Resolve the current selector again in case an external Git command changed the list.
	id, err := run(ctx, root, "rev-parse", "--verify", stash.Ref)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("The stash list changed. Select the stash again.")
	}
	if strings.TrimSpace(id) != stash.ID {
		return fmt.Errorf("The stash list changed. Select the stash again.")
	}
	if action != "drop" && strings.HasPrefix(stash.Subject, pointerStash) {
		if err := applyPointer(ctx, root, stash.ID, restoreIndex); err != nil {
			return err
		}
		if action == "pop" {
			return UseStash(ctx, root, "drop", stash, false)
		}
		return nil
	}
	args := []string{"stash", action}
	if restoreIndex && action != "drop" {
		args = append(args, "--index")
	}
	target := stash.Ref
	if action == "apply" {
		target = stash.ID
	}
	_, err = run(ctx, root, append(args, "--", target)...)
	if err != nil && action == "pop" {
		return fmt.Errorf("Pop did not complete. Review Changes before retrying.\n%w", err)
	}
	return err
}
