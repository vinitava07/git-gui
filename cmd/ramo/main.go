package main

import (
	"context"
	"errors"
	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"os"

	"ramo/internal/git"
	"strings"
	"time"
)

type result struct {
	data            git.Snapshot
	uncommitMessage string
	view            git.View
	uncommitted     bool
	status          git.Snapshot
	remote          git.RemoteInfo
	revisions       revisionData
	branches        []git.Branch
	branchErr       error
	action          int
	branchEdit      branchEdit
	err             error
}
type selection struct {
	path     string
	previous string
	err      error
}
type client struct {
	light             bool
	lastRepo          string
	repositories      []string
	library           repositoryMenu
	fileMenu          fileMenu
	startupFallback   string
	colors            palette
	owner             uintptr
	win               app.Window
	theme             *material.Theme
	dir               string
	view              git.View
	buttons           [16]widget.Clickable
	remote            git.RemoteInfo
	publish           publishMenu
	revisions         revisionView
	browser           branchBrowser
	split             bool
	pairs             []diffPair
	numbers           []numbers
	added, removed    int
	items             []fileRow
	marks             marks
	previews          chan preview
	generation        int
	lists             [2]widget.List
	message           widget.Editor
	changesSplit      paneSplit
	commitFormSplit   paneSplit
	revisionsSplit    paneSplit
	revisionDiffSplit paneSplit
	state             git.Snapshot
	status            git.Snapshot
	tabCache          tabCache
	lines             []string
	notice            string
	dismissNotice     widget.Clickable
	busy              bool
	activity          string
	remoteReadyAt     time.Time
	remoteOutcome     operationOutcome
	cancel            context.CancelFunc
	results           chan result
	picked            chan selection
}

const (
	changeTheme      = 10
	fetchRemote      = 11
	pushRemote       = 13
	stashes          = 14
	committed        = 15
	uncommit         = -9
	fetchAfterSwitch = -10
	publishRemote    = -5
	stashApply       = -6
	stashPop         = -7
	stashDrop        = -8
	pullRemote       = 12
	changeLayout     = 7
	branches         = 8
	selectAll        = 9
	reload           = -1
	stashFile        = -2
	discardFile      = -3
	openFile         = -4
	toggle           = 5
	commit           = 6
)

func (c *client) load(path string, action int) {
	c.runAction(path, action, branchEdit{})
}

