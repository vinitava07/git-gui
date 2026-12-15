package main

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"image"
	"ramo/internal/git"
	"strings"
	"testing"
)

func TestExplorerSelection(t *testing.T) {
	files := []git.File{{Path: "a"}, {Path: "b"}, {Path: "c"}, {Path: "d"}, {Path: "e"}}
	var m marks
	check := func(i int, mods key.Modifiers, box bool, want string) {
		t.Helper()
		m.apply(files, i, mods, box)
		if got := strings.Join(m.paths(files), ""); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	check(0, 0, true, "a")
	check(2, 0, true, "ac")
	check(2, 0, true, "a")
	check(4, key.ModCtrl, false, "ae")
	check(0, key.ModCtrl, false, "e")
	check(2, key.ModCtrl|key.ModShift, false, "abce")
	check(3, 0, false, "d")
	check(1, key.ModShift, false, "bcd")
	check(4, key.ModShift, false, "de")
	check(0, key.ModShift, true, "abcd")
	m.retain(files[:2])
	if len(m.checked) != 2 || m.anchor != "" {
		t.Fatal(m)
	}
	check(0, 0, false, "a")
	check(4, key.ModShift, false, "abcde")
}

func TestRowClicks(t *testing.T) {
	var router input.Router
	var ops op.Ops
	c := client{theme: material.NewTheme(), items: make([]fileRow, 3)}
	c.state.Files = []git.File{{Path: "a"}, {Path: "b"}, {Path: "c"}}
	c.previews = make(chan preview, 8)
	c.state.Root = t.TempDir()
	defer c.stopPreview()
	frame := func() {
		ops.Reset()
		g := layout.Context{Ops: &ops, Source: router.Source(), Constraints: layout.Exact(image.Pt(300, 114))}
		c.update(g)
		layout.Flex{Axis: layout.Vertical}.Layout(g, layout.Rigid(func(g ctx) dim { return c.file(g, 0) }), layout.Rigid(func(g ctx) dim { return c.file(g, 1) }), layout.Rigid(func(g ctx) dim { return c.file(g, 2) }))
		router.Frame(&ops)
	}
	frame()
	click := func(x, y float32, mods key.Modifiers, want string) {
		t.Helper()
		p := pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(x, y), Modifiers: mods}
		router.Queue(p)
		p.Kind = pointer.Release
		p.Buttons = 0
		router.Queue(p)
		frame()
		if got := strings.Join(c.marks.paths(c.state.Files), ""); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	click(16, 19, 0, "a")
	if c.state.Selected != "a" {
		t.Fatal("Checkbox did not update preview")
	}
	click(90, 95, key.ModCtrl, "ac")
	click(16, 19, key.ModShift, "abc")
	click(90, 95, 0, "c")
}

func TestSelectionTools(t *testing.T) {
	for _, v := range []git.View{git.Changes, git.Staged} {
		c := client{view: v}
		c.state.Files = []git.File{{Path: "a"}, {Path: "b"}, {Path: "c"}}
		c.state.Selected = "b"
		c.marks.apply(c.state.Files, 1, 0, false)
		c.buttons[selectAll].Click()
		c.update(layout.Context{})
		if len(c.marks.paths(c.state.Files)) != 3 || c.busy {
			t.Fatal("select all failed")
		}
		c.buttons[selectAll].Click()
		c.update(layout.Context{})
		if len(c.marks.checked) != 0 || c.state.Selected != "b" || c.busy {
			t.Fatal("unselect all changed preview")
		}
	}
}
