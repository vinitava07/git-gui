package main

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"image"
	"ramo/internal/git"
	"testing"
	"time"
)

func TestBranchClick(t *testing.T) {
	c := client{theme: material.NewTheme()}
	c.state.Root = "test"
	c.state.Branch = "main"
	c.state.Selected = "sample"
	c.marks.selectAll([]git.File{{Path: "sample"}})
	c.browser.populate([]git.Branch{{Name: "main", Current: true}, {Name: "origin/main", Remote: true}}, nil)
	c.lines = []string{"diff"}
	c.lists[1].Axis = layout.Vertical
	var ops op.Ops
	var router input.Router
	now := time.Now()
	frame := func() {
		ops.Reset()
		g := layout.Context{Now: now, Source: router.Source(), Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))}
		c.update(g)
		c.draw(g)
		router.Frame(&ops)
	}
	move := func(x, y float32) {
		router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(x, y)})
		frame()
	}
	frame()
	click := func(x, y float32) {
		p := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)}
		router.Queue(p)
		p.Kind = pointer.Release
		p.Buttons = 0
		router.Queue(p)
		frame()
	}
	move(850, 85)
	if c.browser.open {
		t.Fatal("hover opened menu")
	}
	click(850, 85)
	if !c.browser.open || c.browser.list.Position.Count != 2 || c.lists[1].Position.Count != 1 {
		t.Fatal("expected both popup and diff", c.browser.open, c.browser.list.Position, c.lists[1].Position, c.browser.y)
	}
	move(780, float32(c.browser.y+45))
	now = now.Add(time.Second)
	frame()
	if !c.browser.open {
		t.Fatal("menu closed while hovering over list")
	}
	right := pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonSecondary, Position: f32.Pt(780, float32(c.browser.y+99))}
	router.Queue(right)
	right.Kind = pointer.Release
	right.Buttons = 0
	router.Queue(right)
	frame()
	if !c.browser.actions.open || c.browser.actions.target.Name != "main" || c.browser.actions.position != right.Position.Round() {
		t.Fatal(c.browser.actions)
	}
	click(795, float32(c.browser.y+145))
	if c.browser.form.kind != "Rename" || c.browser.form.target != "main" {
		t.Fatal("right-click menu did not open rename form")
	}
	c.browser.form.cancel.Click()
	frame()
	move(50, 420)
	now = now.Add(time.Second)
	frame()
	if !c.browser.open {
		t.Fatal("pointer movement dismissed menu")
	}
	click(850, 85)
	if c.browser.open {
		t.Fatal("second click did not close menu")
	}
	click(850, 85)
	if !c.browser.open {
		t.Fatal("menu did not reopen")
	}
	click(50, 420)
	if c.browser.open || !c.marks.checked["sample"] || c.state.Selected != "sample" {
		t.Fatal("menu did not close cleanly")
	}
}

func TestBranchManagementMenu(t *testing.T) {
	c := client{theme: material.NewTheme()}
	c.state.Root = "test"
	c.browser.open = true
	c.browser.populate([]git.Branch{{Name: "main", Current: true}, {Name: "topic"}, {Name: "origin/main", Remote: true}}, nil)
	g := layout.Context{}
	c.browser.create.Click()
	c.update(g)
	if c.browser.form.kind != "Create" || c.browser.form.ready() {
		t.Fatal("expected a blank creation form")
	}
	c.browser.form.cancel.Click()
	c.update(g)
	c.browser.actions.open = true
	c.browser.actions.target = c.browser.refs[0]
	c.browser.actions.remove.Click()
	c.update(g)
	if c.browser.form.kind != "" {
		t.Fatal("current branch offered for deletion")
	}
	c.browser.actions.target = c.browser.refs[1]
	c.browser.actions.rename.Click()
	c.update(g)
	if c.browser.form.kind != "Rename" || c.browser.form.name.Text() != "topic" || c.browser.form.ready() {
		t.Fatal("expected rename form prefilled with old name")
	}
	c.browser.form.cancel.Click()
	c.update(g)
	c.browser.actions.open = true
	c.browser.actions.remove.Click()
	c.update(g)
	if c.browser.form.kind != "Delete" || c.browser.form.target != "topic" || c.busy {
		t.Fatal("expected confirmation before deletion")
	}
}

func TestBranchSwitchOffersMoveAndStash(t *testing.T) {
	c := client{theme: material.NewTheme(), results: make(chan result, 1)}
	snapshot := git.Snapshot{Root: "repo"}
	c.state = snapshot
	c.results <- result{
		data:       snapshot,
		status:     snapshot,
		branchEdit: branchEdit{kind: "Switch", target: "topic"},
		err:        git.ErrBranchHasChanges,
	}
	g := layout.Context{}
	c.update(g)
	if !c.browser.open || c.browser.switchPrompt.edit.target != "topic" || c.busy {
		t.Fatal("the branch switch should wait for a choice")
	}
	c.browser.switchPrompt.cancel.Click()
	c.update(g)
	if c.browser.switchPrompt.edit.kind != "" || c.busy {
		t.Fatal("cancel should dismiss the prompt without starting Git")
	}
}
