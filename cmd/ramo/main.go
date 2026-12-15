package main

import (
	"context"
	"errors"
	"fmt"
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
	generation      int
	data            git.Snapshot
	commitMessage   string
	uncommitMessage string
	view            git.View
	uncommitted     bool
	branchStashed   bool
	branchSync      git.BranchSyncResult
	status          git.Snapshot
	remote          git.RemoteInfo
	revisions       revisionData
	modules         moduleData
	moduleEdit      moduleEdit
	branches        []git.Branch
	branchErr       error
	action          action
	branchEdit      branchEdit
	err             error
}
type selection struct {
	path     string
	previous string
	err      error
}
type client struct {
	light              bool
	lastRepo           string
	repositories       []string
	library            repositoryMenu
	fileMenu           fileMenu
	startupFallback    string
	colors             palette
	owner              uintptr
	win                app.Window
	theme              *material.Theme
	dir                string
	view               git.View
	buttons            [17]widget.Clickable
	remote             git.RemoteInfo
	publish            publishMenu
	revisions          revisionView
	modules            moduleView
	browser            branchBrowser
	split              bool
	pairs              []diffPair
	numbers            []numbers
	added, removed     int
	items              []fileRow
	marks              marks
	previews           chan preview
	generation         int
	lists              [2]widget.List
	message            widget.Editor
	changesSplit       paneSplit
	commitFormSplit    paneSplit
	revisionsSplit     paneSplit
	revisionDiffSplit  paneSplit
	state              git.Snapshot
	status             git.Snapshot
	tabCache           tabCache
	refresh            autoRefresh
	pullRequest        pullRequestBadge
	lines              []string
	notice             string
	dismissNotice      widget.Clickable
	busy               bool
	activity           string
	remoteReadyAt      time.Time
	remoteOutcome      operationOutcome
	cancel             context.CancelFunc
	operationCancel    context.CancelFunc
	moduleOperationErr error
	results            chan result
	picked             chan selection
}

type action int

const (
	changeTheme          action = 10
	fetchRemote                 = 11
	pushRemote                  = 13
	stashes                     = 14
	committed                   = 15
	submodules                  = 16
	uncommit                    = -9
	syncAfterSwitch             = -10
	syncAfterStashSwitch        = -11
	publishRemote               = -5
	stashApply                  = -6
	stashPop                    = -7
	stashDrop                   = -8
	pullRemote                  = 12
	changeLayout                = 7
	branches                    = 8
	selectAll                   = 9
	reload                      = -1
	stashFile                   = -2
	discardFile                 = -3
	openFile                    = -4
	toggle                      = 5
	commit                      = 6
)

func (c *client) load(path string, action action) {
	c.runAction(path, action, branchEdit{})
}

func (c *client) runAction(path string, action action, edit branchEdit) {
	c.runRepositoryAction(path, action, edit, moduleEdit{})
}

