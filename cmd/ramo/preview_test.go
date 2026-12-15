package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
)

func TestPreviewRowsFitViewport(t *testing.T) {
	c := client{theme: material.NewTheme(), lines: []string{"diff --git a/plan.txt b/plan.txt", "@@ -1 +1 @@", "-Saturday: park", "+Saturday: beach"}}
	c.lists[1].Axis = layout.Vertical
	var ops op.Ops
	g := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(620, 320))}
	c.diff(g)
	if p := c.lists[1].Position; p.Count != len(c.lines) || p.Length > 320 {
		t.Fatalf("Expected all four diff lines to fit in 320px, got %+v", p)
	}
}

func TestDiffSummary(t *testing.T) {
	c := client{}
	c.setLines("diff --git a/x b/x\nindex abc..def\n--- a/x\n+++ b/x\n@@ -7,2 +7,3 @@\n-old\n+new\n+extra\n same")
	if len(c.lines) != 5 || c.added != 2 || c.removed != 1 || c.numbers[4] != (numbers{8, 9}) {
		t.Fatal(c.lines, c.numbers)
	}
	c.setLines("No changes.")
	if len(c.numbers) != 0 || c.added+c.removed != 0 {
		t.Fatal("Stale line counts")
	}
}

func TestCompactDiffLayouts(t *testing.T) {
	c := client{theme: material.NewTheme(), dir: "ramo-test", items: make([]fileRow, 1)}
	c.state.Branch = "main"
	c.state.Selected = "plan.txt"

	c.lists[0].Axis = layout.Vertical
	c.lists[1].Axis = layout.Vertical
	c.setLines("diff --git a/x b/x\n@@ -1,2 +1,2 @@\n-old\n+new\n same")
	for _, split := range []bool{false, true} {
		c.split = split
		c.lists[1].Position = layout.Position{}
		var ops op.Ops
		c.draw(layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(900, 560))})
		want := 4
		if split {
			want = 3
		}
		if got := c.lists[1].Position.Count; got != want {
			t.Fatalf("split=%v got %d rows, want %d", split, got, want)
		}
	}
}

func TestThemePreference(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if len(settingsPath()) < len(dir) || settingsPath()[:len(dir)] != dir {
		t.Fatal("expected isolated configuration")
	}
	c := client{theme: material.NewTheme()}
	c.buttons[changeTheme].Click()
	c.update(layout.Context{})
	if !c.light {
		t.Fatal("theme button did not toggle")
	}
	var reopened client
	reopened.readSettings()
	if !reopened.light {
		t.Fatal("light theme not restored")
	}
	reopened.toggleTheme()
	c.readSettings()
	if c.light {
		t.Fatal("dark theme not restored")
	}
}
