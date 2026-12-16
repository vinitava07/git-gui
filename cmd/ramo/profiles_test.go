package main

import (
	"gioui.org/layout"
	"ramo/internal/git"
	"testing"
)

func TestFileSearchAndStatus(t *testing.T) {
	var c client
	c.state.Files = []git.File{{Path: "notes", Code: "??"}, {Path: "src/Test.go", Code: " M"}, {Path: "src/example.go", Code: "??"}}
	c.marks.selectAll(c.state.Files[:1])
	c.search.input.SetText("SRC\\")
	c.search.filters[2].Click()
	c.updateSearch(layout.Context{})
	if len(c.listedFiles()) != 1 || c.fileIndex(0) != 1 {
		t.Fatal(c.listedFiles())
	}
	c.toggleListed()
	if paths := c.marks.paths(c.listedFiles()); len(paths) != 1 || paths[0] != "src/Test.go" {
		t.Fatal(paths)
	}
	c.toggleListed()
	if !c.marks.checked["notes"] || c.checkedCount() != 0 {
		t.Fatal("hidden selection lost")
	}
}

func TestRepositoryProfiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	var c client
	c.state.Root = "first"
	p := &c.profiles
	p.show.Click()
	c.updateProfiles(layout.Context{})
	p.name.SetText("Work")
	p.email.SetText("work@example.org")
	p.save.Click()
	c.updateProfiles(layout.Context{})
	var reopened client
	reopened.readSettings()
	if reopened.profiles.current("first").Name != "Work" || reopened.profiles.current("second").Name != "" {
		t.Fatal("incorrect saved identity")
	}
}
