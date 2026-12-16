package git

import (
	"context"
	"fmt"
	"strings"
)

// Fetch updates and prunes remote-tracking branches for the current remote.
func Fetch(ctx context.Context, root string) error {
	remotes, err := run(ctx, root, "remote")
	if err != nil {
		return err
	}
	if strings.TrimSpace(remotes) == "" {
		return fmt.Errorf("This repository has no configured remote.")
	}
	_, err = run(ctx, root, "fetch", "--prune", "--no-prune-tags")
	return err
}

type BranchSyncResult int

const (
	BranchFetched BranchSyncResult = iota
	BranchPulled
	BranchUpstreamMissing
	BranchUpToDate
	BranchAhead
)

// SyncBranch fetches once and fast-forwards the branch from its freshly fetched
// upstream. Git rejects a divergent history or changes it would overwrite.
func SyncBranch(ctx context.Context, root, expectedBranch string) (BranchSyncResult, error) {
	if err := Fetch(ctx, root); err != nil {
		return BranchFetched, fmt.Errorf("Fetch failed: %w", err)
	}
	current, err := run(ctx, root, "branch", "--show-current")
	if err != nil {
		return BranchFetched, err
	}
	if branch := strings.TrimSpace(current); branch == "" || branch != expectedBranch {
		return BranchFetched, fmt.Errorf("The checked-out branch changed during synchronization.")
	}
	configured, _ := run(ctx, root, "config", "--get", "branch."+expectedBranch+".merge")
	if err := ctx.Err(); err != nil {
		return BranchFetched, err
	}
	if strings.TrimSpace(configured) == "" {
		return BranchFetched, nil
	}
	upstream, err := run(ctx, root, "rev-parse", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		if ctx.Err() != nil {
			return BranchFetched, ctx.Err()
		}
		return BranchUpstreamMissing, nil
	}
	upstream = strings.TrimSpace(upstream)
	counts, err := run(ctx, root, "rev-list", "--left-right", "--count", "HEAD..."+upstream)
	if err != nil {
		return BranchFetched, err
	}
	aheadBehind := strings.Fields(counts)
	if len(aheadBehind) == 2 && aheadBehind[1] == "0" {
		if aheadBehind[0] == "0" {
			return BranchUpToDate, nil
		}
		return BranchAhead, nil
	}
	if _, err := run(ctx, root, "-c", "submodule.recurse=false", "merge", "--ff-only", "--no-autostash", "--", upstream); err != nil {
		return BranchFetched, fmt.Errorf("Fast-forward failed: %w", err)
	}
	return BranchPulled, nil
}

// Pull fast-forwards the checked-out branch to its configured upstream.
func Pull(ctx context.Context, root string) error {
	if _, err := run(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Pull requires a current branch with a configured upstream: %w", err)
	}
	_, err := run(ctx, root, "pull", "--ff-only", "--no-rebase", "--no-autostash")
	return err
}
