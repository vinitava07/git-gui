package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Uncommit moves the branch tip and saves the old tip in ORIG_HEAD.
func Uncommit(ctx context.Context, root, expected string) (string, error) {
	branch, err := run(ctx, root, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", fmt.Errorf("Check out a local branch before uncommitting: %w", err)
	}
	branch = strings.TrimSpace(branch)
	if !strings.HasPrefix(branch, "refs/heads/") {
		return "", fmt.Errorf("Check out a local branch before uncommitting.")
	}
	parents, err := run(ctx, root, "rev-list", "--parents", "-n", "1", branch)
	if err != nil {
		return "", err
	}
	commits := strings.Fields(parents)
	if len(commits) == 0 || commits[0] != expected {
		return "", fmt.Errorf("The branch tip changed. Refresh and select the latest commit.")
	}
	if len(commits) > 2 {
		return "", fmt.Errorf("Merge commits cannot be uncommitted here.")
	}
	published, err := run(ctx, root, "for-each-ref", "--count=1", "--contains", expected, "--format=%(refname)", "refs/remotes/")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(published) != "" {
		return "", fmt.Errorf("This commit is already present in a remote-tracking branch.")
	}
	paths, err := run(ctx, root, "rev-parse", "--git-path", "MERGE_HEAD", "--git-path", "CHERRY_PICK_HEAD", "--git-path", "REVERT_HEAD", "--git-path", "rebase-merge", "--git-path", "rebase-apply", "--git-path", "sequencer")
	if err != nil {
		return "", err
	}
	for _, path := range strings.Split(strings.TrimSuffix(paths, "\n"), "\n") {
		path = filepath.FromSlash(path)
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if _, err := os.Stat(path); err == nil {
			return "", fmt.Errorf("Finish the Git operation in progress before uncommitting.")
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	conflicts, err := run(ctx, root, "ls-files", "--unmerged")
	if err != nil {
		return "", err
	}
	if conflicts != "" {
		return "", fmt.Errorf("Resolve Git conflicts before uncommitting.")
	}
	message, err := run(ctx, root, "show", "-s", "--format=%B", expected)
	if err != nil {
		return "", err
	}
	// Use the expected old object ID so an external commit cannot be overwritten.
	command := "delete " + branch + " " + expected
	if len(commits) > 1 {
		command = "update " + branch + " " + commits[1] + " " + expected
	}
	input := "update ORIG_HEAD " + expected + "\n" + command + "\n"
	if _, err = runInput(ctx, root, input, "update-ref", "-m", "Ramo: uncommit", "--stdin"); err != nil {
		return "", err
	}
	return strings.TrimSpace(message), nil
}
