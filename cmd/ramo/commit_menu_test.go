package main

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	"ramo/internal/git"
)

func TestCherryPickContextTarget(t *testing.T) {
	c := client{theme: material.NewTheme(), colors: darkPalette, view: git.CommitGraphView}
	c.remote.Branch = "main"
	c.status = git.Snapshot{Root: "repo", Branch: "main"}
	entries := []git.Revision{{ID: "aaaa", Ref: "aaa"}, {ID: "bbbb", Ref: "bbb"}}
	c.revisions.populate(revisionData{entries: entries, selected: entries[0], graph: make([]git.GraphRow, 2)})
	var router input.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := layout.Context{Now: time.Now(), Source: router.Source(), Ops: &ops, Constraints: layout.Exact(image.Pt(400, 240))}
		c.updateRevisions(g, false)
		c.commitGraphList(g)
		c.drawCommitMenu(g)
		router.Frame(&ops)
	}
	frame()
	click := func(button pointer.Buttons, pos f32.Point) {
		p := pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: button, Position: pos}
		router.Queue(p)
		p.Kind = pointer.Release
		p.Buttons = 0
		router.Queue(p)
		frame()
	}
	click(pointer.ButtonSecondary, f32.Pt(60, 40))
	if c.revisions.menu.target != entries[1] {
		t.Fatal("wrong menu target", c.revisions.menu.target)
	}
	click(pointer.ButtonPrimary, f32.Pt(110, 84))
	if c.integration.pending.Target != entries[1].ID || c.integration.prompt == "" || c.busy {
		t.Fatal("expected confirmation for the right-clicked commit", c.integration.prompt)
	}
}
