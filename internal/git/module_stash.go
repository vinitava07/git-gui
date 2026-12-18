package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const pointerStash = "Ramo: submodule pointer "

func moduleCheckout(ctx context.Context, root, name string) (string, string, error) {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", "", fmt.Errorf("Invalid submodule path.")
	}
	dir := filepath.Join(root, filepath.FromSlash(name))
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != filepath.Join(base, filepath.FromSlash(name)) {
		return "", "", fmt.Errorf("Invalid submodule directory.")
	}
	actual, err := Root(ctx, dir)
	if err != nil || filepath.Clean(actual) != filepath.Clean(dir) {
		return "", "", fmt.Errorf("Initialize the submodule first.")
	}
	status := ReadStatusAtRoot(ctx, dir)
	if status.Error != "" || status.Initial || status.Head == "" || status.Operation != "" || status.Conflicts > 0 {
		return "", "", fmt.Errorf("Check the submodule and finish any Git operation inside it first. %s", status.Error)
	}
	return dir, status.Head, nil
}

func ModuleHead(ctx context.Context, root, name string) (string, error) {
	_, head, err := moduleCheckout(ctx, root, name)
	return head, err
}

func stashModuleFiles(ctx context.Context, root, name string) error {
	dir, _, err := moduleCheckout(ctx, root, name)
	if err != nil {
		return err
	}
	before, err := run(ctx, dir, "stash", "list", "-1", "--format=%H")
	if err != nil {
		return err
	}
	if _, err = run(ctx, dir, "stash", "push", "--include-untracked", "-m", "Ramo: local edits in "+name); err != nil {
		return err
	}
	after, err := run(ctx, dir, "stash", "list", "-1", "--format=%H")
	if err != nil {
		return err
	}
	if after == before {
		return fmt.Errorf("No local file edits to stash inside %s. Use Changes to stash a changed commit pointer.", name)
	}
	return nil
}

// A gitlink is a commit ID, not a file. Build a two-parent stash with a
// disposable index so unrelated staged files never enter the stash.
func savePointer(ctx context.Context, root, name, head string) error {
	tmp, err := os.MkdirTemp("", "ramo-index-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	base, err := run(ctx, root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	base = strings.TrimSpace(base)
	index := context.WithValue(ctx, temporaryIndexKey{}, filepath.Join(tmp, "index"))
	if _, err = run(index, root, "read-tree", base); err != nil {
		return err
	}
	if _, err = run(index, root, "update-index", "--cacheinfo", "160000", head, name); err != nil {
		return err
	}
	tree, err := run(index, root, "write-tree")
	if err != nil {
		return err
	}
	parent, err := run(ctx, root, "commit-tree", base+"^{tree}", "-p", base, "-m", "Ramo: index before submodule stash")
	if err != nil {
		return err
	}
	msg := pointerStash + name
	id, err := run(ctx, root, "commit-tree", strings.TrimSpace(tree), "-p", base, "-p", strings.TrimSpace(parent), "-m", msg)
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	// The parent repository cannot keep a detached child commit alive.
	dir := filepath.Join(root, filepath.FromSlash(name))
	if _, err = run(ctx, dir, "update-ref", "refs/ramo/stashes/"+id, head); err != nil {
		return err
	}
	_, err = run(ctx, root, "stash", "store", "-m", msg, id)
	return err
}

type temporaryIndexKey struct{}

func ResetPointer(ctx context.Context, root, name, expected string, stash bool) error {
	dir, head, err := moduleCheckout(ctx, root, name)
	if err != nil {
		return err
	}
	if expected != "" && head != expected {
		return fmt.Errorf("Submodule commit changed. Review it again.")
	}
	status := ReadStatusAtRoot(ctx, root)
	for _, f := range status.Files {
		if f.Path != name || !status.IsModule(name) || f.Code[1] != 'M' || f.Conflicted() {
			continue
		}
		if stash {
			if f.Code[0] != ' ' {
				return fmt.Errorf("Unstage this submodule before stashing its commit pointer.")
			}
			if err := savePointer(ctx, root, name, head); err != nil {
				return err
			}
		}
		current, err := run(ctx, dir, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return err
		}
		if strings.TrimSpace(current) != head {
			return fmt.Errorf("The submodule moved during this operation. Review Changes and Stashes.")
		}
		err = runSubmodule(ctx, root, "update", "--checkout", "--", name)
		if err != nil && stash {
			return fmt.Errorf("Pointer saved in parent Stashes. Could not restore the recorded commit: %w", err)
		}
		return err
	}
	return fmt.Errorf("Submodule state changed. Refresh and try again.")
}

func applyPointer(ctx context.Context, root, id string, restoreIndex bool) error {
	out, err := run(ctx, root, "diff-tree", "--no-commit-id", "-r", "--raw", "--no-abbrev", "-z", id+"^1", id, "--")
	if err != nil {
		return err
	}
	parts := strings.Split(out, "\x00")
	fields := strings.Fields(parts[0])
	if len(parts) != 3 || parts[2] != "" || len(fields) != 5 || fields[0] != ":160000" || fields[1] != "160000" {
		return fmt.Errorf("Invalid submodule pointer stash.")
	}
	name := parts[1]
	dir, head, err := moduleCheckout(ctx, root, name)
	if err != nil {
		return err
	}
	index, err := run(ctx, root, "ls-files", "--stage", "-z", "--", name)
	if err != nil || head != fields[2] || index != "160000 "+head+" 0\t"+name+"\x00" {
		return fmt.Errorf("Restore the original submodule commit before applying this stash.")
	}
	if _, err = run(ctx, dir, "checkout", "--no-recurse-submodules", "--detach", fields[3], "--"); err != nil {
		return err
	}
	if restoreIndex {
		_, err = run(ctx, root, "add", "--", name)
	}
	return err
}
