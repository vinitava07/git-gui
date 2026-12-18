package git

import (
	"os"
	"path/filepath"
	"strings"
)

func gitRunning() (bool, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name[0] < '0' || name[0] > '9' {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", name, "comm"))
		if err == nil && strings.TrimSpace(string(comm)) == "git" {
			return true, nil
		}
	}
	return false, nil
}
