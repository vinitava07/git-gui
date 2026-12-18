package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type IndexLock struct {
	Path string
	dir  string
	info os.FileInfo
}

// Only consider a real Git index lock resolved from a known checkout.
// Never treat paths in stderr as filesystem instructions.
func FindIndexLock(ctx context.Context, root string, failure error) IndexLock {
	if failure == nil || root == "" {
		return IndexLock{}
	}
	message := strings.ToLower(filepath.ToSlash(failure.Error()))
	if !strings.Contains(message, "index.lock") {
		return IndexLock{}
	}
	find := func(dir string) IndexLock {
		out, err := run(ctx, dir, "rev-parse", "--absolute-git-dir")
		if err != nil {
			return IndexLock{}
		}
		path := filepath.Join(strings.TrimSpace(out), "index.lock")
		if !filepath.IsAbs(path) || !strings.Contains(message, strings.ToLower(filepath.ToSlash(path))) {
			return IndexLock{}
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return IndexLock{}
		}
		return IndexLock{path, dir, info}
	}
	if lock := find(root); lock.Path != "" {
		return lock
	}
	modules, _ := Submodules(ctx, root)
	for _, m := range modules {
		if m.Initialized && filepath.IsLocal(filepath.FromSlash(m.Path)) {
			if lock := find(filepath.Join(root, filepath.FromSlash(m.Path))); lock.Path != "" {
				return lock
			}
		}
	}
	return IndexLock{}
}

func (l IndexLock) Recover(ctx context.Context) error {
	if l.info == nil {
		return fmt.Errorf("Refresh the repository and retry the original operation.")
	}
	out, err := run(ctx, l.dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	if filepath.Join(strings.TrimSpace(out), "index.lock") != l.Path {
		return fmt.Errorf("Repository changed. Recovery canceled.")
	}
	running, err := gitRunning()
	if err != nil {
		return fmt.Errorf("Could not check running Git processes: %w", err)
	}
	if running {
		return fmt.Errorf("Git is still running. Wait for it to exit before recovering %s.", l.Path)
	}
	current, err := os.Lstat(l.Path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(l.info, current) || !current.Mode().IsRegular() || current.Size() != l.info.Size() || !current.ModTime().Equal(l.info.ModTime()) {
		return fmt.Errorf("The index lock changed. Recovery canceled.")
	}
	if time.Since(current.ModTime()) < 5*time.Minute {
		return fmt.Errorf("This lock is less than five minutes old. Allow Git to finish, then retry.")
	}
	backup := l.Path + ".ramo-" + time.Now().UTC().Format("20060102T150405.000000000") + ".bak"
	return os.Rename(l.Path, backup)
}
