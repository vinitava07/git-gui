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
	"time"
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
	check(3, 0, false, "abce")
	check(1, key.ModShift, false, "ab")
	check(3, 0, true, "abd")
	check(1, key.ModShift, false, "bcd")
	check(4, key.ModShift, false, "de")
	check(0, key.ModShift, true, "abcd")
	m.retain(files[:2])
	if len(m.checked) != 2 || m.anchor != "" {
		t.Fatal(m)
	}
	check(0, 0, false, "ab")
	check(4, key.ModShift, false, "abcde")
}

func TestRowClicks(t *testing.T) {
	var router input.Router
	var ops op.Ops
	c := client{theme: material.NewTheme(), items: make([]fileRow, 3)}
	c.state.Files = []git.File{{Path: "a", Code: " M"}, {Path: "b", Code: " M"}, {Path: "c", Code: " M"}}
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
	var clickTime time.Duration
	click := func(x, y float32, mods key.Modifiers, want string) {
		t.Helper()
		clickTime += time.Second
		p := pointer.Event{Time: clickTime, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(x, y), Modifiers: mods}
		router.Queue(p)
		p.Kind = pointer.Release
		p.Buttons = 0
		router.Queue(p)
		frame()
		if got := strings.Join(c.marks.paths(c.state.Files), ""); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	click(90, 57, 0, "")
	click(16, 19, 0, "a")
	if c.state.Selected != "a" {
		t.Fatal("Checkbox did not update preview")
	}
	click(90, 95, key.ModCtrl, "ac")
	click(90, 57, 0, "ac")
	if c.state.Selected != "b" {
		t.Fatal("row click did not update preview")
	}
	click(16, 19, key.ModShift, "abc")
	click(90, 95, 0, "abc")
	right := pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonSecondary, Source: pointer.Mouse, Position: f32.Pt(90, 57)}
	router.Queue(right)
	right.Kind = pointer.Release
	right.Buttons = 0
	router.Queue(right)
	frame()
	if !c.fileMenu.open || c.fileMenu.file.Path != "b" || c.state.Selected != "c" {
		t.Fatal("right click did not target the clicked file")
	}
	c.fileMenu.discard.Click()
	frame()
	if !c.fileMenu.confirm || c.busy {
		t.Fatal("discard did not request confirmation")
	}
	c.fileMenu.cancel.Click()
	frame()
	if c.fileMenu.open {
		t.Fatal("discard menu did not close")
	}
	c.results = make(chan result, 1)
	for i := range 2 {
		p := pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Source: pointer.Mouse, Position: f32.Pt(90, 95), Time: clickTime + time.Second + time.Duration(i)*100*time.Millisecond}
		router.Queue(p)
		p.Kind = pointer.Release
		p.Buttons = 0
		router.Queue(p)
		frame()
	}
	select {
	case r := <-c.results:
		if r.action != openFile || r.err == nil {
			t.Fatal("double-click did not attempt to open the missing file")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no file-open result")
	}
}

func TestSelectionTools(t *testing.T) {
	for _, v := range []git.View{git.Changes, git.Staged} {
		c := client{view: v}
		c.state.Files = []git.File{{Path: "a"}, {Path: "b"}, {Path: "c"}}
		c.state.Selected = "b"
		c.marks.apply(c.state.Files, 1, 0, true)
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

func TestFilesDefaultSelectedAndPreservedAcrossNavigation(t *testing.T) {
	status := git.Snapshot{
		Root:         "repo",
		Branch:       "main",
		ChangedCount: 2,
		StagedCount:  1,
		Files: []git.File{
			{Path: "a.go", Code: " M"},
			{Path: "b.go", Code: "??"},
			{Path: "staged.go", Code: "M "},
		},
	}
	c := client{view: git.Changes, results: make(chan result, 1)}
	c.results <- result{
		action: reload,
		view:   git.Changes,
		status: status,
		data:   status.ForView(git.Changes, ""),
	}
	c.update(layout.Context{})
	if got := strings.Join(c.marks.paths(c.state.Files), ","); got != "a.go,b.go" {
		t.Fatalf("expected all changed files selected by default, got %q", got)
	}

	// Uncheck all files explicitly, switch tabs, and return: explicit empty selection must be preserved.
	c.buttons[selectAll].Click()
	c.update(layout.Context{})
	if len(c.marks.checked) != 0 {
		t.Fatalf("expected 0 checked after toggle, got %v", c.marks.checked)
	}
	c.switchTab(git.Staged)
	if got := strings.Join(c.marks.paths(c.state.Files), ","); got != "staged.go" {
		t.Fatalf("expected staged files selected by default on first visit, got %q", got)
	}
	c.switchTab(git.Changes)
	if len(c.marks.checked) != 0 {
		t.Fatalf("explicitly cleared selection was overwritten after switching tabs: %v", c.marks.checked)
	}

	// When Changes becomes empty and later receives new edits via refresh, new files start selected by default.
	clean := git.Snapshot{Root: "repo", Branch: "main"}
	c.applyRefresh(autoRefreshResult{generation: c.generation, status: clean, files: clean.ForView(git.Changes, "")}, time.Now())
	if c.marks.checked != nil {
		t.Fatalf("expected marks to reset when file list becomes empty, got %v", c.marks.checked)
	}
	edited := git.Snapshot{Root: "repo", Branch: "main", ChangedCount: 1, Files: []git.File{{Path: "fresh.go", Code: " M"}}}
	c.applyRefresh(autoRefreshResult{generation: c.generation, status: edited, files: edited.ForView(git.Changes, "")}, time.Now())
	if !c.marks.checked["fresh.go"] {
		t.Fatalf("expected newly appearing files after clean state to be selected by default, got %v", c.marks.checked)
	}
}
