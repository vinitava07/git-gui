# Ramo code and UX review

Reviewed on 2026-12-15 against the Windows working tree, including the pending branch sync changes.

**Start with freshness and error reporting.** A developer reviewing changes from an AI agent needs to know when the file list is out of date, what will be committed, and whether a background operation succeeded. These are also the areas where the current code can give misleading feedback.

This review follows the code paths and existing tests. Performance estimates below count Git invocations or loop iterations. Actual latency, CPU usage, and memory usage still need profiling. The proposed UX changes have not been tested interactively.

## High priority

### 1. Show when automatic refresh stops working

[Refresh worker and result handling](cmd/ramo/auto_refresh.go#L32) · [Status reader](internal/git/git.go#L89)

On timeout the worker replaces the result with an empty snapshot. Git errors also produce a snapshot without a root. The UI silently skips both, leaving the previous list visible. A user can mistake stale files for the current working tree.

- Keep the last good snapshot and show **Refresh failed · Last updated 10:42 · Retry** in the existing status area. Clear it after recovery.
- Ignore cancellations caused by navigation. Report actual deadlines and errors for the active repository.
- **Verify** by simulating a timeout, a successful retry, and a canceled request during a repository switch. Only the timeout should produce a warning.

### 2. Make submodules work in large repositories

[Submodule discovery](internal/git/submodules.go#L18) · [Output limits](internal/git/git.go#L65)

Discovery reads every tracked index entry with `git ls-files --stage -z` before filtering for mode `160000`. The shared runner rejects output above 512 KiB. Even a clean repository with a single submodule can hit this limit. **Update all** also depends on discovery, so the same failure blocks management.

- Stream NUL-delimited records and retain only stage-zero gitlinks. Keep the preview size limit separate. Reject incomplete streams before enabling operations.
- **Verify** with an index containing 12,000 ordinary files followed by one submodule. Check discovery and update, then repeat without a submodule. Neither case should report excessive changes.

### 3. Keep branch, history, and remote state consistent

[Refresh application](cmd/ramo/auto_refresh.go#L69) · [Tab cache](cmd/ramo/tab_cache.go#L122) · [Branch and remote updates](cmd/ramo/main.go#L269)

Refresh compares branch text, initial state, and file records. A new commit on the same branch can leave all three unchanged. An external checkout can update the header while the branch picker and Push or Publish controls still use old metadata. Clearing cached entries also leaves an already visible History or Stashes view on screen.

- Track HEAD identity separately from file status. Refresh branch and upstream metadata when refs change. Revalidate visible history and stash data after external changes or when the window regains focus.
- Preserve the selected commit by ID and keep the current scroll position when possible.
- **Verify** from a second terminal with a clean-tree commit, a branch switch, a stash drop, and a fetch that prunes a deleted upstream. Confirm each affected view updates without reopening the repository.

### 4. Preserve failure details across navigation

[Operation result handling](cmd/ramo/main.go#L370) · [Activity bar](cmd/ramo/activity.go#L68)

If a push fails while the user browses another tab, the general failure handler keeps only **Push failed.** If the user stays in Changes, the error replaces the diff. Losing the cause makes a rejected push and a network outage hard to distinguish.

- Store the operation, repository, branch, outcome, and sanitized error independently of the active tab. Add **Details** and **Copy error** to the fixed status area. Keep the diff visible.
- **Verify** by rejecting a push against a disposable remote while switching tabs. The same error should be accessible from either tab, without exposing credentials.

## Performance

### 5. Reduce idle Git work

[Refresh schedule](cmd/ramo/auto_refresh.go#L32) · [Root and status](internal/git/git.go#L89) · [Preview](internal/git/git.go#L168)

Every eligible refresh resolves the root and scans status with all untracked files. A selected file adds a diff even when its contents are unchanged. At a three-second interval this can approach 60 Git launches per minute while idle, excluding PR checks and worker runtime.

- Reuse the validated root while the repository remains open. Slow polling when the window is inactive and refresh immediately on focus.
- Use worktree and index changes to trigger preview reads, with periodic reconciliation. Comparing only status codes misses repeated edits to an already modified file.
- **Verify** by counting launches over one idle minute, then editing the selected file twice without changing its Git status. Both edits must appear.

### 6. Avoid a full repository reload for unrelated actions

[Action dispatcher](cmd/ramo/main.go#L186) · [Reload sequence](cmd/ramo/main.go#L219) · [Remote queries](internal/git/publish.go#L15)

Double-clicking a file goes through the same busy state and reload path as a mutation. On a successful read this includes root, status, branch enumeration, three remote queries, and possibly a diff. Branch switching also reloads before and after automatic sync.

- Give file opening its own asynchronous result. After staging, refresh files and affected previews. After checkout, refresh branch identity promptly and defer expensive secondary reads until sync finishes.
- **Verify** that opening a file launches no repository scans and that checkout still shows the correct branch if sync fails.

### 7. Bound input processing by visible rows

[Row clicks](cmd/ramo/main.go#L535) · [Context menu](cmd/ramo/file_menu.go#L56)

The normal input path scans all file rows for right-clicks and again for checkbox and row clicks. With thousands of changes this work grows with the total list on every active frame.

- Process events for rendered rows and any row retaining focus or a pointer gesture. Keep range selection based on the full model.
- **Verify** frame times with 100, 1,000, and 10,000 files at the same window size. Exercise scrolling, Shift across screens, Ctrl, double-click, and right-click.

## Interaction design

### 8. Explain what happened after checkout

[Branch sync](internal/git/remotes.go#L31) · [Success messages](cmd/ramo/main.go#L303)

A successful fast-forward-only merge returns the same result when HEAD moves and when the branch is already current or locally ahead. **Branch switched and pulled** can suggest newly downloaded changes in all three cases.

- Distinguish **Already up to date**, **Updated by 3 commits**, and **2 local commits ahead**. For a missing upstream, show **Local branch · Upstream missing** with a deliberate **Publish** action.
- Show the last successful fetch time in the branch picker. A remote-tracking ref represents the last known state. Deletion on GitHub becomes visible after a successful prune of that remote.
- **Verify** current, ahead, behind, diverged, deleted upstream, and offline cases. Keep fast-forward-only behavior.

### 9. Preserve the review session between tabs

[Tab switching](cmd/ramo/tab_cache.go#L122) · [Selection](cmd/ramo/selection.go#L63) · [Commit scope](internal/git/git.go#L209)

Switching tabs resets checks and scroll positions. A user checking files in Changes can lose that selection while inspecting Staged. The commit action includes the entire index, including files staged outside Ramo.

- Remember checks, selection, and scroll separately for Changes and Staged within the current repository and branch. Drop paths that disappear. Clear saved state when switching repositories or branches.
- Keep the staged count on the commit button. Add a short explanation near the form that checkboxes control staging and the commit includes every staged file.
- **Verify** by checking three files, visiting History, and returning after one file disappears. Two checks should remain. Confirm externally staged files appear in the commit count.

## Code structure and tests

### 10. Separate action execution, refresh decisions, and presentation

[Main controller](cmd/ramo/main.go#L130) · [Activity labels](cmd/ramo/activity.go#L23) · [Remote action classification](cmd/ramo/publish.go#L13)

The controller coordinates timeouts, Git calls, reloads, navigation, and feedback. Action IDs are integers and branch operations use strings such as `"Switch"`. Adding a new action requires keeping several separate conditionals consistent.

- Introduce typed actions and branch operations. Define which data each action invalidates and which actions block writes. Extract result handling into functions that can be tested without a window.
- Keep the existing generation checks, cancellation, and Git adapter. Start with file opening and branch sync to cover a read-only action and a multi-step mutation.
- **Verify** with table-driven tests for success, timeout, navigation during an operation, and a successful checkout followed by failed sync.

## Suggested measurement plan

| Scenario | Measure | Regression to catch |
| --- | --- | --- |
| Idle window, focused and unfocused | Git launches per minute, CPU time | Repeated unchanged diffs |
| Changes → Staged → History → Changes | Median and p95 time to usable content, cold and warm | Lost checks, stale content, scroll jumps |
| Large file list during Update all | p95 frame time and input latency | Navigation stalls during background work |
| External agent editing one file repeatedly | Time from save to visible diff | Missed edits with unchanged status codes |

Use disposable repositories and record Git version, OS, file count, and cache state. Compare the same fixtures before and after each change. Avoid logging repository contents, credentials, and raw command arguments.

## Verification performed

The Windows Go test suite and static checks passed with `CGO_ENABLED=0`. The initial sandboxed run hit an access-denied error in `TestSubmoduleLifecycle`. The complete rerun outside the sandbox passed.

```sh
go test -count=1 -buildvcs=false ./...
go vet -buildvcs=false ./...
```

The scenarios above are proposed acceptance checks. No Linux run, interactive usability session, or performance benchmark was performed for this review.
