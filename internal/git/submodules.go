package git

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type Submodule struct {
	Branch, configName string
	Path               string
	Revision           string
	Initialized        bool
}

func Submodules(ctx context.Context, root string) ([]Submodule, error) {
	reader, writer := io.Pipe()
	defer reader.Close()
	done := make(chan error, 1)
	go func() {
		err := runTo(ctx, root, "", writer, "ls-files", "--stage", "-z")
		writer.CloseWithError(err)
		done <- err
	}()
	records := bufio.NewReader(reader)
	var modules []Submodule
	for {
		record, err := records.ReadString(0)
		if err == io.EOF {
			if commandErr := <-done; commandErr != nil {
				return nil, commandErr
			}
			if record != "" {
				return nil, fmt.Errorf("Incomplete submodule index output.")
			}
			break
		}
		if err != nil {
			return nil, err
		}
		record = strings.TrimSuffix(record, "\x00")
		header, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || fields[0] != "160000" || fields[2] != "0" {
			continue
		}
		_, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(name), ".git"))
		modules = append(modules, Submodule{Path: name, Revision: fields[1], Initialized: statErr == nil})
	}
	return modules, moduleBranches(ctx, root, modules)
}

type SubmoduleAction int

const (
	AddSubmodule SubmoduleAction = iota + 1
	UpdateSubmodule
	SyncSubmodule
	RemoveSubmodule
	CleanSubmodule
	UpdateAllSubmodules
	SetSubmoduleBranch
	RestoreSubmodule
	StashModuleFiles
)

func EditSubmodule(ctx context.Context, root string, action SubmoduleAction, name, remote string) error {
	if action == AddSubmodule {
		folder, err := CloneFolder(remote)
		if err != nil {
			return err
		}
		if name == "" {
			name = folder
		}
		if !validSubmodulePath(name) {
			return fmt.Errorf("Enter a path inside the repository.")
		}
		// Only add new paths. Git can otherwise adopt an existing repository.
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err == nil {
			return fmt.Errorf("The submodule path already exists.")
		} else if !os.IsNotExist(err) {
			return err
		}
		return runSubmodule(ctx, root, "add", "--", remote, name)
	}
	modules, err := Submodules(ctx, root)
	if err != nil {
		return err
	}
	if action == UpdateAllSubmodules {
		return updateModules(ctx, root, modules)
	}
	for _, module := range modules {
		if module.Path != name {
			continue
		}
		switch action {
		case SetSubmoduleBranch:
			return setModuleBranch(ctx, root, name, strings.TrimSpace(remote))
		case UpdateSubmodule:
			return updateModules(ctx, root, []Submodule{module})
		case StashModuleFiles:
			return stashModuleFiles(ctx, root, name)
		case RestoreSubmodule:
			return runSubmodule(ctx, root, "update", "--init", "--checkout", "--recursive", "--", name)
		case SyncSubmodule:
			return runSubmodule(ctx, root, "sync", "--recursive", "--", name)
		case CleanSubmodule:
			if !module.Initialized {
				return fmt.Errorf("Initialize the submodule before cleaning it.")
			}
			return cleanSubmodule(ctx, root, name)
		case RemoveSubmodule:
			if module.Initialized {
				dir := filepath.Join(root, filepath.FromSlash(name))
				if err := checkSubmoduleRemoval(ctx, dir); err != nil {
					return err
				}
			}
			_, err := run(ctx, root, "rm", "--", name)
			return err
		}
		return fmt.Errorf("Unknown submodule action.")
	}
	return fmt.Errorf("The submodule is no longer in the index. Refresh and try again.")
}

func cleanSubmodule(ctx context.Context, root, name string) error {
	// Check that the target is inside the parent and is itself a Git worktree.
	tree, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer tree.Close()
	local := filepath.FromSlash(name)
	target, err := tree.Stat(local)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, local)
	parentPath, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	targetPath, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if relative, err := filepath.Rel(parentPath, targetPath); err != nil || relative != local {
		return fmt.Errorf("The submodule path points to a different directory.")
	}
	worktree, err := Root(ctx, dir)
	if err != nil {
		return err
	}
	actual, err := os.Stat(worktree)
	if err != nil {
		return err
	}
	if !os.SameFile(target, actual) {
		return fmt.Errorf("The selected path is no longer a submodule checkout.")
	}

	gitDir, err := run(ctx, worktree, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	for _, state := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(strings.TrimSpace(gitDir), state)); err == nil {
			return fmt.Errorf("Finish or abort the Git operation in the submodule before cleaning it.")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	tracked, err := run(ctx, worktree, "status", "--porcelain", "-z", "--untracked-files=no", "--ignore-submodules=dirty")
	if err != nil {
		return err
	}
	if tracked != "" {
		if _, err := run(ctx, worktree, "restore", "--source=HEAD", "--staged", "--worktree", "--no-recurse-submodules", "--", "."); err != nil {
			return err
		}
	}
	if _, err := run(ctx, worktree, "clean", "-fd", "--", "."); err != nil {
		return fmt.Errorf("Tracked changes were discarded, but Git could not finish removing untracked files: %w", err)
	}
	return nil
}

func checkSubmoduleRemoval(ctx context.Context, dir string) error {
	status, err := run(ctx, dir, "status", "--porcelain", "-z", "--untracked-files=all", "--ignored", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("The submodule contains local changes, untracked files, or ignored files. Clean up its working tree first.")
	}
	nested, err := Submodules(ctx, dir)
	if err != nil {
		return err
	}
	for _, module := range nested {
		if module.Initialized {
			if err := checkSubmoduleRemoval(ctx, filepath.Join(dir, filepath.FromSlash(module.Path))); err != nil {
				return fmt.Errorf("%s: %w", module.Path, err)
			}
		}
	}
	return nil
}

func validSubmodulePath(name string) bool {
	if !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name ||
		name == "." || strings.ContainsAny(name, "\\:\t\r\n") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}

func runSubmodule(ctx context.Context, root string, args ...string) error {
	return runModuleConfig(ctx, root, "", args...)
}

func runModuleConfig(ctx context.Context, root, config string, args ...string) error {
	options := []string{"-c", "protocol.allow=never", "-c", "protocol.https.allow=always", "-c", "protocol.http.allow=always", "-c", "protocol.ssh.allow=always"}
	if config != "" {
		options = append(options, "-c", config)
	}
	options = append(options, "submodule")
	_, err := run(ctx, root, append(options, args...)...)
	return err
}