func (c *client) runAction(path string, action int, edit branchEdit) {
	if c.busy {
		return
	}
	c.stopPreview()
	c.tabCache.clear()
	c.fileMenu.open = false
	if edit.kind == "" {
		c.browser.close()
	}
	c.busy = true
	c.activity = actionActivity(action, c.view, edit.kind)
	c.notice = ""
	c.remoteOutcome = outcomeNeutral
	c.publish.open = false
	timeout := 30 * time.Second
	if isRemoteAction(action) {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	c.cancel = cancel
	paths := c.marks.paths(c.state.Files)
	target := c.fileMenu.file
	revisions := c.revisions.data
	restoreStashIndex := c.revisions.restoreIndex.Value
	remoteName := c.publish.remote
	s, v, dir, msg := c.state, c.view, c.dir, c.message.Text()
	go func() {
		defer cancel()
		var err error
		var uncommitMessage string

		switch {
		case edit.kind != "":
			err = edit.run(ctx, s.Root)
		case action == uncommit:
			uncommitMessage, err = git.Uncommit(ctx, s.Root, revisions.selected.ID)
			if err == nil {
				v = git.Staged
			}
		case action == stashFile:
			err = git.StashFile(ctx, s.Root, target.Path)
		case action == discardFile:
			err = git.DiscardFile(ctx, s.Root, target)
		case action == openFile:
			err = openWorkingFile(s.Root, path)
		case action == fetchRemote || action == fetchAfterSwitch:
			err = git.Fetch(ctx, s.Root)
		case action == pullRemote:
			err = git.Pull(ctx, s.Root)
		case action == pushRemote:
			err = git.Push(ctx, s.Root)
		case action == publishRemote:
			err = git.Publish(ctx, s.Root, remoteName)
		case action == stashApply || action == stashPop || action == stashDrop:
			err = git.UseStash(ctx, s.Root, stashVerb(action), revisions.selected, restoreStashIndex)
		case action == toggle:
			err = git.Toggle(ctx, s, v, paths)
		case action == commit:
			err = git.Commit(ctx, s.Root, msg)
		}
		if isRemoteAction(action) {
			if ctx.Err() != nil {
				if err == nil {
					err = ctx.Err()
				}
				// Refresh with a fresh deadline after a remote operation times out.
				var cancelReload context.CancelFunc
				ctx, cancelReload = context.WithTimeout(context.Background(), 30*time.Second)
				defer cancelReload()
			}
		}
		status := git.ReadStatus(ctx, dir)
		tab := readTab(ctx, status, v, path, revisions.selected, revisions.file)
		r := result{view: v, uncommitted: action == uncommit && err == nil, uncommitMessage: uncommitMessage, status: status, data: tab.snapshot, revisions: tab.revisions, action: action, err: err, branchEdit: edit}
		if status.Root != "" {
			r.branches, r.branchErr = git.Branches(ctx, status.Root)
			r.remote = git.RemoteStatus(ctx, status.Root)
		}
		c.results <- r
		c.win.Invalidate()
	}()
}
func (c *client) update(g layout.Context) {
	wasBusy := c.busy
	if c.dismissNotice.Clicked(g) && !c.busy {
		c.notice = ""
		c.remoteOutcome = outcomeNeutral
	}
	defer func() {
		if len(c.tabCache.results)+len(c.results)+len(c.previews)+len(c.picked) > 0 {
			c.win.Invalidate()
		}
	}()
	select {
	case r := <-c.results:
		c.busy = false
		if isRemoteAction(r.action) {
			c.remoteReadyAt = g.Now.Add(time.Second)
			c.remoteOutcome = outcomeSuccess
			if r.err != nil {
				c.remoteOutcome = outcomeFailure
			}
		}
		if r.uncommitted {
			c.view = r.view
			c.lists[0].Position = layout.Position{}
			c.marks = marks{}
			if strings.TrimSpace(c.message.Text()) == "" {
				c.message.SetText(r.uncommitMessage)
			}
			c.notice = "Commit undone. Review the staged files."
		}
		c.browser.populate(r.branches, r.branchErr)
		c.remote = r.remote

		if r.branchEdit.kind == "Switch" && r.err == nil {
			c.notice = "Branch switched."
		}
		if r.branchEdit.kind != "" && r.branchEdit.kind != "Switch" {
			if r.err == nil {
				c.browser.form.reset()
				c.notice = "Branch updated."
			} else {
				c.browser.form.err = r.err.Error()
			}
		}
		if r.err == nil {
			switch r.action {
			case pushRemote, publishRemote:
				c.notice = "Push complete."
			case stashApply, stashPop, stashDrop:
				c.notice = "Stash updated."
				if r.action == stashApply {
					c.notice = "Stash applied. Review Changes."
				}
				if r.action == stashPop {
					c.notice = "Stash popped. Review Changes."
				}
				if r.action == stashDrop {
					c.notice = "Stash dropped."
				}
			case fetchRemote:
				c.notice = "Fetch complete."
			case fetchAfterSwitch:
				c.notice = "Branch switched and fetch complete."
			case pullRemote:
				c.notice = "Pull complete."
			case stashFile:
				c.notice = "File changes stashed."
			case discardFile:
				c.notice = "Working tree changes discarded."
			}
		}
		if r.action == commit && r.err == nil {
			c.message.SetText("")
			c.notice = "Committed locally."
		}
		if r.data.Selected != c.state.Selected {
			c.lists[0].Position = layout.Position{}
		}
		if c.startupFallback != "" {
			fallback := c.startupFallback
			c.startupFallback = ""
			if r.data.Root == "" && c.dir != fallback {
				c.dir = fallback
				c.load("", reload)
				return
			}
		}
		if r.data.Root != "" && r.data.Root != c.state.Root {
			c.rememberRepository(r.data.Root)
		}
		c.status = r.status
		tab := tabData{snapshot: r.data, revisions: r.revisions}
		c.tabCache.entries[c.view] = &tab
		c.applyTab(tab)
		if r.branchEdit.kind == "Switch" && r.err == nil && len(r.remote.Remotes) > 0 {
			c.load(c.state.Selected, fetchAfterSwitch)
			return
		}
		if errors.Is(r.err, git.ErrNothingStaged) {
			c.notice = r.err.Error()
		} else if r.err != nil && (r.branchEdit.kind == "" || r.branchEdit.kind == "Switch") {
			c.notice = "Git operation failed."
			switch r.action {
			case fetchRemote:
				c.notice = "Fetch failed."
			case fetchAfterSwitch:
				c.notice = "Branch switched. Automatic fetch failed."
			case pullRemote:
				c.notice = "Pull failed."
			case pushRemote:
				c.notice = "Push failed."
			case publishRemote:
				c.notice = "Publish failed."
			}
			if revisionTab(c.view) {
				c.revisions.data.err = r.err.Error()
			} else {
				c.setLines(r.err.Error())
			}
		}
	case t := <-c.tabCache.results:
		if t.generation == c.generation {
			c.tabCache.entries[c.view] = &t.data
			c.applyTab(t.data)
		}
	case d := <-c.previews:
		if len(c.previews) > 0 {
			c.win.Invalidate()
		}
		if d.id == c.generation {
			c.state.Preview = d.text
			tab := tabData{snapshot: c.state}
			c.tabCache.entries[c.view] = &tab
			c.setLines(d.text)
		}
	case p := <-c.picked:
		c.busy = false
		if p.err != nil {
			c.library.report(p.previous, p.err)
		} else if p.path != "" {
			delete(c.library.unavailable, p.previous)
			c.replaceRepository(p.previous, p.path)
			c.library.close()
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
	if wasBusy || c.busy {
		// Discard clicks delivered before the disabled frame, including on completion.
		for i := range c.buttons {
			for c.buttons[i].Clicked(g) {
			}
		}
		return
	}
	for i := range c.buttons {
		if !c.buttons[i].Clicked(g) {
			continue
		}
		if isRemoteAction(i) && g.Now.Before(c.remoteReadyAt) {
			continue
		}
		switch i {
		case pushRemote:
			c.browser.close()
			c.library.close()
			c.fileMenu.open = false
			if c.remote.Branch != "" && len(c.remote.Remotes) > 0 {
				if c.remote.Upstream != "" {
					c.load(c.state.Selected, pushRemote)
				} else {
					c.publish.show(c.remote.Remotes)
				}
			}
		case committed:
			c.switchTab(git.Committed)
		case stashes:
			if c.view != git.Stashes {
				c.switchTab(git.Stashes)
			}
		case fetchRemote, pullRemote:
			if c.state.Root != "" {
				c.load(c.state.Selected, i)
			}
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
			c.saveSettings()
			c.lists[1].Position = layout.Position{}
		case 0:
			c.browser.close()
			if c.library.open {
				c.library.close()
			} else {
				c.library.show(c.repositories)
			}
		case 1:
			c.load(c.state.Selected, reload)
		case 4:
			if c.view != git.History {
				c.switchTab(git.History)
			}
		case 2, 3:
			c.switchTab(git.View(i - 2))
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
	if c.updatePublish(g) || c.updateRepositories(g) || c.updateMenu(g) || c.updateFileMenu(g) || c.updateRevisions(g) {
		return
	}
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
		if !box && click.NumClicks == 2 && click.Modifiers == 0 && c.state.Root != "" {
			c.load(c.state.Files[i].Path, openFile)
			return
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
		c.readSettings()
		c.theme.Face = "Segoe UI, Noto Sans, sans-serif"
		c.setStartupRepo(os.Args[1:])
		c.win.Option(app.Title("Ramo | Git"), app.Size(1120, 720), app.MinSize(900, 560))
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