func (c *client) runRepositoryAction(path string, action action, edit branchEdit, module moduleEdit) {
	if c.busy {
		return
	}
	if c.refresh.cancel != nil {
		c.refresh.cancel()
	}
	c.fileMenu.open = false
	if edit.kind == "" {
		c.browser.close()
	}
	c.busy = true
	c.activity = actionActivity(action, c.view, edit.kind)
	if module.action != 0 {
		c.activity = module.progress()
		c.modules.err = nil
		c.moduleOperationErr = nil
	}
	c.notice = ""
	c.remoteOutcome = outcomeNeutral
	c.publish.open = false
	timeout := 30 * time.Second
	if isRemoteAction(action) || module.action == git.AddSubmodule ||
		module.action == git.UpdateSubmodule || module.action == git.UpdateAllSubmodules {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	c.operationCancel = cancel
	paths := c.marks.paths(c.state.Files)
	target := c.fileMenu.file
	revisions := c.revisions.data
	restoreStashIndex := c.revisions.restoreIndex.Value
	remoteName := c.publish.remote
	checkedOutBranch := c.remote.Branch
	s, v, dir, msg := c.state, c.view, c.dir, c.message.Text()
	generation := c.generation
	go func() {
		defer cancel()
		var err error
		var uncommitMessage string
		var branchStashed bool
		var branchSync git.BranchSyncResult

		switch {
		case module.action != 0:
			err = git.EditSubmodule(ctx, s.Root, module.action, module.path, module.remote)
		case edit.kind == "Switch":
			branchStashed, err = git.SwitchBranchWithChanges(ctx, s.Root, git.Branch{Name: edit.target, Remote: edit.remote}, edit.switchMode)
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
		case action == fetchRemote:
			err = git.Fetch(ctx, s.Root)
		case action == syncAfterSwitch || action == syncAfterStashSwitch:
			branchSync, err = git.SyncBranch(ctx, s.Root, checkedOutBranch)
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
		if isRemoteAction(action) || module.action != 0 {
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
		r := result{generation: generation, view: v, commitMessage: msg, uncommitted: action == uncommit && err == nil, uncommitMessage: uncommitMessage, branchStashed: branchStashed, branchSync: branchSync, status: status, data: tab.snapshot, revisions: tab.revisions, modules: tab.modules, moduleEdit: module, action: action, err: err, branchEdit: edit}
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
		if len(c.tabCache.results)+len(c.results)+len(c.previews)+len(c.picked)+len(c.refresh.results)+len(c.pullRequest.results) > 0 {
			c.win.Invalidate()
		}
	}()
	select {
	case r := <-c.results:
		c.busy = false
		c.operationCancel = nil
		navigated := c.generation != r.generation
		c.stopPreview()
		c.tabCache.clear()
		if r.action == reload || isRemoteAction(r.action) {
			c.pullRequest.refresh()
		}
		if isRemoteAction(r.action) {
			c.remoteReadyAt = g.Now.Add(time.Second)
			c.remoteOutcome = outcomeSuccess
			if r.err != nil {
				c.remoteOutcome = outcomeFailure
			}
		}
		if r.uncommitted {
			if !navigated {
				c.view = r.view
				c.lists[0].Position = layout.Position{}
				c.marks = marks{}
			}
			if strings.TrimSpace(c.message.Text()) == "" {
				c.message.SetText(r.uncommitMessage)
			}
			c.notice = "Commit undone. Review the staged files."
		}
		c.browser.populate(r.branches, r.branchErr)
		c.remote = r.remote

		if r.branchEdit.kind == "Switch" && r.err == nil {
			c.notice = "Branch switched."
			if r.branchStashed {
				c.notice = "Branch switched. Changes saved in Stashes."
			}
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
			case syncAfterSwitch, syncAfterStashSwitch:
				switch r.branchSync {
				case git.BranchPulled:
					c.notice = "Branch switched and pulled."
				case git.BranchUpstreamMissing:
					c.notice = "Branch switched. Its upstream is missing."
					c.remoteOutcome = outcomeNeutral
				default:
					c.notice = "Branch switched and fetched. No upstream configured."
				}
				if r.action == syncAfterStashSwitch {
					c.notice += " Changes saved in Stashes."
				}
			case pullRemote:
				c.notice = "Pull complete."
			case stashFile:
				c.notice = "File changes stashed."
			case discardFile:
				c.notice = "Working tree changes discarded."
			}
		}
		if r.action == commit && r.err == nil {
			if c.message.Text() == r.commitMessage {
				c.message.SetText("")
			}
			c.notice = "Committed locally."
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
		c.applyOperationTab(r, navigated)
		if r.branchEdit.kind == "Switch" && r.err == nil && len(r.remote.Remotes) > 0 {
			nextAction := action(syncAfterSwitch)
			if r.branchStashed {
				nextAction = syncAfterStashSwitch
			}
			c.load(c.state.Selected, nextAction)
			return
		}
		if r.moduleEdit.action != 0 {
			c.moduleOperationErr = r.err
			if c.view == git.SubmoduleView && !navigated {
				c.modules.finish(r.moduleEdit, r.err)
			}
			c.notice = r.moduleEdit.completed()
			if r.err != nil {
				c.notice = "Submodule operation failed."
			}
		} else if r.branchEdit.kind == "Switch" && (errors.Is(r.err, git.ErrBranchHasChanges) ||
			(r.err != nil && r.branchEdit.switchMode == git.MoveBranchChanges)) {
			c.browser.open = true
			c.browser.switchPrompt = branchSwitchPrompt{edit: r.branchEdit}
			if !errors.Is(r.err, git.ErrBranchHasChanges) {
				c.browser.switchPrompt.err = r.err
			}
		} else if errors.Is(r.err, git.ErrNothingStaged) {
			c.notice = r.err.Error()
		} else if r.err != nil && (r.branchEdit.kind == "" || r.branchEdit.kind == "Switch") {
			c.notice = "Git operation failed."
			switch r.action {
			case fetchRemote:
				c.notice = "Fetch failed."
			case syncAfterSwitch, syncAfterStashSwitch:
				c.notice = "Branch switched. Automatic sync failed."
				if r.action == syncAfterStashSwitch {
					c.notice += " Changes saved in Stashes."
				}
			case pullRemote:
				c.notice = "Pull failed."
			case pushRemote:
				c.notice = "Push failed."
			case publishRemote:
				c.notice = "Publish failed."
			}
			if !navigated && c.view == r.view {
				if revisionTab(c.view) {
					c.revisions.data.err = r.err.Error()
				} else if c.view == git.SubmoduleView {
					c.modules.err = r.err
				} else {
					c.setLines(r.err.Error())
				}
			}
		}
	case r := <-c.refresh.results:
		c.applyRefresh(r, g.Now)
	case r := <-c.pullRequest.results:
		c.applyPullRequest(r, g.Now)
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
		c.operationCancel = nil
		if p.err != nil {
			if c.view == git.SubmoduleView && !c.library.open {
				c.modules.err = p.err
			} else {
				c.library.report(p.previous, p.err)
			}
		} else if p.path != "" {
			delete(c.library.unavailable, p.previous)
			c.replaceRepository(p.previous, p.path)
			c.library.close()
			if c.dir != p.path {
				c.message.SetText("")
			}
			c.marks = marks{}
			c.moduleOperationErr = nil
			c.browser.close()
			c.dir = p.path
			c.view = git.Changes
			c.load("", reload)
		}
	default:
	}
	c.updatePullRequest(g)
	actionsBlocked := wasBusy || c.busy
	if actionsBlocked {
		// Discard clicks delivered before the disabled frame, including on completion.
		for i := range c.buttons {
			if busyToolbarAction(action(i)) {
				for c.buttons[i].Clicked(g) {
				}
			}
		}
	}
	for i := range c.buttons {
		if actionsBlocked && busyToolbarAction(action(i)) {
			continue
		}
		if !c.buttons[i].Clicked(g) {
			continue
		}
		if isRemoteAction(action(i)) && g.Now.Before(c.remoteReadyAt) {
			continue
		}
		switch action(i) {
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
		case submodules:
			c.switchTab(git.SubmoduleView)
		case stashes:
			if c.view != git.Stashes {
				c.switchTab(git.Stashes)
			}
		case fetchRemote, pullRemote:
			if c.state.Root != "" {
				c.load(c.state.Selected, action(i))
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
				c.browser.show()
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
	if (!actionsBlocked && (c.updatePublish(g) || c.updateRepositories(g))) ||
		c.updateMenu(g, actionsBlocked) || (!actionsBlocked && c.updateFileMenu(g)) ||
		c.updateRevisions(g, actionsBlocked) || (!actionsBlocked && c.updateSubmodules(g)) {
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
		if !actionsBlocked && !box && click.NumClicks == 2 && click.Modifiers == 0 && c.state.Root != "" {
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
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Ramo v" + appVersion())
		return
	}
	go func() {
		c := client{previews: make(chan preview, 2), theme: material.NewTheme(), results: make(chan result, 8), picked: make(chan selection, 1)}
		c.readSettings()
		c.theme.Face = "Segoe UI, Noto Sans, sans-serif"
		c.setStartupRepo(os.Args[1:])
		c.win.Option(app.Title("Ramo v"+appVersion()), app.Size(1120, 720), app.MinSize(900, 560))
		c.load("", reload)
		var ops op.Ops
		for {
			switch e := c.win.Event().(type) {
			case app.ViewEvent:
				c.owner = windowHandle(e)
				setWindowIcon(c.owner)
			case app.DestroyEvent:
				if c.operationCancel != nil {
					c.operationCancel()
				}
				if c.cancel != nil {
					c.cancel()
				}
				if c.refresh.cancel != nil {
					c.refresh.cancel()
				}
				if c.pullRequest.cancel != nil {
					c.pullRequest.cancel()
				}
				if e.Err != nil {
					os.Exit(1)
				}
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				c.update(gtx)
				c.scheduleRefresh(gtx)
				c.schedulePullRequest(gtx)
				c.draw(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()
	app.Main()
}
