package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func fileStatus(ctx context.Context, root, path string) (string, error) {
	out, err := run(ctx, root, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=dirty", "--", path)
	if err != nil {
		return "", err
	}
	entry, remaining, _ := strings.Cut(out, "\x00")
	if len(entry) < 4 || entry[3:] != path || remaining != "" {
		return "", fmt.Errorf("The selected file is no longer changed. Refresh and try again.")
	}
	code := entry[:2]
	switch code {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return "", fmt.Errorf("Resolve the file's Git conflict first.")
	}
	if code != "??" {
		index, err := run(ctx, root, "ls-files", "--stage", "--", path)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(index, "160000 ") {
			return "", fmt.Errorf("Use Restore recorded in Submodules to restore the recorded commit, or open the submodule to stash its local files.")
		}
	}
	return code, nil
}

func StashFile(ctx context.Context, root, path string) error {
	if _, err := fileStatus(ctx, root, path); err != nil {
		return err
	}
	_, err := run(ctx, root, "stash", "push", "--include-untracked", "--message", "Ramo: "+path, "--", ":(literal)"+path)
	return err
}

func StashAll(ctx context.Context, root string) error {
	state := ReadWorkspaceAtRoot(ctx, root)
	if state.Error != "" {
		return fmt.Errorf("%s", state.Error)
	}
	for _, name := range state.ModuleNames() {
		if state.ModuleEdits(name) {
			if err := EditSubmodule(ctx, root, StashModuleFiles, name, ""); err != nil {
				return err
			}
		}
	}
	_, err := run(ctx, root, "stash", "push", "--include-untracked", "--message", "Ramo: all local changes")
	return err
}

func DiscardAll(ctx context.Context, root string) error {
	state := ReadWorkspaceAtRoot(ctx, root)
	if state.Error != "" {
		return fmt.Errorf("%s", state.Error)
	}
	if state.Conflicts > 0 || state.Operation != "" {
		return fmt.Errorf("Resolve or abort the current Git operation before discarding all changes.")
	}
	for _, name := range state.ModuleNames() {
		if state.ModuleEdits(name) {
			if err := EditSubmodule(ctx, root, CleanSubmodule, name, ""); err != nil {
				return err
			}
		}
	}
	if _, err := run(ctx, root, "restore", "--source=HEAD", "--staged", "--worktree", "--no-recurse-submodules", "--", "."); err != nil {
		return err
	}
	_, err := run(ctx, root, "clean", "-fd", "--", ".")
	return err
}

func DiscardFile(ctx context.Context, root string, file File, expected ...DiscardSnapshot) error {
	path := file.Path
	code, err := fileStatus(ctx, root, path)
	if err != nil {
		return err
	}
	if code != file.Code {
		return fmt.Errorf("The file status changed. Refresh and try again.")
	}
	if len(expected) > 0 && !expected[0].matches(CaptureDiscard(root, path)) {
		return fmt.Errorf("File changed since confirmation opened. Review the latest contents before discarding.")
	}
	if code == "??" {
		tree, err := os.OpenRoot(root)
		if err != nil {
			return err
		}
		defer tree.Close()
		local := filepath.FromSlash(path)
		info, err := tree.Lstat(local)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("The selected file is now a directory.")
		}
		return tree.Remove(local)
	}
	if code[1] == ' ' {
		return fmt.Errorf("The file has no unstaged changes.")
	}
	_, err = run(ctx, root, "restore", "--worktree", "--", path)
	return err
}
