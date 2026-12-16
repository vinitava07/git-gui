package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type View int

const (
	Changes View = iota
	Staged
	History
	Stashes
	Committed
	SubmoduleView
	Conflicts
	ActionsView
	CommitGraphView
)

const limit = 512 * 1024

type output struct{ strings.Builder }

func (b *output) Write(p []byte) (int, error) {
	n := len(p)
	if left := limit + 1 - b.Len(); len(p) > left {
		p = p[:left]
	}
	b.Builder.Write(p)
	return n, nil
}

func run(ctx context.Context, dir string, args ...string) (string, error) {
	return runInput(ctx, dir, "", args...)
}

type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}
type identityKey struct{}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	if id.Name == "" || id.Email == "" {
		return ctx
	}
	return context.WithValue(ctx, identityKey{}, id)
}

func gitCommand(ctx context.Context, dir, input string, args ...string) *exec.Cmd {
	options := []string{"--no-pager", "--no-optional-locks", "-c", "color.ui=false", "-c", "core.quotePath=false"}
	// Stash passes its own pathspecs to Git when cleaning up untracked files.
	// StashFile marks the user-selected path as literal on that argument alone.
	if args[0] != "stash" {
		options = append(options, "--literal-pathspecs")
	}
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...)
	cmd.Dir = dir
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "LANGUAGE=en", "GIT_TERMINAL_PROMPT=0")
	if id, ok := ctx.Value(identityKey{}).(Identity); ok {
		cmd.Env = append(cmd.Env, "GIT_COMMITTER_NAME="+id.Name, "GIT_COMMITTER_EMAIL="+id.Email)
		if args[0] == "commit" || args[0] == "merge" {
			cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME="+id.Name, "GIT_AUTHOR_EMAIL="+id.Email)
		}
	}
	hide(cmd)
	return cmd
}

