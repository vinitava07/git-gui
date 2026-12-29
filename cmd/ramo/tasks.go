package main

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"ramo/internal/git"
)

type repoTask struct {
	id       int
	root     string
	activity string
	badge    string
	cancel   context.CancelFunc
}

func repoTaskKey(path string) string {
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func taskBadgeLabel(action action, view git.View, branchAction branchOperation, module moduleEdit) string {
	switch branchAction {
	case "Create", "Rename", "Delete":
		return "Branch…"
	case "Switch":
		return "Switching…"
	}
	if module.action != 0 {
		return "Submodules…"
	}
	switch action {
	case pushRemote, publishRemote:
		return "Pushing…"
	case fetchRemote:
		return "Fetching…"
	case pullRemote, syncAfterSwitch, syncAfterStashSwitch:
		return "Pulling…"
	case commit:
		return "Committing…"
	case toggle:
		if view == git.Staged {
			return "Unstaging…"
		}
		return "Staging…"
	case integrate:
		return "Integrating…"
	case stashFile, stashAll, stashApply, stashPop, stashDrop, stashClear:
		return "Stashing…"
	case discardFile, discardAll:
		return "Discarding…"
	case uncommit:
		return "Undoing…"
	case recoverIndex:
		return "Recovering…"
	default:
		return "Loading…"
	}
}

func (c *client) currentRepoKey() string {
	if c.state.Root != "" {
		return c.state.Root
	}
	return c.dir
}

func (c *client) taskFor(path string) *repoTask {
	key := repoTaskKey(path)
	if key == "" || len(c.tasks) == 0 {
		return nil
	}
	return c.tasks[key]
}

func (c *client) startTask(root, activity, badge string, cancel context.CancelFunc) int {
	if c.tasks == nil {
		c.tasks = make(map[string]*repoTask)
	}
	c.nextTaskID++
	id := c.nextTaskID
	key := repoTaskKey(root)
	if key != "" {
		c.tasks[key] = &repoTask{
			id:       id,
			root:     filepath.Clean(root),
			activity: activity,
			badge:    badge,
			cancel:   cancel,
		}
	}
	c.syncCurrentTask()
	return id
}

func (c *client) finishTask(root string, id int) {
	key := repoTaskKey(root)
	if key != "" && len(c.tasks) > 0 {
		if existing, ok := c.tasks[key]; ok && (id == 0 || existing.id == id) {
			delete(c.tasks, key)
		}
	}
	c.syncCurrentTask()
}

func (c *client) syncCurrentTask() {
	if task := c.taskFor(c.currentRepoKey()); task != nil {
		c.busy = true
		c.activity = task.activity
		c.operationCancel = task.cancel
		return
	}
	c.busy = false
	c.activity = ""
	c.operationCancel = nil
}

func (c *client) cancelAllTasks() {
	for _, task := range c.tasks {
		if task.cancel != nil {
			task.cancel()
		}
	}
	if c.cloneTask != nil && c.cloneTask.cancel != nil {
		c.cloneTask.cancel()
	}
	if c.operationCancel != nil {
		c.operationCancel()
	}
}

func (c *client) isCurrentResult(r result) bool {
	if r.repoRoot == "" {
		return true
	}
	if current := c.currentRepoKey(); current != "" && sameRepository(r.repoRoot, current) {
		return true
	}
	if c.dir != "" && sameRepository(r.repoRoot, c.dir) {
		return true
	}
	if r.status.Root != "" && c.state.Root != "" && sameRepository(r.status.Root, c.state.Root) {
		return true
	}
	return false
}

func (c *client) backgroundActivitySummary() string {
	currentKey := repoTaskKey(c.currentRepoKey())
	var other []*repoTask
	for key, task := range c.tasks {
		if key != currentKey {
			other = append(other, task)
		}
	}
	sort.Slice(other, func(i, j int) bool { return other[i].id < other[j].id })
	if c.cloneTask != nil {
		other = append(other, c.cloneTask)
	}
	if len(other) == 0 {
		return ""
	}
	first := other[0]
	label := first.activity
	if first.root != "" {
		label = fmt.Sprintf("%s (%s)", strings.TrimSuffix(first.activity, "…"), filepath.Base(first.root)) + "…"
	}
	if len(other) == 1 {
		return "Background · " + label
	}
	return fmt.Sprintf("Background (%d) · %s", len(other), label)
}

func backgroundResultNotice(r result) (string, operationOutcome) {
	if r.action == reload && r.branchEdit.kind == "" && r.moduleEdit.action == 0 {
		return "", outcomeNeutral
	}
	name := filepath.Base(r.repoRoot)
	if r.status.Root != "" {
		name = filepath.Base(r.status.Root)
	}
	suffix := ""
	if name != "" && name != "." {
		suffix = " · " + name
	}
	if r.err != nil {
		outcome := outcomeFailure
		switch {
		case r.moduleEdit.action != 0:
			return "Submodule operation failed" + suffix + ".", outcome
		case r.action == fetchRemote:
			return "Fetch failed" + suffix + ".", outcome
		case r.action == syncAfterSwitch || r.action == syncAfterStashSwitch:
			return "Automatic sync failed" + suffix + ".", outcome
		case r.action == pullRemote:
			return "Pull failed" + suffix + ".", outcome
		case r.action == pushRemote || r.action == publishRemote:
			return "Push failed" + suffix + ".", outcome
		case r.action == commit:
			return "Commit failed" + suffix + ".", outcome
		case r.branchEdit.kind != "":
			return "Branch operation failed" + suffix + ".", outcome
		default:
			return "Git operation failed" + suffix + ".", outcome
		}
	}
	outcome := outcomeNeutral
	if isRemoteAction(r.action) {
		outcome = outcomeSuccess
	}
	switch {
	case r.moduleEdit.action != 0:
		return strings.TrimSuffix(r.moduleEdit.completed(), ".") + suffix + ".", outcomeSuccess
	case r.branchEdit.kind == "Switch":
		return "Branch switched" + suffix + ".", outcomeSuccess
	case r.branchEdit.kind != "":
		return "Branch updated" + suffix + ".", outcomeSuccess
	case r.action == pushRemote || r.action == publishRemote:
		return "Push complete" + suffix + ".", outcomeSuccess
	case r.action == fetchRemote:
		return "Fetch complete" + suffix + ".", outcomeSuccess
	case r.action == pullRemote:
		return "Pull complete" + suffix + ".", outcomeSuccess
	case r.action == syncAfterSwitch || r.action == syncAfterStashSwitch:
		return "Branch synced" + suffix + ".", outcomeSuccess
	case r.action == commit:
		return "Committed locally" + suffix + ".", outcomeSuccess
	case r.action == integrate:
		return "Git operation complete" + suffix + ".", outcomeSuccess
	case r.action == uncommit:
		return "Commit undone" + suffix + ".", outcome
	case r.action == stashFile || r.action == stashAll || r.action == stashApply || r.action == stashPop || r.action == stashDrop || r.action == stashClear:
		return "Stash updated" + suffix + ".", outcome
	case r.action == discardFile || r.action == discardAll:
		return "Working tree changes discarded" + suffix + ".", outcome
	case r.action == recoverIndex:
		return "Index lock cleared" + suffix + ".", outcome
	case r.action == toggle:
		return "Staging updated" + suffix + ".", outcome
	default:
		return "", outcomeNeutral
	}
}

func (c *client) switchToRepository(path string) {
	path = filepath.Clean(path)
	changed := !sameRepository(c.dir, path)
	if changed {
		c.message.SetText("")
		c.search = fileSearch{}
		c.reviewPositions = [git.CommitGraphView + 1]reviewPosition{}
		c.lastFetch = time.Time{}
		c.remoteReadyAt = time.Time{}
		c.remoteOutcome = outcomeNeutral
		c.notice = ""
		c.errorDetail = ""
		c.showErrorDetail = false
		c.lock = git.IndexLock{}
		c.lockPrompt = false
		c.integration = integrationUI{}
		c.fileMenu = fileMenu{}
		c.publish.open = false
	}
	c.stopPreview()
	if c.refresh.cancel != nil {
		c.refresh.cancel()
		c.refresh.cancel = nil
	}
	c.refresh.failure = ""
	c.tabCache.clear()
	c.marks = marks{}
	c.moduleOperationErr = nil
	c.browser.close()
	c.browser.populate(nil, nil)
	c.remote = git.RemoteInfo{}
	c.state = git.Snapshot{}
	c.status = git.Snapshot{}
	c.items = nil
	c.revisions = revisionView{}
	c.modules = moduleView{}
	c.setLines("")
	c.dir = path
	c.view = git.Changes
	c.pullRequest.refresh()
	c.syncCurrentTask()
	if !c.busy {
		c.load("", reload)
	}
}
