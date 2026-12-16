package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Read the working copy so unstaged branch edits take effect immediately.
// Submodule section names can differ from checkout paths.
func moduleBranches(ctx context.Context, root string, modules []Submodule) error {
	if len(modules) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(root, ".gitmodules")); os.IsNotExist(err) {
		return nil
	}
	out, err := run(ctx, root, "config", "--no-includes", "--file", ".gitmodules", "-z", "--list")
	if err != nil {
		return err
	}
	if out != "" && !strings.HasSuffix(out, "\x00") {
		return fmt.Errorf("Incomplete .gitmodules configuration.")
	}
	paths := map[string]string{}
	branches := map[string]string{}
	for item := range strings.SplitSeq(out, "\x00") {
		key, value, _ := strings.Cut(item, "\n")
		key, ok := strings.CutPrefix(key, "submodule.")
		if !ok {
			continue
		}
		if id, ok := strings.CutSuffix(key, ".path"); ok {
			paths[value] = id
		}
		if id, ok := strings.CutSuffix(key, ".branch"); ok {
			branches[id] = value
		}
	}
	for i, m := range modules {
		if id, ok := paths[m.Path]; ok {
			modules[i].configName = id
			modules[i].Branch = branches[id]
		}
	}
	return nil
}

func setModuleBranch(ctx context.Context, root, name, branch string) error {
	if branch == "" {
		return runSubmodule(ctx, root, "set-branch", "--default", "--", name)
	}
	if branch != "." {
		if _, err := run(ctx, root, "check-ref-format", "refs/heads/"+branch); err != nil || strings.HasPrefix(branch, "-") {
			return fmt.Errorf("Enter a valid branch name without the remote prefix.")
		}
	}
	return runSubmodule(ctx, root, "set-branch", "--branch", branch, "--", name)
}

func updateModules(ctx context.Context, root string, modules []Submodule) error {
	var pinned []string
	for _, m := range modules {
		if m.Branch == "" {
			pinned = append(pinned, m.Path)
			continue
		}
		// Override stale local branch settings for this invocation only. Keep
		// nested checkouts pinned to the commits in the newly selected tree.
		key := "submodule." + m.configName + ".branch=" + m.Branch
		if strings.Contains(m.configName, "=") {
			return fmt.Errorf("Unsupported submodule name for %s.", m.Path)
		}
		if err := runModuleConfig(ctx, root, key, "update", "--init", "--remote", "--checkout", "--", m.Path); err != nil {
			return fmt.Errorf("Updating %s (%s): %w", m.Path, m.Branch, err)
		}
		dir := filepath.Join(root, filepath.FromSlash(m.Path))
		if _, err := os.Stat(filepath.Join(dir, ".gitmodules")); err == nil {
			if err := runSubmodule(ctx, dir, "update", "--init", "--checkout", "--recursive"); err != nil {
				return fmt.Errorf("Updating nested modules of %s: %w", m.Path, err)
			}
		}
	}
	if len(pinned) == 0 {
		return nil
	}
	return runSubmodule(ctx, root, append([]string{"update", "--init", "--checkout", "--recursive", "--"}, pinned...)...)
}
