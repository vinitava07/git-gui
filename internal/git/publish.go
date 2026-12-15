package git

import (
	"context"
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
	args := []string{"switch", "--no-guess"}
	if branch.Remote {
		args = append(args, "--track")
	}
	_, err := run(ctx, root, append(args, "--", branch.Name)...)
	return err
}
