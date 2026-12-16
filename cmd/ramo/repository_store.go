package main

import (
	"path/filepath"
	"ramo/internal/git"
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
	c.profiles.selectProfile(path, git.Identity{})
	c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, path) })
	if sameRepository(c.lastRepo, path) {
		c.lastRepo = ""
	}
	c.saveSettings()
}

func (c *client) replaceRepository(previous, path string) {
	if previous != "" && !sameRepository(previous, path) {
		if id := c.profiles.current(previous); id.Name != "" {
			c.profiles.selectProfile(previous, git.Identity{})
			if c.profiles.current(path).Name == "" {
				c.profiles.selectProfile(path, id)
			}
		}
		c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, previous) })
	}
	c.rememberRepository(path)
}
