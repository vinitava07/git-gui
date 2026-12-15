package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type RemoteInfo struct {
	Branch, Upstream string
	Remotes          []string
}

func RemoteStatus(ctx context.Context, root string) RemoteInfo {
	branch, _ := run(ctx, root, "branch", "--show-current")
	upstream, _ := run(ctx, root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	remotes, _ := run(ctx, root, "remote")
	return RemoteInfo{strings.TrimSpace(branch), strings.TrimSpace(upstream), strings.Fields(remotes)}
}

func Push(ctx context.Context, root string) error {
	info := RemoteStatus(ctx, root)
	if info.Branch == "" || info.Upstream == "" {
		return fmt.Errorf("Publish the current branch before pushing.")
	}
	remote, err := run(ctx, root, "config", "--get", "branch."+info.Branch+".remote")
	if err != nil {
		return err
	}
	merge, err := run(ctx, root, "config", "--get", "branch."+info.Branch+".merge")
	if err != nil {
		return err
	}
	ref := strings.TrimSpace(merge)
	if !strings.HasPrefix(ref, "refs/heads/") {
		return fmt.Errorf("The upstream is not a remote branch.")
	}
	_, err = run(ctx, root, "push", "--no-follow-tags", "--", strings.TrimSpace(remote), "refs/heads/"+info.Branch+":"+ref)
	return err
}

func Publish(ctx context.Context, root, remote string) error {
	info := RemoteStatus(ctx, root)
	if info.Branch == "" || info.Upstream != "" {
		return fmt.Errorf("Select a local branch without an upstream to publish.")
	}
	for _, name := range info.Remotes {
		if name == remote {
			ref := "refs/heads/" + info.Branch
			_, err := run(ctx, root, "push", "--no-follow-tags", "--set-upstream", "--", name, ref+":"+ref)
			return err
		}
	}
	return fmt.Errorf("Select a configured remote.")
}

func SwitchBranch(ctx context.Context, root string, branch Branch) error {
	args := []string{"switch", "--no-guess", "--no-recurse-submodules"}
	if branch.Remote {
		refs, err := Branches(ctx, root)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if !ref.Remote && ref.Upstream == branch.Name {
				return SwitchBranch(ctx, root, ref)
			}
		}
		args = append(args, "--track")
	}
	_, err := run(ctx, root, append(args, "--", branch.Name)...)
	return err
}

type BranchSwitchMode int

const (
	CheckBranchChanges BranchSwitchMode = iota
	MoveBranchChanges
	StashBranchChanges
)

var ErrBranchHasChanges = errors.New("The working tree has local changes.")

func SwitchBranchWithChanges(ctx context.Context, root string, branch Branch, mode BranchSwitchMode) (bool, error) {
	changes := func() (string, error) {
		return run(ctx, root, "status", "--porcelain", "-z", "--untracked-files=normal", "--ignore-submodules=dirty")
	}
	status, err := changes()
	if err != nil {
		return false, err
	}
	if status != "" && mode == CheckBranchChanges {
		return false, ErrBranchHasChanges
	}
	stashed := false
	if status != "" && mode == StashBranchChanges {
		before, err := run(ctx, root, "stash", "list", "-1", "--format=%H")
		if err != nil {
			return false, err
		}
		if _, err := run(ctx, root, "stash", "push", "--include-untracked", "--message", "Ramo: before switching to "+branch.Name); err != nil {
			return false, err
		}
		after, err := run(ctx, root, "stash", "list", "-1", "--format=%H")
		if err != nil {
			return false, fmt.Errorf("Could not verify the stash. Review Stashes before switching: %w", err)
		}
		stashed = before != after && after != ""
		if remaining, err := changes(); err != nil {
			return stashed, fmt.Errorf("Could not check the working tree after stashing: %w", err)
		} else if remaining != "" {
			return stashed, fmt.Errorf("Git left some changes in the working tree. Review Changes and Stashes before switching.")
		}
	}
	if err := SwitchBranch(ctx, root, branch); err != nil {
		if stashed {
			return true, fmt.Errorf("Changes were saved in Stashes, but the branch switch failed: %w", err)
		}
		return false, err
	}
	return stashed, nil
}