func runTo(ctx context.Context, dir, input string, stdout io.Writer, args ...string) error {
	cmd := gitCommand(ctx, dir, input, args...)
	var stderr output
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && !(len(args) > 1 && args[1] == "--no-index" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
func runInput(ctx context.Context, dir, input string, args ...string) (string, error) {
	var out output
	if err := runTo(ctx, dir, input, &out, args...); err != nil {
		return "", err
	}
	s := out.String()
	if len(s) > limit {
		if len(args) > 1 && args[0] == "stash" && args[1] == "list" {
			return "", fmt.Errorf("Stash list exceeds 512 KiB.")
		}
		if args[0] == "for-each-ref" {
			return "", fmt.Errorf("Branch list exceeds 512 KiB.")
		}
		if args[0] == "status" || args[0] == "ls-files" {
			return "", fmt.Errorf("Too many changes to display safely.")
		}
		s = s[:limit] + "\n[Preview limited to 512 KiB]"
	}
	if args[0] == "status" && !utf8.ValidString(s) {
		return "", fmt.Errorf("Unsupported filename encoding.")
	}
	return strings.ToValidUTF8(s, "?"), nil
}

type File struct{ Code, Path string }
type Snapshot struct {
	Conflicts                              int
	Operation                              string
	Root, Branch, Preview, Selected, Error string
	Files                                  []File
	StagedCount, ChangedCount              int
	Ahead, Behind                          int
	Initial                                bool
}

// ReadStatus reads both index and working tree changes in one Git invocation.
func ReadStatus(ctx context.Context, dir string) Snapshot {
	root, err := Root(ctx, dir)
	if err != nil {
		return Snapshot{Branch: "No repository", Error: err.Error()}
	}

	return ReadStatusAtRoot(ctx, root)
}

func ReadStatusAtRoot(ctx context.Context, root string) Snapshot {
	// The parent tracks a submodule's commit. Its working files belong to the submodule.
	state, err := run(ctx, root, "status", "--porcelain=v1", "-z", "--branch", "--ahead-behind", "--no-renames", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return Snapshot{Error: err.Error()}
	}
	head, records, _ := strings.Cut(state, "\x00")
	s := Snapshot{Root: root, Operation: operationAt(root), Branch: strings.TrimPrefix(head, "## ")}
	// Git reports divergence in the status header, e.g. [ahead 2, behind 1].
	if _, track, ok := strings.Cut(head, " ["); ok {
		for part := range strings.SplitSeq(strings.TrimSuffix(track, "]"), ", ") {
			direction, value, _ := strings.Cut(part, " ")
			count, err := strconv.Atoi(value)
			if err != nil || count < 0 {
				continue
			}
			switch direction {
			case "ahead":
				s.Ahead = count
			case "behind":
				s.Behind = count
			}
		}
	}
	s.Initial = strings.HasPrefix(s.Branch, "No commits yet on ") || strings.HasPrefix(s.Branch, "Initial commit on ")
	for _, record := range strings.Split(records, "\x00") {
		if len(record) < 4 {
			continue
		}
		if (File{Code: record[:2]}).Conflicted() {
			s.Conflicts++
			s.Files = append(s.Files, File{record[:2], record[3:]})
			continue
		}
		x, y := record[0], record[1]
		staged := x != ' ' && x != '?'
		changed := y != ' '
		if staged {
			s.StagedCount++
		}
		if changed {
			s.ChangedCount++
		}
		s.Files = append(s.Files, File{record[:2], record[3:]})
	}
	return s
}

// ForView filters a status snapshot without rescanning the repository.
func (s Snapshot) ForView(v View, selected string) Snapshot {
	files := s.Files
	s.Files = nil
	for _, file := range files {
		x, y := file.Code[0], file.Code[1]
		if file.Conflicted() && v != Conflicts {
			continue
		}
		if v == Conflicts && file.Conflicted() || v == Changes && y != ' ' || v == Staged && x != ' ' && x != '?' {
			s.Files = append(s.Files, file)
			if file.Path == selected {
				s.Selected = selected
			}
		}
	}
	if s.Selected == "" && len(s.Files) > 0 {
		s.Selected = s.Files[0].Path
	}
	return s
}

func Read(ctx context.Context, dir string, v View, selected string) Snapshot {
	s := ReadStatus(ctx, dir).ForView(v, selected)
	if s.Root == "" {
		return s
	}
	var err error
	if v == History {
		if s.Initial {
			s.Preview = "No commits yet."
		} else {
			s.Preview, err = run(ctx, s.Root, "log", "-60", "--oneline", "--decorate")
		}
	} else if len(s.Files) > 0 {
		if s.Selected == "" {
			s.Selected = s.Files[0].Path
		}
		s.Preview = Preview(ctx, s, v)
	} else if v == Staged {
		s.Preview = "No staged changes. Check files in Changes and click Stage selected."
	} else {
		s.Preview = "No unstaged changes."
	}
	if err != nil {
		s.Preview = err.Error()
	}
	return s
}

func Preview(ctx context.Context, s Snapshot, v View) string {
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=dirty"}
	if v == Staged {
		args = append(args, "--cached")
	}
	args = append(args, "--")
	for _, f := range s.Files {
		if f.Path == s.Selected && f.Code == "??" {
			args = []string{"diff", "--no-index", "--no-ext-diff", "--no-textconv", "--", "/dev/null"}
			break
		}
	}
	out, err := run(ctx, s.Root, append(args, s.Selected)...)
	if err != nil {
		return err.Error()
	}
	if out == "" {
		return "No text changes to display."
	}
	return out
}

func Toggle(ctx context.Context, s Snapshot, v View, paths []string) error {
	if len(paths) == 0 || v == History {
		return fmt.Errorf("Select a file first")
	}
	args := []string{"add"}
	if v == Staged {
		args = []string{"restore", "--staged"}
		if s.Initial {
			args = []string{"rm", "--cached"}
		}
	}
	// Pass literal paths over stdin so large selections fit on Windows.
	args = append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
	_, err := runInput(ctx, s.Root, strings.Join(paths, "\x00")+"\x00", args...)
	return err
}

var ErrNothingStaged = errors.New("No staged changes to commit.")

func Commit(ctx context.Context, root, message string) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("Enter a commit message")
	}
	staged, err := run(ctx, root, "diff", "--cached", "--name-only", "--no-renames", "--ita-invisible-in-index", "--ignore-submodules=none", "-z", "--")
	if err != nil {
		return err
	}
	if staged == "" {
		return ErrNothingStaged
	}
	_, err = run(ctx, root, "commit", "-m", message)
	return err
}

func Root(ctx context.Context, dir string) (string, error) {
	out, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "", fmt.Errorf("Choose a folder inside a Git repository.")
		}
		return "", err
	}
	return filepath.FromSlash(strings.TrimSuffix(out, "\n")), nil
}
