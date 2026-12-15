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
	data      git.Snapshot
	branches  []git.Branch
	branchErr error
	action    int
	err       error
}
type selection struct {
	path string
	err  error
}
type client struct {
	light          bool
	colors         palette
	owner          uintptr
	win            app.Window
	theme          *material.Theme
	dir            string
	view           git.View
	buttons        [11]widget.Clickable
	browser        branchBrowser
	split          bool
	pairs          []diffPair
	numbers        []numbers
	added, removed int
	items          []fileRow
	marks          marks
	previews       chan preview
	generation     int
	lists          [2]widget.List
	message        widget.Editor
	state          git.Snapshot
	lines          []string
	notice         string
	busy           bool
	cancel         context.CancelFunc
	results        chan result
	picked         chan selection
}

const (
	changeTheme  = 10
	changeLayout = 7
	branches     = 8
	selectAll    = 9
	reload       = -1
	toggle       = 5
	commit       = 6
)

func (c *client) load(path string, action int) {
	if c.busy {
		return
	}
	c.stopPreview()
	c.browser.close()
	c.busy = true
	c.notice = ""
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	c.cancel = cancel
	paths := c.marks.paths(c.state.Files)
	s, v, dir, msg := c.state, c.view, c.dir, c.message.Text()
	go func() {
		defer cancel()
		var err error

		switch action {
		case toggle:
			err = git.Toggle(ctx, s, v, paths)
		case commit:
			err = git.Commit(ctx, s.Root, msg)
		}
		data := git.Read(ctx, dir, v, path)
		r := result{data: data, action: action, err: err}
		if data.Root != "" {
			r.branches, r.branchErr = git.Branches(ctx, data.Root)
		}
		c.results <- r
		c.win.Invalidate()
	}()
}
func (c *client) update(g layout.Context) {
	select {
	case r := <-c.results:
		c.busy = false
		c.browser.populate(r.branches, r.branchErr)
		if r.action == commit && r.err == nil {
			c.message.SetText("")
			c.notice = "Committed locally."
		}
		if r.data.Selected != c.state.Selected {
			c.lists[0].Position = layout.Position{}
		}
		c.state = r.data
		c.items = make([]fileRow, len(r.data.Files))
		c.marks.retain(r.data.Files)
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
		c.setLines(preview)
	case d := <-c.previews:
		if len(c.previews) > 0 {
			c.win.Invalidate()
		}
		if d.id == c.generation {
			c.setLines(d.text)
		}
	case p := <-c.picked:
		c.busy = false
		if p.err != nil {
			c.notice = p.err.Error()
		} else if p.path != "" {
			if c.dir != p.path {
				c.message.SetText("")
			}
			c.marks = marks{}
			c.browser.close()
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
		case changeTheme:
			c.toggleTheme()
		case selectAll:
			if len(c.marks.checked) == len(c.state.Files) {
				c.marks = marks{}
			} else {
				c.marks.selectAll(c.state.Files)
			}
		case branches:
			if c.browser.open {
				c.browser.close()
			} else {
				c.browser.open = true
			}
		case changeLayout:
			c.split = !c.split
			c.lists[1].Position = layout.Position{}
		case 0:
			c.notice = ""
			c.busy = true
			owner := c.owner
			go func() {
				path, err := choose(owner)
				if err == nil && path != "" {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					path, err = git.Root(ctx, path)
				}
				c.picked <- selection{path, err}
				c.win.Invalidate()
			}()
		case 1:
			c.load(c.state.Selected, reload)
		case 2, 3, 4:
			c.browser.close()
			if c.view != git.View(i-2) {
				c.marks = marks{}
			}
			c.view = git.View(i - 2)
			c.load("", reload)
		case toggle:
			if len(c.marks.checked) > 0 {
				c.load("", toggle)
			}
		case commit:
			if c.canCommit() {
				c.load(c.state.Selected, commit)
			}
		}
		return
	}
	c.updateMenu(g)
	for i := range c.items {
		item := &c.items[i]
		click, box := item.box.Update(g)
		if !box {
			var ok bool
			click, ok = item.row.Update(g)
			if !ok {
				continue
			}
		}
		c.marks.apply(c.state.Files, i, click.Modifiers, box)
		c.preview(c.state.Files[i].Path)
	}
}
func (c *client) canCommit() bool {
	return c.state.StagedCount > 0 && strings.TrimSpace(c.message.Text()) != ""
}
func main() {
	go func() {
		c := client{previews: make(chan preview, 2), theme: material.NewTheme(), results: make(chan result, 8), picked: make(chan selection, 1)}
		c.readTheme()
		c.theme.Face = "Segoe UI, Noto Sans, sans-serif"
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
			case app.ViewEvent:
				c.owner = windowHandle(e)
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
