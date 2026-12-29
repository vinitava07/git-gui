package main

import (
	"context"
	"errors"
	"gioui.org/layout"
	"ramo/internal/git"
	"strings"
	"time"
)

func (c *client) load(path string, action action) {
	c.runAction(path, action, branchEdit{})
}

func (c *client) runAction(path string, action action, edit branchEdit) {
	c.runRepositoryAction(path, action, edit, moduleEdit{})
}

func (c *client) runRepositoryAction(path string, action action, edit branchEdit, module moduleEdit) {
	if action == openFile {
		root := c.state.Root
		go func() {
			c.results <- result{action: openFile, err: openWorkingFile(root, path)}
			c.win.Invalidate()
		}()
		return
	}
	repoRoot := c.currentRepoKey()
	if c.busy || c.taskFor(repoRoot) != nil {
		return
	}
	c.stopPreview()
	c.fileMenu.open = false
	if edit.kind == "" {
		c.browser.close()
	}
	activity := actionActivity(action, c.view, edit.kind)
	task := c.integration.pending
	if action == integrate {
		activity = "Running Git " + task.Verb + "…"
	}
	if module.action != 0 {
		activity = module.progress()
		c.modules.err = nil
		c.moduleOperationErr = nil
	}
	c.notice = ""
	c.showErrorDetail = false
	c.remoteOutcome = outcomeNeutral
	c.publish.open = false
	timeout := 30 * time.Second
	if isRemoteAction(action) || module.action == git.AddSubmodule ||
		module.action == git.RestoreSubmodule || module.action == git.UpdateSubmodule || module.action == git.UpdateAllSubmodules {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	badge := taskBadgeLabel(action, c.view, edit.kind, module)
	taskID := c.startTask(repoRoot, activity, badge, cancel)
	if repoRoot == "" {
		c.busy = true
		c.activity = activity
		c.operationCancel = cancel
	}
	var paths []string
	if action == toggle {
		paths = c.marks.paths(c.stageableFiles())
	}
	if action == commit || action == integrate {
		ctx = git.WithIdentity(ctx, c.profiles.current(c.state.Root))
	}
	target := c.fileMenu.file
	discardSnapshot := c.fileMenu.snapshot
	localDiscard := c.fileMenu.local
	expected := c.status
	lock := c.lock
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

		if action != reload || edit.kind != "" || module.action != 0 {
			if (fileTab(v) && !expected.SameIndex(s)) || expected.Root != s.Root || expected.Head != s.Head || expected.Branch != s.Branch {
				err = git.ErrStaleRepository
			} else {
				err = expected.Validate(ctx)
			}
		}
		switch {
		case err != nil:
			// Reload below without applying an operation to a different checkout.
		case action == recoverIndex:
			err = lock.Recover(ctx)
		case action == integrate:
			err = task.Run(ctx, s.Root)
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
		case action == discardFile && localDiscard && expected.ModuleEdits(target.Path):
			err = discardSnapshot.DiscardModuleEdits(ctx, s.Root, target.Path)
		case (action == stashFile || action == discardFile) && expected.IsModule(target.Path):
			var expectedHead string
			if action == discardFile {
				expectedHead = discardSnapshot.ModuleHead
			}
			err = git.ResetPointer(ctx, s.Root, target.Path, expectedHead, action == stashFile)
		case action == stashFile:
			err = git.StashFile(ctx, s.Root, target.Path)
		case action == discardFile:
			err = git.DiscardFile(ctx, s.Root, target, discardSnapshot)
		case action == stashAll:
			err = git.StashAll(ctx, s.Root)
		case action == discardAll:
			err = git.DiscardAll(ctx, s.Root)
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
		case action == stashClear:
			err = git.ClearStashes(ctx, s.Root, revisions.entries)
		case action == stashApply || action == stashPop || action == stashDrop:
			err = git.UseStash(ctx, s.Root, stashVerb(action), revisions.selected, restoreStashIndex)
		case action == toggle:
			err = git.Toggle(ctx, s, v, paths)
		case action == commit:
			err = git.Commit(ctx, s.Root, msg)
		}
		if ctx.Err() != nil {
			if err == nil {
				err = ctx.Err()
			}
			// A canceled operation may still have changed the working tree.
			var cancelReload context.CancelFunc
			ctx, cancelReload = context.WithTimeout(context.Background(), 30*time.Second)
			defer cancelReload()
		}
		var status git.Snapshot
		if action == toggle && err == nil {
			status = git.ReadWorkspaceAtRoot(ctx, s.Root)
		} else {
			status = git.ReadWorkspace(ctx, dir)
		}
		if status.Root != "" {
			if action == toggle && err == nil && status.Head == expected.Head {
				status.LocalCount = expected.LocalCount
			} else {
				status.CountLocal(ctx)
			}
		}
		tab := readTab(ctx, status, v, path, revisions.selected, revisions.file)
		r := result{taskID: taskID, repoRoot: repoRoot, lock: git.FindIndexLock(ctx, s.Root, err), generation: generation, view: v, commitMessage: msg, uncommitted: action == uncommit && err == nil, uncommitMessage: uncommitMessage, branchStashed: branchStashed, branchSync: branchSync, status: status, data: tab.snapshot, revisions: tab.revisions, modules: tab.modules, moduleEdit: module, action: action, err: err, branchEdit: edit}
		if status.Root != "" && (action != toggle || err != nil) {
			r.branches, r.branchErr = git.Branches(ctx, status.Root)
			r.remote = git.RemoteStatus(ctx, status.Root)
		}
		c.results <- r
		c.win.Invalidate()
	}()
}

