package git

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type View int

const (
	Changes View = iota
	Staged
	History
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
	cmd := exec.CommandContext(ctx, "git", append([]string{"--literal-pathspecs", "--no-pager", "--no-optional-locks", "-c", "color.ui=false", "-c", "core.quotePath=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "LANGUAGE=en", "GIT_TERMINAL_PROMPT=0")
	hide(cmd)
	var out, stderr output
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && !(len(args) > 1 && args[1] == "--no-index" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 1) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w %s", err, strings.TrimSpace(stderr.String()))
	}
	s := out.String()
	if len(s) > limit {
		if args[0] == "status" {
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
	Root, Branch, Preview, Selected, Error string
	Files                                  []File
	StagedCount, ChangedCount              int
	Initial                                bool
}

func Read(ctx context.Context, dir string, v View, selected string) Snapshot {
	root, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Snapshot{Branch: "No repository", Error: err.Error()}
	}
	root = filepath.FromSlash(strings.TrimSuffix(root, "\n"))
	state, err := run(ctx, root, "status", "--porcelain=v1", "-z", "--branch", "--no-renames", "--untracked-files=all")
	if err != nil {
		return Snapshot{Error: err.Error()}
	}
	head, records, _ := strings.Cut(state, "\x00")
	s := Snapshot{Root: root, Branch: strings.TrimPrefix(head, "## ")}
	s.Initial = strings.HasPrefix(s.Branch, "No commits yet on ") || strings.HasPrefix(s.Branch, "Initial commit on ")
	for _, record := range strings.Split(records, "\x00") {
		if len(record) < 4 {
			continue
		}
		x, y, path := record[0], record[1], record[3:]
		staged := x != ' ' && x != '?'
		changed := y != ' '
		if staged {
			s.StagedCount++
		}
		if changed {
			s.ChangedCount++
		}
		if v == Changes && changed || v == Staged && staged {
			s.Files = append(s.Files, File{record[:2], path})
			if path == selected {
				s.Selected = path
			}
		}
	}
	if v == History {
		if s.Initial {
			s.Preview = "No commits yet."
		} else {
			s.Preview, err = run(ctx, root, "log", "-60", "--oneline", "--decorate")
		}
	} else if len(s.Files) > 0 {
		if s.Selected == "" {
			s.Selected = s.Files[0].Path
		}
		args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-renames"}
		if v == Staged {
			args = append(args, "--cached")
		}
		for _, f := range s.Files {
			if f.Path == s.Selected && f.Code == "??" {
				args = []string{"diff", "--no-index", "--no-ext-diff", "--no-textconv", "--", "/dev/null"}
			}
		}
		if args[1] != "--no-index" {
			args = append(args, "--")
		}
		s.Preview, err = run(ctx, root, append(args, s.Selected)...)
		if s.Preview == "" {
			s.Preview = "No text changes to display."
		}
	} else if v == Staged {
		s.Preview = "No staged changes. Select a file in Changes and click Stage file."
	} else {
		s.Preview = "No unstaged changes."
	}
	if err != nil {
		s.Preview = err.Error()
	}
	return s
}

func Toggle(ctx context.Context, s Snapshot, v View) error {
	if s.Selected == "" || v == History {
		return fmt.Errorf("Select a file first")
	}
	args := []string{"add", "--", s.Selected}
	if v == Staged {
		args = []string{"restore", "--staged", "--", s.Selected}
		if s.Initial {
			args = []string{"rm", "--cached", "--", s.Selected}
		}
	}
	_, err := run(ctx, s.Root, args...)
	return err
}

func Commit(ctx context.Context, root, message string) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return fmt.Errorf("Enter a commit message")
	}
	_, err := run(ctx, root, "commit", "-m", message)
	return err
}
