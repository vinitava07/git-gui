package git

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type DiscardSnapshot struct {
	ModuleHead string
	module     *moduleDiscard
	info       os.FileInfo
	digest     [32]byte
	Err        error
}

type moduleDiscard struct {
	status Snapshot
	files  map[string]DiscardSnapshot
}

func CaptureModuleEdits(ctx context.Context, root, name string) DiscardSnapshot {
	dir, head, err := moduleCheckout(ctx, root, name)
	if err != nil {
		return DiscardSnapshot{Err: err}
	}
	s := ReadStatusAtRoot(ctx, dir)
	if s.Error != "" || s.Head != head || s.Operation != "" || s.Conflicts > 0 || len(s.Files) == 0 {
		return DiscardSnapshot{Err: fmt.Errorf("No direct edits available for cleanup. Review the submodule and any nested checkouts. %s", s.Error)}
	}
	d := &moduleDiscard{status: s, files: make(map[string]DiscardSnapshot)}
	for _, f := range s.Files {
		if ctx.Err() != nil {
			return DiscardSnapshot{Err: ctx.Err()}
		}
		if s.IsModule(f.Path) {
			return DiscardSnapshot{Err: fmt.Errorf("Review nested submodule changes before cleanup.")}
		}
		snap := CaptureDiscard(dir, f.Path)
		if snap.Err != nil {
			return snap
		}
		d.files[f.Path] = snap
	}
	return DiscardSnapshot{ModuleHead: head, module: d}
}

func (s DiscardSnapshot) DiscardModuleEdits(ctx context.Context, root, name string) error {
	fresh := CaptureModuleEdits(ctx, root, name)
	if fresh.Err != nil {
		return fresh.Err
	}
	a, b := s.module, fresh.module
	if a == nil || b == nil || s.ModuleHead != fresh.ModuleHead || a.status.Branch != b.status.Branch || !a.status.SameIndex(b.status) || len(a.files) != len(b.files) {
		return ErrStaleRepository
	}
	for path, original := range a.files {
		if current, ok := b.files[path]; !ok || !original.matches(current) {
			return fmt.Errorf("Submodule files changed. Review them before discarding.")
		}
	}
	return EditSubmodule(ctx, root, CleanSubmodule, name, "")
}

func CaptureDiscard(root, name string) DiscardSnapshot {
	var s DiscardSnapshot
	tree, err := os.OpenRoot(root)
	if err != nil {
		s.Err = err
		return s
	}
	defer tree.Close()
	path := filepath.FromSlash(name)
	s.info, s.Err = tree.Lstat(path)
	if s.Err != nil {
		if os.IsNotExist(s.Err) {
			s.Err = nil
		}
		return s
	}
	if s.info.Mode()&os.ModeSymlink != 0 {
		var target string
		target, s.Err = tree.Readlink(path)
		s.digest = sha256.Sum256([]byte(target))
		return s
	}
	if !s.info.Mode().IsRegular() {
		s.Err = fmt.Errorf("Only regular files and links can be discarded.")
		return s
	}
	f, err := tree.Open(path)
	if err != nil {
		s.Err = err
		return s
	}
	defer f.Close()
	hash := sha256.New()
	_, s.Err = io.Copy(hash, f)
	copy(s.digest[:], hash.Sum(nil))
	return s
}

func (s DiscardSnapshot) matches(other DiscardSnapshot) bool {
	if s.Err != nil || other.Err != nil || s.digest != other.digest {
		return false
	}
	if s.info == nil || other.info == nil {
		return s.info == other.info
	}
	return os.SameFile(s.info, other.info) && s.info.Mode() == other.info.Mode() && s.info.Size() == other.info.Size() && s.info.ModTime() == other.info.ModTime()
}
