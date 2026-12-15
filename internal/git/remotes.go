package git

import (
	"context"
	"fmt"
	"strings"
)

// Fetch updates refs using Git's default remote for the current branch.
func Fetch(ctx context.Context, root string) error {
	remotes, err := run(ctx, root, "remote")
	if err != nil {
		return err
	}
	if strings.TrimSpace(remotes) == "" {
		return fmt.Errorf("This repository has no configured remote.")
	}
	_, err = run(ctx, root, "fetch")
	return err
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
