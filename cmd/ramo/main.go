package main

import (
	"context"
	"fmt"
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
	taskID          int
	repoRoot        string
	lock            git.IndexLock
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
	cloned   bool
	err      error
}
type client struct {
	actionCache                                                    map[actionsCacheKey]actionsCacheEntry
	actions                                                        actionsPanel
	profiles                                                       profileManager
	search                                                         fileSearch
	integration                                                    integrationUI
	light                                                          bool
	lastRepo                                                       string
	repositories                                                   []string
	repoSort                                                       repositorySort
	repoDesc                                                       bool
	repoMeta                                                       map[string]repositoryMeta
	library                                                        repositoryMenu
	fileMenu                                                       fileMenu
	startupFallback                                                string
	colors                                                         palette
	owner                                                          uintptr
	win                                                            app.Window
	theme                                                          *material.Theme
	dir                                                            string
	view                                                           git.View
	buttons                                                        [18]widget.Clickable
	remote                                                         git.RemoteInfo
	publish                                                        publishMenu
	revisions                                                      revisionView
	modules                                                        moduleView
	browser                                                        branchBrowser
	split                                                          bool
	pairs                                                          []diffPair
	numbers                                                        []numbers
	added, removed                                                 int
	items                                                          []fileRow
	marks                                                          marks
	previews                                                       chan preview
	generation                                                     int
	lists                                                          [2]widget.List
	message                                                        widget.Editor
	changesSplit                                                   paneSplit
	commitFormSplit                                                paneSplit
	revisionsSplit                                                 paneSplit
	revisionDiffSplit                                              paneSplit
	state                                                          git.Snapshot
	status                                                         git.Snapshot
	tabCache                                                       tabCache
	reviewPositions                                                [git.CommitGraphView + 1]reviewPosition
	refresh                                                        autoRefresh
	pullRequest                                                    pullRequestBadge
	lines                                                          []string
	notice                                                         string
	dismissNotice                                                  widget.Clickable
	detailsButton, copyError, recoverLock, confirmLock, cancelLock widget.Clickable
	errorEditor                                                    widget.Editor
	lock                                                           git.IndexLock
	lockPrompt                                                     bool
	errorDetail                                                    string
	showErrorDetail                                                bool
	busy                                                           bool
	activity                                                       string
	tasks                                                          map[string]*repoTask
	nextTaskID                                                     int
	cloneTask                                                      *repoTask
	picking                                                        bool
	remoteReadyAt                                                  time.Time
	lastFetch                                                      time.Time
	windowFocused                                                  bool
	remoteOutcome                                                  operationOutcome
	cancel                                                         context.CancelFunc
	operationCancel                                                context.CancelFunc
	moduleOperationErr                                             error
	results                                                        chan result
	picked                                                         chan selection
}

type action int

