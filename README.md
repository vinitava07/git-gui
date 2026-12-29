# Ramo · git-gui

Ramo is a desktop Git client built with Go and Gio as an alternative to GitHub Desktop.
Install Git on PATH and configure your Git author name and email before committing.
Open a trusted repository with **Repositories → Add local…** or pass its path as the first argument.
Without arguments, Ramo reopens the last repository it loaded successfully. If that repository is unavailable, it tries the current directory.

Use the sun or moon beside **Refresh** to switch between neutral dark and light themes. Ramo saves the theme, diff layout, and last repository in `Ramo/settings.json` under the user configuration directory.

## Repositories

Open **Repositories** from the toolbar. The active repository is highlighted with a **Current** badge and its checked-out branch, and long lists scroll to keep it visible. Click a saved repository to switch to it, or use **Add local…** to track another folder. If a saved repository moved, use **Locate…** to choose its new location. **Remove** deletes the saved entry from Ramo's list and leaves the files on disk.

Choose **Manual**, **Recent**, **Added**, or **A–Z** in the order bar to sort saved repositories. Click the active preset again to reverse its direction (for example, **A–Z** ↔ **Z–A** or oldest ↔ newest added/cloned). Drag a repository's handle or use its up/down arrows to reorder entries manually; manual reordering switches the order mode to **Manual** and saves your arrangement in `Ramo/settings.json`.

Choose **Clone…**, enter an HTTP, HTTPS, or SSH Git URL, then choose a parent folder. Ramo creates a new child folder named after the repository, opens the clone, and adds it to the list. Git uses the credentials configured on your machine. The destination folder must have a new name within the selected parent.

## Commit profiles

Click **Author · Git default** above the commit message in **Changes** or **Staged**. Enter a name and email, then click **Save and use**. Open the same button to switch profiles or return to **Use Git default**. Ramo stores profiles locally and remembers your selection per repository. The selected profile supplies the author and committer for new commits. Git credentials for remote operations are managed separately.

## Git errors and lock recovery

Open **Details** to select and copy text or choose **Copy error**. For a recognized Git index lock in the repository or an initialized direct submodule, close other Git tools and confirm no operation is active. **Recover index lock** moves an unchanged lock at least five minutes old to a timestamped backup next to the index. Retry the original operation manually.

## Review and commit

Search filenames or paths in **Changes** and **Staged**, and combine the search with **All**, **New**, **Modified**, or **Deleted**. Select all and staging actions apply to visible results. Clearing a filter reveals previous checks. Committing includes all staged files, even those hidden by a filter.

1. Click a filename in **Changes** to select just that file and preview its diff.
2. Files in **Changes** and **Staged** start checked by default (excluding local-only submodule edits). Toggle the **Select all** checkbox to change the entire list without staging files. Use checkboxes or **Ctrl+click** to toggle individual files. **Shift+click** selects a range in either direction. **Ctrl+Shift+click** adds a range to the selection.
3. Click **Stage selected** to stage all edits in the checked files. Review **Staged** and use **Unstage selected** to remove selected files from the index while keeping the working copy.
4. Enter a summary and click **Commit staged**. This creates a local commit containing everything currently staged, including files staged outside Ramo.
5. Open **History** and select a commit and file to see its diff against the first parent. The first commit is compared with an empty tree.

In **History**, choose **Commit graph** to see commit dots joined by colored branch and merge lines. The graph covers up to 100 commits across local branches, remote-tracking branches, and tags. Select a commit to inspect its changed files and diff. Use **Commit list** to return to the regular history.

Ramo checks for external edits about every ten seconds while focused and every thirty seconds in the background. Returning to the window triggers a refresh. **Changes** and **Staged** remember their own selections and scroll positions when you switch tabs. A commit includes every staged file, including files staged outside Ramo.

While a repository operation runs, you can still switch tabs, browse files and commits, resize the panes, and open **Repositories** to switch to or work in another repository. Operations are locked per repository: background tasks (such as pushing, fetching, or cloning) continue running and report completion in the status bar without blocking other repositories.

Double-click a file to open its working copy in the system's default app. Right-click a file to **Stash changes** or **Discard changes**. Stash saves that file's changes in the repository's Git stash. Discard asks for confirmation and restores a tracked file from the index, keeping its staged version. Discarding an untracked file deletes it.

Use **Side by side** above the diff to compare the index with the working tree in Changes, or HEAD with the index in Staged. Choose **Unified** to return to the line-by-line view. The layout stays selected while you browse files.

