# Ramo · git-gui

Ramo is a desktop Git client built with Go and Gio as an alternative to GitHub Desktop.
Install Git on PATH and configure your Git author name and email before committing.
Open a trusted repository with **Open repository** or pass its path as the first argument.
Without arguments, Ramo starts in the current directory.

Use the sun or moon beside **Refresh** to switch between neutral dark and light themes. Ramo saves this preference in the user configuration directory.

## Review and commit

1. Click a filename in **Changes** to select just that file and preview its diff.
2. Toggle the **Select all** checkbox to change the entire list without staging files. Use checkboxes or **Ctrl+click** to toggle individual files. **Shift+click** selects a range in either direction. **Ctrl+Shift+click** adds a range to the selection.
3. Click **Stage selected** to stage all edits in the checked files. Review **Staged** and use **Unstage selected** to remove selected files from the index while keeping the working copy.
4. Enter a summary and click **Commit staged**. This creates a local commit containing everything currently staged, including files staged outside Ramo.
5. Check **History** for the latest 60 commits. Use **Refresh** after external changes.

Use **Side by side** above the diff to compare the index with the working tree in Changes, or HEAD with the index in Staged. Choose **Unified** to return to the line-by-line view. The layout stays selected while you browse files.

Staging updates the Git index immediately. Renames appear as separate deletions and additions.
Git operations run in the background with a 30-second timeout. Each preview is limited to 512 KiB.
Committing runs the repository's normal Git hooks. No push is performed by the app.

## Branches

Click **Branches** to see local and remote-tracking branches above the current view. A check marks the current branch. Click outside the menu or press Escape to dismiss the menu. **Refresh** reloads local references without contacting a server.

## Windows (PowerShell)

Install Go 1.24 or newer and Git for Windows. The native Windows folder picker accepts a repository or any subfolder in it. Cancelling or choosing an invalid folder keeps the current repository open.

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
