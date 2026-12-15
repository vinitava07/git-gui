package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func sameRepository(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (c *client) addRepository(path string) {
	if path == "" {
		return
	}
	path = filepath.Clean(path)
	if !slices.ContainsFunc(c.repositories, func(saved string) bool { return sameRepository(saved, path) }) {
		c.repositories = append(c.repositories, path)
	}
}

func (c *client) rememberRepository(path string) {
	c.addRepository(path)
	c.lastRepo = path
	c.saveSettings()
}

func (c *client) removeRepository(path string) {
	c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, path) })
	if sameRepository(c.lastRepo, path) {
		c.lastRepo = ""
	}
	c.saveSettings()
}

func (c *client) replaceRepository(previous, path string) {
	if previous != "" && !sameRepository(previous, path) {
		c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, previous) })
	}
	c.rememberRepository(path)
}
