package main

import (
	"context"
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"os"
	"path/filepath"
	"ramo/internal/git"
	"strings"
	"time"
)

type result struct {
	data   git.Snapshot
	action int
	err    error
}
type selection struct {
	path string
	err  error
}
type client struct {
	win     app.Window
	theme   *material.Theme
	dir     string
	view    git.View
	buttons [7]widget.Clickable
	items   []widget.Clickable
	lists   [2]widget.List
	message widget.Editor
	state   git.Snapshot
	lines   []string
	notice  string
	busy    bool
	cancel  context.CancelFunc
	results chan result
	picked  chan selection
}

const (
	selectFile = -2
	reload     = -1
	toggle     = 5
	commit     = 6
)

func (c *client) load(path string, action int) {
	if c.busy {
		return
	}
	c.busy = true
	c.notice = ""
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancel = cancel
	s, v, dir, msg := c.state, c.view, c.dir, c.message.Text()
	go func() {
		defer cancel()
		var err error
		switch action {
		case toggle:
			err = git.Toggle(ctx, s, v)
		case commit:
			err = git.Commit(ctx, s.Root, msg)
		}
		c.results <- result{git.Read(ctx, dir, v, path), action, err}
		c.win.Invalidate()
	}()
}
func (c *client) update(g layout.Context) {
	select {
	case r := <-c.results:
		c.busy = false
		if r.action == commit && r.err == nil {
			c.message.SetText("")
			c.notice = "Committed locally."
		}
		if r.data.Selected != c.state.Selected && r.action != selectFile {
			c.lists[0].Position = layout.Position{}
		}
		c.state = r.data
		c.items = make([]widget.Clickable, len(r.data.Files))
		c.lists[0].Axis = layout.Vertical
		c.lists[1].Axis = layout.Vertical
		c.lists[1].Position = layout.Position{}
		preview := r.data.Preview
		if r.data.Error != "" {
			preview = r.data.Error
		}
		if r.err != nil {
			preview = r.err.Error()
			c.notice = "Git operation failed."
		}
		c.lines = strings.Split(strings.TrimSuffix(preview, "\n"), "\n")
	case p := <-c.picked:
		c.busy = false
		if p.err != nil {
			c.notice = p.err.Error()
		} else if p.path != "" {
			if c.dir != p.path {
				c.message.SetText("")
			}
			c.dir = p.path
			c.view = git.Changes
			c.load("", reload)
		}
	default:
	}
	if c.busy {
		return
	}
	for i := range c.buttons {
		if !c.buttons[i].Clicked(g) {
			continue
		}
		switch i {
		case 0:
			c.busy = true
			go func() { path, err := choose(); c.picked <- selection{path, err}; c.win.Invalidate() }()
		case 1:
			c.load(c.state.Selected, reload)
		case 2, 3, 4:
			c.view = git.View(i - 2)
			c.load("", reload)
		case toggle:
			if c.state.Selected != "" {
				c.load("", toggle)
			}
		case commit:
			if c.canCommit() {
				c.load(c.state.Selected, commit)
			}
		}
		return
	}
	for i := range c.items {
		if c.items[i].Clicked(g) {
			c.load(c.state.Files[i].Path, selectFile)
			return
		}
	}
}
func (c *client) canCommit() bool {
	return c.state.StagedCount > 0 && strings.TrimSpace(c.message.Text()) != ""
}
func main() {
	go func() {
		c := client{theme: material.NewTheme(), results: make(chan result, 8), picked: make(chan selection, 1)}
		c.dir, _ = os.Getwd()
		if len(os.Args) > 1 {
			c.dir, _ = filepath.Abs(os.Args[1])
		}
		c.win.Option(app.Title("Ramo | Git"), app.Size(1120, 720), app.MinSize(900, 560))
		c.message.SingleLine = true
		c.load("", reload)
		var ops op.Ops
		for {
			switch e := c.win.Event().(type) {
			case app.DestroyEvent:
				if c.cancel != nil {
					c.cancel()
				}
				if e.Err != nil {
					os.Exit(1)
				}
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				c.update(gtx)
				c.draw(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}