Staging updates the Git index immediately. Renames appear as separate deletions and additions.
Local Git operations run in the background with a 30-second timeout. Each preview is limited to 512 KiB.
Committing runs the repository's normal Git hooks.

## Committed
Open **Committed** to inspect commits on the current branch that are absent from locally known remote-tracking branches. Select a commit and a file to view its diff. **Fetch** updates what Ramo knows about the remote.

Select the latest eligible commit and choose **Uncommit latest…**. Ramo asks for confirmation, moves the branch back one commit, and opens **Staged**. Existing staged and unstaged edits are preserved. Review or unstage individual files, then edit the commit summary and commit again. The previous tip is recorded in `ORIG_HEAD`.

## Merge, rebase, and cherry-pick

Start with a clean working tree. Open **Branches** and right-click another local branch to merge it into the current branch or rebase the current branch onto it. Rebase rewrites commits. In **History** or **Commit graph**, select a commit and click **Cherry-pick** to apply it to the current branch. Review the confirmation before starting.

When Git reports conflicts, click **Conflicts** in the warning bar. Select a file to see its combined diff. Choose a whole side or double-click to edit the file externally, save, then choose **Mark resolved** to stage your edits. During rebase, the base includes commits already replayed and the other side is the commit being replayed.

Review **Staged** and choose **Continue** to finish the merge or resume the operation. **Abort** cancels an active merge, rebase, or cherry-pick and can discard resolution edits. Conflicts from stash application can also be resolved in this view. Git has no stash continuation step.

## Sync and publish

Use **Fetch** to update remote-tracking refs from the default remote, typically `origin`. Fetch prunes references to branches deleted on that remote. After a branch switch, Ramo also fetches and fast-forwards the checked-out branch when it has an upstream. **Pull** performs a manual fast-forward update. If the upstream was deleted, the local branch remains and shows **Upstream missing**. If the histories diverge, Ramo displays Git's error.

For a GitHub branch, the status bar shows whether it has an open pull request and summarizes GitHub Actions workflows triggered by that PR's latest pushed commit. Click the PR number to open it in your browser. Ramo checks about every two minutes and after remote operations. Private repositories require a GitHub credential in your Git credential helper with access to the repository and its Actions runs.

## GitHub Actions

Open **Actions → Runs** to inspect the GitHub repository associated with the current branch. Select a run to see jobs and artifacts. **View logs** previews up to 2 MiB of a completed job's log. **Download ZIP** saves an artifact in a folder you choose. Right-click a run for cancellation or rerun options. Run history refreshes every five minutes while open and shortly after a manual workflow launch. The workflow list is cached in memory for 24 hours. **Refresh** updates the current list immediately.

Under **Actions → Workflows**, select a workflow and enter a branch or tag. Ramo reads its `workflow_dispatch` fields, fills in defaults, and shows choices and checkboxes. Refresh reloads the cached definitions. If the workflow file is unavailable, you can enter JSON manually. You can also enable or disable a workflow for the repository. Ramo asks for confirmation before sending changes to GitHub.

Ramo uses your Git credential helper for GitHub.com. Private repositories require Actions read access. Starting, canceling, rerunning, enabling, or disabling workflows requires Actions write access.

## Submodules

Right-click a changed submodule in **Changes** to **Restore recorded** or **Stash commit pointer**. Unstage the pointer before stashing. Use the parent’s **Stashes** tab to apply or pop the pointer from its original commit. Ramo keeps a local recovery ref in the child repository to retain the target commit. To save file edits inside the child, use **Submodules → Stash local edits**, then **Open** that submodule to access its own **Stashes**.

Open **Submodules** to see the tracking branch and the commit recorded in the parent's index. **Branch…** edits the working copy of `.gitmodules`. Enter a remote branch name without the remote prefix, use `.` for the parent's branch name, or clear the field to pin the checkout. **Update branch** fetches the configured remote branch and checks out its tip with detached HEAD. **Update all** follows configured branches and uses recorded commits for pinned modules. Nested checkouts use their recorded commits. **Restore recorded** returns to the parent's indexed commit without changing the tracking setting. Review and stage the submodule pointer and `.gitmodules` in the parent to share your changes. If the URL changed, use **Sync URL** before updating. **Open** switches Ramo to the initialized submodule repository.

