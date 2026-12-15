package main

import (
	"errors"
	"gioui.org/op"
	"gioui.org/widget/material"
	"image"
	"path/filepath"
	"testing"

	"gioui.org/layout"
)

func TestRepositoryList(t *testing.T) {
	config := t.TempDir()
	t.Setenv("AppData", config)
	t.Setenv("XDG_CONFIG_HOME", config)
	first := filepath.Join(config, "first")
	moved := filepath.Join(config, "moved")
	other := filepath.Join(config, "other")

	c := client{picked: make(chan selection, 1)}
	c.state.Root = other
	c.rememberRepository(first)
	c.rememberRepository(other)
	c.addRepository(first)
	c.library.show(c.repositories)
	c.picked <- selection{previous: first, err: errors.New("folder missing")}
	c.update(layout.Context{})
	if !c.library.unavailable[first] || c.state.Root != other || len(c.repositories) != 2 {
		t.Fatal("failed open changed the active repository or list")
	}

	c.replaceRepository(first, moved)
	var reopened client
	reopened.readSettings()
	if len(reopened.repositories) != 2 || reopened.lastRepo != moved || reopened.repositories[1] != moved {
		t.Fatal(reopened.repositories, reopened.lastRepo)
	}
	reopened.removeRepository(moved)
	c.repositories = nil
	c.readSettings()
	if len(c.repositories) != 1 || c.repositories[0] != other || c.lastRepo != "" {
		t.Fatal(c.repositories, c.lastRepo)
	}
}

func TestRepositoryMenuLayout(t *testing.T) {
	c := client{theme: material.NewTheme(), repositories: []string{"sample"}}
	c.buttons[0].Click()
	c.update(layout.Context{})
	if !c.library.open {
		t.Fatal("repository menu did not open")
	}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.draw(g)
	if c.library.list.Position.Count != 1 {
		t.Fatal("saved repository not visible")
	}
	c.library.clone.Click()
	c.update(layout.Context{})
	if !c.library.cloning {
		t.Fatal("clone form did not open")
	}
	ops.Reset()
	c.draw(g)
	c.library.cancel.Click()
	c.update(layout.Context{})
	if c.library.cloning || !c.library.open {
		t.Fatal("Back did not return to saved repositories")
	}
}
