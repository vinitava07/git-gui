package git

import (
	"context"
	"strings"
)

type Branch struct {
	Name, Hash, Upstream                   string
	Current, Remote, Default, UpstreamGone bool
}

// Only inspect local refs. This never contacts a remote or changes HEAD.
func Branches(ctx context.Context, dir string) ([]Branch, error) {
	out, err := run(ctx, dir, "for-each-ref", "--sort=refname", "--format=%(refname)%00%(HEAD)%00%(objectname:short)%00%(upstream:short)%00%(symref)%00%(upstream:track)", "refs/heads/", "refs/remotes/")
	if err != nil {
		return nil, err
	}
	var refs []Branch
	defaults := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 6 {
			continue
		}
		name, remote := strings.CutPrefix(fields[0], "refs/remotes/")
		if fields[4] != "" {
			if remoteName, ok := strings.CutSuffix(name, "/HEAD"); remote && ok {
				if _, ok := strings.CutPrefix(fields[4], "refs/remotes/"+remoteName+"/"); ok {
					defaults[remoteName] = strings.TrimPrefix(fields[4], "refs/remotes/")
				}
			}
			continue
		}
		if !remote {
			name = strings.TrimPrefix(name, "refs/heads/")
		}
		refs = append(refs, Branch{Name: name, Remote: remote, Current: fields[1] == "*", Hash: fields[2], Upstream: fields[3], UpstreamGone: fields[5] == "[gone]"})
	}
	defaultRemote := "origin"
	if defaults[defaultRemote] == "" && len(defaults) == 1 {
		for remote := range defaults {
			defaultRemote = remote
		}
	}
	if remoteBranch := defaults[defaultRemote]; remoteBranch != "" {
		localName := strings.TrimPrefix(remoteBranch, defaultRemote+"/")
		defaultIndex, bestMatch := -1, 0
		for i, ref := range refs {
			var match int
			switch {
			case !ref.Remote && ref.Upstream == remoteBranch && ref.Name == localName:
				match = 4
			case !ref.Remote && ref.Upstream == remoteBranch:
				match = 3
			case !ref.Remote && ref.Upstream == "" && ref.Name == localName:
				match = 2
			case ref.Remote && ref.Name == remoteBranch:
				match = 1
			}
			if match > bestMatch {
				defaultIndex, bestMatch = i, match
			}
		}
		if defaultIndex >= 0 {
			refs[defaultIndex].Default = true
		}
	}
	return refs, nil
}

func CreateBranch(ctx context.Context, root, name string) error {
	_, err := run(ctx, root, "branch", "--", name)
	return err
}

func RenameBranch(ctx context.Context, root, oldName, newName string) error {
	_, err := run(ctx, root, "branch", "-m", "--", oldName, newName)
	return err
}

func DeleteBranch(ctx context.Context, root, name string) error {
	_, err := run(ctx, root, "branch", "-d", "--", name)
	return err
}
