package git

import "context"

// A stash stores tracked changes relative to its first parent. Its optional
// third parent contains the untracked files as a separate root commit.
func StashFiles(ctx context.Context, root, id string) ([]File, error) {
	out, err := run(ctx, root, "diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", id+"^1", id, "--")
	if err != nil {
		return nil, err
	}
	files, err := parseRevisionFiles(out)
	if err != nil {
		return nil, err
	}
	if _, err = run(ctx, root, "rev-parse", "--verify", "--quiet", id+"^3"); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return files, nil
	}
	untracked, err := RevisionFiles(ctx, root, id+"^3")
	if err != nil {
		return nil, err
	}
	for i := range untracked {
		untracked[i].Code = "??"
	}
	return append(files, untracked...), nil
}

func StashDiff(ctx context.Context, root, id string, file File) (string, error) {
	if file.Code == "??" {
		return RevisionDiff(ctx, root, id+"^3", file.Path)
	}
	return run(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--no-textconv", id+"^1", id, "--", file.Path)
}
