package main

import (
	"cmp"
	"path/filepath"
	"ramo/internal/git"
	"runtime"
	"slices"
	"strings"
	"time"
)

type repositorySort string

const (
	repoSortManual repositorySort = "manual"
	repoSortRecent repositorySort = "recent"
	repoSortAdded  repositorySort = "added"
	repoSortName   repositorySort = "name"
)

type repositoryMeta struct {
	AddedOrder int   `json:"added_order,omitempty"`
	LastOpened int64 `json:"last_opened,omitempty"`
}

func normalizeRepositorySort(mode repositorySort) repositorySort {
	switch mode {
	case repoSortManual, repoSortRecent, repoSortAdded, repoSortName:
		return mode
	default:
		return repoSortManual
	}
}

func sameRepository(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (c *client) ensureRepoMeta() {
	if c.repoMeta == nil {
		c.repoMeta = make(map[string]repositoryMeta)
	}
}

func (c *client) repositoryMetaFor(path string) (string, repositoryMeta, bool) {
	for key, meta := range c.repoMeta {
		if sameRepository(key, path) {
			return key, meta, true
		}
	}
	return "", repositoryMeta{}, false
}

func (c *client) nextAddedOrder() int {
	highest := 0
	for _, meta := range c.repoMeta {
		if meta.AddedOrder > highest {
			highest = meta.AddedOrder
		}
	}
	return highest + 1
}

func (c *client) nextOpenedTick() int64 {
	highest := time.Now().UnixNano()
	for _, meta := range c.repoMeta {
		if meta.LastOpened >= highest {
			highest = meta.LastOpened + 1
		}
	}
	return highest
}

func (c *client) addRepository(path string) {
	if path == "" {
		return
	}
	path = filepath.Clean(path)
	if !slices.ContainsFunc(c.repositories, func(saved string) bool { return sameRepository(saved, path) }) {
		c.repositories = append(c.repositories, path)
	}
	c.ensureRepoMeta()
	key, meta, ok := c.repositoryMetaFor(path)
	if !ok {
		key = path
	}
	if meta.AddedOrder <= 0 {
		meta.AddedOrder = c.nextAddedOrder()
	}
	c.repoMeta[key] = meta
}

func (c *client) rememberRepository(path string) {
	if path == "" {
		return
	}
	path = filepath.Clean(path)
	c.addRepository(path)
	key, meta, ok := c.repositoryMetaFor(path)
	if !ok {
		key = path
	}
	meta.LastOpened = c.nextOpenedTick()
	c.repoMeta[key] = meta
	c.lastRepo = path
	c.saveSettings()
}

func (c *client) removeRepository(path string) {
	c.profiles.selectProfile(path, git.Identity{})
	c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, path) })
	if key, _, ok := c.repositoryMetaFor(path); ok {
		delete(c.repoMeta, key)
	}
	if sameRepository(c.lastRepo, path) {
		c.lastRepo = ""
	}
	c.saveSettings()
}

func (c *client) replaceRepository(previous, path string) {
	var preserved repositoryMeta
	if previous != "" && !sameRepository(previous, path) {
		if id := c.profiles.current(previous); id.Name != "" {
			c.profiles.selectProfile(previous, git.Identity{})
			if c.profiles.current(path).Name == "" {
				c.profiles.selectProfile(path, id)
			}
		}
		if key, meta, ok := c.repositoryMetaFor(previous); ok {
			preserved = meta
			delete(c.repoMeta, key)
		}
		c.repositories = slices.DeleteFunc(c.repositories, func(saved string) bool { return sameRepository(saved, previous) })
	}
	existed := slices.ContainsFunc(c.repositories, func(saved string) bool { return sameRepository(saved, filepath.Clean(path)) })
	c.rememberRepository(path)
	if !existed && preserved.AddedOrder > 0 {
		if key, meta, ok := c.repositoryMetaFor(path); ok {
			meta.AddedOrder = preserved.AddedOrder
			c.repoMeta[key] = meta
			c.saveSettings()
		}
	}
}

func (c *client) repositorySortMode() repositorySort {
	return normalizeRepositorySort(c.repoSort)
}

func (c *client) displayedRepositories() []string {
	list := slices.Clone(c.repositories)
	mode := c.repositorySortMode()
	if len(list) < 2 || mode == repoSortManual {
		return list
	}
	manualIndex := make(map[string]int, len(list))
	for i, path := range list {
		manualIndex[path] = i
	}
	metaOf := func(path string) repositoryMeta {
		_, meta, _ := c.repositoryMetaFor(path)
		return meta
	}
	slices.SortStableFunc(list, func(a, b string) int {
		var order int
		switch mode {
		case repoSortName:
			order = cmp.Compare(strings.ToLower(filepath.Base(a)), strings.ToLower(filepath.Base(b)))
			if order == 0 {
				order = cmp.Compare(strings.ToLower(a), strings.ToLower(b))
			}
			if c.repoDesc {
				order = -order
			}
		case repoSortAdded:
			ma, mb := metaOf(a), metaOf(b)
			order = cmp.Compare(ma.AddedOrder, mb.AddedOrder)
			if order == 0 {
				order = cmp.Compare(manualIndex[a], manualIndex[b])
			}
			if c.repoDesc {
				order = -order
			}
		case repoSortRecent:
			ma, mb := metaOf(a), metaOf(b)
			// Default is most recently opened first.
			order = cmp.Compare(mb.LastOpened, ma.LastOpened)
			if order == 0 {
				order = cmp.Compare(mb.AddedOrder, ma.AddedOrder)
			}
			if order == 0 {
				order = cmp.Compare(strings.ToLower(filepath.Base(a)), strings.ToLower(filepath.Base(b)))
			}
			if c.repoDesc {
				order = -order
			}
		}
		return order
	})
	return list
}

func (c *client) setRepositorySort(mode repositorySort) {
	mode = normalizeRepositorySort(mode)
	if mode == repoSortManual {
		c.repoSort = repoSortManual
		c.repoDesc = false
	} else if c.repositorySortMode() == mode {
		c.repoDesc = !c.repoDesc
	} else {
		c.repoSort = mode
		c.repoDesc = false
	}
	c.saveSettings()
	if c.library.open {
		c.library.sync(c.displayedRepositories())
	}
}

func (c *client) moveRepository(from, to int) {
	ordered := c.displayedRepositories()
	if from == to || from < 0 || to < 0 || from >= len(ordered) || to >= len(ordered) {
		return
	}
	moved := ordered[from]
	ordered = slices.Delete(ordered, from, from+1)
	ordered = slices.Insert(ordered, to, moved)
	c.repositories = ordered
	c.repoSort = repoSortManual
	c.repoDesc = false
	c.saveSettings()
	if c.library.open {
		c.library.sync(c.displayedRepositories())
	}
}