func (c *client) startBackgroundSync(root, branch string, stashed bool) {
	if root == "" || c.taskFor(root) != nil {
		return
	}
	nextAction := action(syncAfterSwitch)
	if stashed {
		nextAction = syncAfterStashSwitch
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	activity := actionActivity(nextAction, git.Changes, "")
	taskID := c.startTask(root, activity, taskBadgeLabel(nextAction, git.Changes, "", moduleEdit{}), cancel)
	go func() {
		defer cancel()
		branchSync, err := git.SyncBranch(ctx, root, branch)
		status := git.ReadWorkspace(ctx, root)
		if status.Root != "" {
			status.CountLocal(ctx)
		}
		tab := readTab(ctx, status, git.Changes, "", git.Revision{}, "")
		r := result{
			taskID:        taskID,
			repoRoot:      root,
			lock:          git.FindIndexLock(ctx, root, err),
			view:          git.Changes,
			branchStashed: stashed,
			branchSync:    branchSync,
			status:        status,
			data:          tab.snapshot,
			revisions:     tab.revisions,
			modules:       tab.modules,
			action:        nextAction,
			err:           err,
		}
		if status.Root != "" {
			r.branches, r.branchErr = git.Branches(ctx, status.Root)
			r.remote = git.RemoteStatus(ctx, status.Root)
		}
		c.results <- r
		c.win.Invalidate()
	}()
}

func (c *client) applyRepositoryResult(r result, now time.Time) bool {
	if r.action == openFile {
		if r.err != nil {
			c.notice = "Could not open file."
			c.errorDetail = remoteURL.ReplaceAllString(r.err.Error(), "[remote URL]")
		}
		return false
	}
	isCurrent := c.isCurrentResult(r)
	c.finishTask(r.repoRoot, r.taskID)
	if !isCurrent {
		if r.branchEdit.kind == "Switch" && r.err == nil && len(r.remote.Remotes) > 0 && r.status.Root != "" {
			c.startBackgroundSync(r.status.Root, r.remote.Branch, r.branchStashed)
			return false
		}
		if msg, outcome := backgroundResultNotice(r); msg != "" {
			c.notice = msg
			c.remoteOutcome = outcome
			c.showErrorDetail = false
			if r.err != nil {
				c.errorDetail = remoteURL.ReplaceAllString(r.err.Error(), "[remote URL]")
			} else {
				c.errorDetail = ""
			}
		}
		return false
	}
	if r.action == recoverIndex && r.err != nil {
		r.lock = c.lock
	}
	c.lock, c.lockPrompt = r.lock, false
	c.showErrorDetail = false
	c.errorDetail = ""
	if r.err != nil {
		c.errorDetail = remoteURL.ReplaceAllString(r.err.Error(), "[remote URL]")
	}
	if c.status.Root != r.status.Root {
		c.lastFetch = time.Time{}
	}
	if r.err == nil {
		switch r.action {
		case fetchRemote, pullRemote, syncAfterSwitch, syncAfterStashSwitch:
			c.lastFetch = now
		}
	}
	if r.status.Root != "" && r.action != toggle && r.branchErr == nil {
		c.refresh.lastMetadata = now
	}
	if r.err == nil && r.status.Root != "" {
		c.refresh.failure = ""
		c.refresh.lastSuccess = now
	}
	if c.status.Root != r.status.Root || c.status.Branch != r.status.Branch {
		c.marks = marks{}
		c.reviewPositions = [git.CommitGraphView + 1]reviewPosition{}
	}
	c.operationCancel = nil
	navigated := c.generation != r.generation
	c.stopPreview()
	if r.action == toggle && r.err == nil {
		c.tabCache.entries[git.Changes] = nil
		c.tabCache.entries[git.Staged] = nil
		c.tabCache.entries[git.SubmoduleView] = nil
	} else {
		c.tabCache.clear()
	}
	if r.action == reload || isRemoteAction(r.action) {
		c.pullRequest.refresh()
	}
	if isRemoteAction(r.action) {
		c.remoteReadyAt = now.Add(time.Second)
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
	if r.action != toggle || r.err != nil {
		c.browser.populate(r.branches, r.branchErr)
		c.remote = r.remote
	}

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
		case integrate:
			c.notice = "Git operation complete."
		case pushRemote, publishRemote:
			c.notice = "Push complete."
		case stashClear:
			c.notice = "All stashes cleared."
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
			case git.BranchUpToDate:
				c.notice = "Branch switched. Already up to date."
			case git.BranchAhead:
				c.notice = "Branch switched. Local commits are ahead of upstream."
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
		case recoverIndex:
			c.notice = "Index lock cleared. Retry the original operation."
		case stashFile:
			c.notice = "Changes saved in Stashes."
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
			return true
		}
	}
	if r.data.Root != "" && r.data.Root != c.state.Root {
		c.rememberRepository(r.data.Root)
	}
	if c.status.Root != r.status.Root {
		c.search = fileSearch{}
	}
	c.status = r.status
	c.applyOperationTab(r, navigated)
	if r.branchEdit.kind == "Switch" && r.err == nil && len(r.remote.Remotes) > 0 {
		nextAction := action(syncAfterSwitch)
		if r.branchStashed {
			nextAction = syncAfterStashSwitch
		}
		c.load(c.state.Selected, nextAction)
		return true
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
		if r.action == integrate && r.status.Conflicts > 0 {
			c.notice = "Resolve the conflicts below."
		}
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
			}
		}
	}
	if r.lock.Path != "" {
		c.notice = "Git index locked. Open Details to review recovery options."
		c.showErrorDetail = true
	}
	if errors.Is(r.err, git.ErrStaleRepository) {
		c.notice = r.err.Error()
		c.browser.close()
		c.modules.closeForm()
	}
	return false
}
