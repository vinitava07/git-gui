# Ramo · git-gui

Ramo is a desktop Git client built with Go and Gio as an alternative to GitHub Desktop.
Install Git on PATH and configure your Git author name and email before committing.
Open a trusted repository with **Open repository** or pass its path as the first argument.
Without arguments, Ramo starts in the current directory.

## Review and commit

1. Select a file in **Changes** to preview its diff, including new files.
2. Click **Stage file** to stage the entire file, including any previously unstaged edits.
3. Review **Staged**. Use **Unstage file** to remove a file from the index while keeping the working copy.
4. Enter a summary and click **Commit staged**. This creates a local commit containing everything currently staged, including files staged outside Ramo.
5. Check **History** for the latest 60 commits. Use **Refresh** after external changes.

Staging updates the Git index immediately. Renames appear as separate deletions and additions.
Git operations run in the background with a 30-second timeout. Each preview is limited to 512 KiB.
Committing runs the repository's normal Git hooks. No push is performed by the app.

## Windows (PowerShell)

Install Go 1.24 or newer and Git for Windows. The folder picker uses Windows PowerShell and Windows Forms.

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

The integration test creates a disposable repository with a local test identity.
The application lives in `cmd/ramo` and the Git adapter in `internal/git`.
