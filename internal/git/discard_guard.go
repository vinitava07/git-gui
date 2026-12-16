package git

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type DiscardSnapshot struct {
	info   os.FileInfo
	digest [32]byte
	Err    error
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