**Add submodule** accepts an HTTP, HTTPS, or SSH URL and an optional path. Git stages the new submodule and `.gitmodules` changes in the parent repository. **Remove** asks for confirmation before staging removal and refuses to remove a checkout containing local changes, untracked files, or ignored files. Review staged changes in the parent repository before committing.

Use **Clean local changes…** to discard staged and unstaged edits and delete untracked files inside an initialized submodule after confirmation. Cleanup keeps the current commit, ignored untracked files, and nested checkouts.

In **Changes**, right-click a submodule marked **Local edits** or **Commit + edits** to **Stash local edits** or **Discard local edits…**. Stashes belong to the submodule. Discard removes staged, unstaged and untracked changes inside it after confirmation. Both actions keep its current commit. If a commit change remains, choose **Restore recorded** separately. Select all excludes local-only submodule edits.

Use **Push** to send the current branch to its configured upstream. For a branch without an upstream, choose **Publish…** and select a remote. Publishing sets the same-named remote branch as the upstream. Both operations use normal Git push checks.

## Branches

Click **Branches** to see local and remote-tracking branches above the current view. Type to filter by name, use the arrow keys to highlight a match, and press Enter to switch. A check marks the current branch. The default branch recorded in Git's local remote refs is pinned above the scrollable list. Press Escape to clear the search or close the menu. **Refresh** reloads local references without contacting a server.

Use **New branch** to create a local branch at HEAD. Click a branch to switch to it, or right-click for more actions. If there are local changes, choose **Move changes** to carry them over when Git allows it, **Stash and switch** to save them first, or **Cancel**. Remote-tracking branches use an existing local tracking branch when available or create one. Local branches also offer **Rename** and **Delete**. Deletion requires confirmation and uses Git's default merge and worktree checks.

## Stashes

Open **Stashes**, select an entry, then select a tracked or untracked file to preview its diff. **Apply** restores the changes and keeps the entry. **Pop** restores the changes and removes the entry after a successful apply. Check **Restore staged changes** to have Git restore the stash’s index state when applying or popping it. **Drop…** asks for confirmation before removing the entry.

## Download a build

Open **Actions → Build Ramo**, select a successful run, and download the artifact for your platform, such as `ramo-windows-amd64-v1.0`. The app title, `--version`, and the archive's `VERSION.txt` show the same version.

Local builds use [VERSION](cmd/ramo/VERSION). The 1.x series starts at **Build Ramo** run 21 for `1.0`. Run 22 produces `1.1`, and each subsequent run increments the minor version. Windows and Linux share the same version. Manual and tag builds use the same counter. Retrying a run keeps its version, and failed or canceled runs can leave gaps.

## Windows (PowerShell)

Install Go 1.26 or newer and Git for Windows. The native Windows folder picker accepts a repository or any subfolder in it. Cancelling or choosing an invalid folder keeps the current repository open.

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o build/ramo.exe ./cmd/ramo
.\build\ramo.exe
```

## Linux

Install Go, Git, Zenity for the folder picker, and the [Gio Linux build dependencies](https://gioui.org/doc/install).
Keep CGO enabled on Linux.

```sh
go build -trimpath -ldflags="-s -w" -o build/ramo ./cmd/ramo
./build/ramo
```

To install the launcher icon for your user, make sure `~/.local/bin` is on your PATH and run:

```sh
install -Dm755 build/ramo ~/.local/bin/ramo
install -Dm644 assets/ramo.desktop ~/.local/share/applications/ramo.desktop
install -Dm644 assets/ramo.png ~/.local/share/icons/hicolor/256x256/apps/ramo.png
```

## Checks

```sh
go mod verify
go test ./...
go vet ./...
```

The Git integration tests create disposable repositories. UI tests exercise file selection, the branch menu, diff layout, and theme persistence.

## Architecture

Ramo builds as a native desktop application. Gio renders the interface, and the installed Git executable performs repository operations.

| Location | Role |
| --- | --- |
| [`cmd/ramo`](cmd/ramo) | Window and event loop, file selection, diff rendering, branch menu, themes, and platform folder pickers |
| [`internal/git`](internal/git) | Repository discovery, status and diff reads, branch listing, staging, and commits |

Opening a folder resolves the repository root and loads a snapshot of the current branch, changed files, and preview. Git operations run in background goroutines and return through channels. The window event loop applies the results and renders the next frame. A new file preview cancels the previous request. The unified and side-by-side views render the same Git diff.

See [AGENTS.md](AGENTS.md) for the code map, execution flow, and behavior to preserve when changing the project.

## License

Ramo is licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for the original project attribution.