const (
	changeTheme          action = 10
	fetchRemote                 = 11
	pushRemote                  = 13
	stashes                     = 14
	committed                   = 15
	submodules                  = 16
	actionsTab                  = 17
	uncommit                    = -9
	syncAfterSwitch             = -10
	syncAfterStashSwitch        = -11
	publishRemote               = -5
	stashApply                  = -6
	stashPop                    = -7
	stashDrop                   = -8
	recoverIndex         action = -22
	stashAll             action = -23
	discardAll           action = -24
	stashClear           action = -21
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

func (c *client) update(g layout.Context) {
	wasBusy := c.busy
	c.updateErrorDetails(g)
	if c.dismissNotice.Clicked(g) && !c.busy {
		c.notice = ""
		c.errorDetail = ""
		c.showErrorDetail = false
		c.remoteOutcome = outcomeNeutral
	}
	defer func() {
		if len(c.tabCache.results)+len(c.results)+len(c.previews)+len(c.picked)+len(c.refresh.results)+len(c.pullRequest.results) > 0 {
			c.win.Invalidate()
		}
	}()
	select {
	case r := <-c.results:
		if c.applyRepositoryResult(r, g.Now) {
			return
		}
	case r := <-c.refresh.results:
		c.applyRefresh(r, g.Now)
	case r := <-c.pullRequest.results:
		c.applyPullRequest(r, g.Now)
	case t := <-c.tabCache.results:
		if t.generation == c.generation {
			c.tabCache.entries[c.view] = &t.data
			c.applyTab(t.data)
			if fileTab(c.view) && c.reviewPositions[c.view].path == c.state.Selected && c.state.Selected != "" {
				c.lists[1].Position = c.reviewPositions[c.view].diff
			}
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
		c.picking = false
		c.library.opening = ""
		if p.cloned {
			c.cloneTask = nil
			if p.err != nil {
				c.library.err = p.err.Error()
				c.notice = "Clone failed."
				c.errorDetail = remoteURL.ReplaceAllString(p.err.Error(), "[remote URL]")
				c.remoteOutcome = outcomeFailure
			} else if p.path != "" {
				c.rememberRepository(p.path)
				if c.busy {
					if c.library.open {
						c.library.sync(c.displayedRepositories())
					}
					c.notice = "Cloned " + filepath.Base(p.path) + "."
					c.remoteOutcome = outcomeSuccess
				} else {
					c.library.close()
					c.switchToRepository(p.path)
				}
			}
			break
		}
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
			c.switchToRepository(p.path)
		}
	default:
	}
	c.syncActions(g)
	if c.updateProfiles(g) {
		return
	}
	if (c.view == git.Changes || c.view == git.Staged) && !c.browser.open && !c.library.open && !c.fileMenu.open && !c.publish.open {
		c.updateSearch(g)
	}
	c.updatePullRequest(g)
	actionsBlocked := wasBusy || c.busy
	if c.integration.prompt != "" {
		c.updateIntegration(g, actionsBlocked)
		return
	}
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
			if c.canPush() {
				if c.remote.Upstream != "" {
					c.load(c.state.Selected, pushRemote)
				} else {
					c.publish.show(c.remote.Remotes)
				}
			}
		case actionsTab:
			c.switchTab(git.ActionsView)
			c.syncActions(g)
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
			c.toggleListed()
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
				c.showRepositoryMenu()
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
			if c.checkedCount() > 0 {
				c.load("", toggle)
			}
		case commit:
			if c.canCommit() {
				c.load(c.state.Selected, commit)
			}
		}
		return
	}
	if c.updateIntegration(g, actionsBlocked) {
		return
	}
	if c.updateRepositories(g) {
		return
	}
	if (!actionsBlocked && c.updatePublish(g)) ||
		c.updateMenu(g, actionsBlocked) || (!actionsBlocked && c.view != git.Conflicts && c.updateFileMenu(g)) ||
		c.updateRevisions(g, actionsBlocked) || (!actionsBlocked && c.updateSubmodules(g)) {
		return
	}
	if c.view == git.ActionsView {
		c.updateActions(g)
		return
	}
	first, end := c.visibleFileRows()
	for row := first; row < end; row++ {
		i := c.fileIndex(row)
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
		c.marks.apply(c.listedFiles(), row, click.Modifiers, box)
		if c.view == git.Changes {
			for path := range c.marks.checked {
				if c.state.LocalEditsOnly(path) {
					delete(c.marks.checked, path)
				}
			}
		}
		c.preview(c.state.Files[i].Path)
	}
}
func (c *client) canCommit() bool {
	return c.status.Conflicts == 0 && c.status.Operation == "" && c.state.StagedCount > 0 && strings.TrimSpace(c.message.Text()) != ""
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Ramo v" + appVersion())
		return
	}
	go func() {
		c := client{previews: make(chan preview, 2), theme: material.NewTheme(), results: make(chan result, 16), picked: make(chan selection, 4)}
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
				if c.actions.form.cancel != nil {
					c.actions.form.cancel()
				}
				if c.actions.cancelRequest != nil {
					c.actions.cancelRequest()
				}
				c.cancelAllTasks()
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
			case app.ConfigEvent:
				if e.Config.Focused && !c.windowFocused {
					c.refresh.next = time.Now()
					c.refresh.lastMetadata = time.Time{}
					c.win.Invalidate()
				}
				c.windowFocused = e.Config.Focused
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
