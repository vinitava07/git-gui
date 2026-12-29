# Ramo repository guide

Ramo is a native desktop Git client written in Go 1.26+ with Gio. Windows and Linux have platform-specific folder pickers. The installed `git` executable on `PATH` handles repository operations. The [README](README.md) covers the user workflow and platform build prerequisites. Keep user-facing strings and project documentation in English.

## Code map

| File | Responsibility |
| --- | --- |
| [`cmd/ramo/main.go`](cmd/ramo/main.go) | Startup, Gio event loop, shared client state, action dispatch, and integration of worker results |
| [`cmd/ramo/ui.go`](cmd/ramo/ui.go) and [`style.go`](cmd/ramo/style.go) | File list, toolbar, commit form, diff pane, and reusable layout and styling |
| [`cmd/ramo/selection.go`](cmd/ramo/selection.go) | Checkboxes, Ctrl/Shift selection, and asynchronous single-file previews |
| [`cmd/ramo/split.go`](cmd/ramo/split.go) | Diff line numbers, per-file counts, and alignment of old and new lines |
| [`cmd/ramo/branches.go`](cmd/ramo/branches.go) and [`internal/git/branches.go`](internal/git/branches.go) | Clickable branch dropdown and local reference enumeration |
| [`cmd/ramo/theme.go`](cmd/ramo/theme.go) | Dark and light palettes and the theme toggle |
| [`cmd/ramo/repositories.go`](cmd/ramo/repositories.go) and [`repository_store.go`](cmd/ramo/repository_store.go) | Repository list, folder validation, relocation, removal, and clone workflow |
| [`internal/git/clone.go`](internal/git/clone.go) | Clone URL validation and Git subprocess execution |
| [`cmd/ramo/settings.go`](cmd/ramo/settings.go) | Persistence and startup restoration of the theme, diff layout, and last repository |
| [`cmd/ramo/picker_windows.go`](cmd/ramo/picker_windows.go) and [`picker_linux.go`](cmd/ramo/picker_linux.go) | Folder selection through the native Windows dialog or Zenity on Linux |
| [`internal/git/remotes.go`](internal/git/remotes.go) | Fetch from the default remote and fast-forward-only pull from the current upstream |
| [`internal/git/git.go`](internal/git/git.go) | Git subprocess runner and `Root`, `Read`, `Preview`, `Toggle`, and `Commit` operations |

## Execution flow

1. The app starts with the directory passed as its first argument, the saved repository, or the current directory. **Add local…** validates the chosen folder with `git.Root` before replacing the current project. Cancel and validation errors preserve the current repository.
2. `client.load` runs Git work in a goroutine. It calls `git.Read` to resolve the root and parse NUL-delimited porcelain status into a `git.Snapshot`. The same load reads local and remote-tracking refs. The Gio frame loop consumes the results, updates UI state, and draws the window.
3. File clicks update the selection and request a per-file diff. `client.preview` cancels the previous preview and tags each result with a generation ID so the frame loop can discard stale results. `setLines` prepares line numbers and counts, and `pairLines` aligns rows for the split view.
4. A stage, unstage, or commit action runs through the Git adapter, then reloads the snapshot. The application currently supports local commits, history, and local branch creation, renaming, and deletion. Fetch and fast-forward-only pull use the configured Git remote and upstream. Push uses the configured upstream and Publish lets the user choose a remote. Branch switching uses Git's normal checkout checks. The History and Stashes views load commit diffs and stash entries through the Git adapter.

## Behavior to preserve

- Keep Gio widget state on the frame loop and return background work through channels. Repository operations are locked per repository so users can switch to and operate on other repositories while slow tasks (such as push, fetch, pull, or clone) run in the background. The load and preview paths have 30-second timeouts.
- Base UX requirement: buttons and interactive controls must keep a stable size when clicked, toggled, or changing state (such as showing/hiding direction icons or changing labels), avoiding layout shifts unless an exception is explicitly requested.
- The preview path identifies one file. The checkbox set identifies the files for batch staging or unstaging. **Select all** changes that set. **Commit staged** commits the full Git index, including entries staged outside Ramo.
- Changes compares the index with the working tree. Staged compares HEAD with the index. Untracked files use a no-index diff. Both layouts derive from the same preview. History displays up to 60 commits.
- Route Git invocations through the adapter. It runs Git directly with separate arguments and the repository as its working directory. Batch staging passes literal, NUL-separated paths over stdin. Preserve handling for spaces and pathspec characters, as well as unstaging before the first commit.
- Keep the 512 KiB output handling in mind when changing parsers. Preview text can be truncated. Oversized status and branch lists return errors so the UI avoids presenting incomplete lists.
- The branch dropdown lists existing local refs, including remote-tracking refs, without accessing the network. Opening the dropdown leaves the checkout intact. Right-click a branch to switch to it. Branch management uses `git branch` without force flags and requires confirmation for deletion.

## Verify changes

Run `go test ./...` and `go vet ./...` from the repository root. Git integration tests create disposable repositories and require Git on `PATH`. UI tests drive Gio input and layout in-process. Use the platform build commands in the [README](README.md) to build the executable. Windows builds use `CGO_ENABLED=0`. Linux GUI builds require Gio's native dependencies.
