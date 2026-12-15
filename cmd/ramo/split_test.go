package main

import (
	"gioui.org/layout"
	"gioui.org/widget/material"
	"ramo/internal/git"
	"testing"
)

func TestPairs(t *testing.T) {
	lines := []string{"diff --git a/x b/x", "--- a/x", "+++ b/x", "@@ -3,3 +5,5 @@", " same", "-old", "+new", "+extra", "+last", " end", "@@ -20,2 +27 @@", "-one", "-two", "+first"}
	rows := pairLines(lines)
	if len(rows) != 9 {
		t.Fatal(rows)
	}
	if rows[2].left.number != 4 || rows[2].right.number != 6 || rows[3].left.number != 0 || rows[3].right.text != "+extra" || rows[4].right.text != "+last" || rows[5].right.number != 9 {
		t.Fatal(rows)
	}
	if rows[7].left.number != 20 || rows[7].right.number != 27 || rows[8].right.number != 0 {
		t.Fatal(rows)
	}
}
func TestOneSidedDiff(t *testing.T) {
	added := pairLines([]string{"@@ -0,0 +1,3 @@", "+a", "+b", "+c", "\\ No newline at end of file"})
	if len(added) != 4 || added[3].right.text != "+c  [no newline]" || added[1].left.number != 0 {
		t.Fatal(added)
	}
	removed := pairLines([]string{"@@ -1,2 +0,0 @@", "-a", "-b"})
	if len(removed) != 3 || removed[2].left.number != 2 || removed[1].right.number != 0 {
		t.Fatal(removed)
	}
}
func TestLayoutSwitch(t *testing.T) {
	c := client{theme: material.NewTheme(), state: git.Snapshot{Selected: "a"}}
	c.marks.checked = map[string]bool{"a": true, "b": true}
	c.setLines("@@ -1 +1 @@\n-before\n+after")
	for _, want := range []bool{true, false} {
		c.buttons[changeLayout].Click()
		c.update(layout.Context{})
		if c.split != want || c.state.Selected != "a" || len(c.marks.checked) != 2 || len(c.lines) != 3 {
			t.Fatal("layout switch changed selection or diff")
		}
	}
}
