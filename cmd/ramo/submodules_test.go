package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestSubmoduleDestructiveActionsRequireConfirmation(t *testing.T) {
	c := client{theme: material.NewTheme(), view: git.SubmoduleView}
	c.state.Root = "repo"
	c.modules.populate(moduleData{entries: []git.Submodule{{Path: "libs/example", Initialized: true}}})
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
	c.draw(g)
	if c.modules.list.Position.Count != 1 {
		t.Fatal("submodule row should be visible at the minimum window size")
	}
	for _, action := range []git.SubmoduleAction{git.RemoveSubmodule, git.CleanSubmodule} {
		row := &c.modules.rows[0]
		if action == git.RemoveSubmodule {
			row.remove.Click()
		} else {
			row.clean.Click()
		}
		c.update(g)
		if c.modules.pending != (moduleEdit{action: action, path: "libs/example"}) || c.busy {
			t.Fatal("action should wait for confirmation")
		}
		ops.Reset()
		c.draw(g)
		c.modules.cancel.Click()
		c.update(g)
		if c.modules.pending.action != 0 || c.busy {
			t.Fatal("cancel should return to the list without starting Git")
		}
	}
}

func TestSubmodulesTabCanOpenWithoutRepository(t *testing.T) {
	var c client
	c.buttons[submodules].Click()
	c.update(layout.Context{})
	if c.view != git.SubmoduleView || c.busy {
		t.Fatal("the Submodules tab should open even without a repository")
	}
}
