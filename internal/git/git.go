package git

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"sort"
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

type output struct {
	strings.Builder
	maxBytes int
}

func (b *output) Write(p []byte) (int, error) {
	n := len(p)
	if left := max(limit, b.maxBytes) + 1 - b.Len(); len(p) > left {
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
	if index, ok := ctx.Value(temporaryIndexKey{}).(string); ok {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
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
	// Porcelain v2 includes object IDs and modes for every tracked path.
	if len(args) > 1 && args[0] == "status" && args[1] == "--porcelain=v2" {
		out.maxBytes = 8 << 20
	}
	if err := runTo(ctx, dir, input, &out, args...); err != nil {
		return "", err
	}
	s := out.String()
	if len(s) > max(limit, out.maxBytes) {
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

func (s Snapshot) SameModules(other Snapshot) bool { return maps.Equal(s.modules, other.modules) }
func (s Snapshot) IsModule(name string) bool       { return s.modules[name] != "" }
func (s Snapshot) ModuleNames() []string {
	names := make([]string, 0, len(s.modules))
	for name := range s.modules {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func (s Snapshot) ModuleEdits(name string) bool {
	flags := s.modules[name]
	return len(flags) == 4 && flags[2:] != ".."
}
func (s Snapshot) ModulePointer(name string) bool {
	flags := s.modules[name]
	return len(flags) == 4 && flags[1] == 'C'
}
func (s Snapshot) LocalEditsOnly(name string) bool {
	return s.ModuleEdits(name) && !s.ModulePointer(name)
}

type Snapshot struct {
	modules                                map[string]string
	Head                                   string
	indexHash                              [32]byte
	LocalCount                             int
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

func ReadWorkspace(ctx context.Context, dir string) Snapshot {
	root, err := Root(ctx, dir)
	if err != nil {
		return Snapshot{Branch: "No repository", Error: err.Error()}
	}
	return ReadWorkspaceAtRoot(ctx, root)
}

func ReadWorkspaceAtRoot(ctx context.Context, root string) Snapshot {
	return readStatus(ctx, root, "none")
}
func ReadStatusAtRoot(ctx context.Context, root string) Snapshot {
	return readStatus(ctx, root, "dirty")
}

func readStatus(ctx context.Context, root, ignore string) Snapshot {
	// The parent tracks a submodule's commit. Its working files belong to the submodule.
	state, err := run(ctx, root, "status", "--porcelain=v2", "-z", "--branch", "--ahead-behind", "--no-renames", "--untracked-files=all", "--ignore-submodules="+ignore)
	if err != nil {
		return Snapshot{Error: err.Error()}
	}
	s := Snapshot{Root: root, Operation: operationAt(root)}
	index := sha256.New()
	var upstream string
	var divergence bool
	for record := range strings.SplitSeq(state, "\x00") {
		if record == "" {
			continue
		}
		if strings.HasPrefix(record, "# ") {
			key, val, _ := strings.Cut(record[2:], " ")
			switch key {
			case "branch.oid":
				s.Head = val
				s.Initial = val == "(initial)"
			case "branch.head":
				s.Branch = val
			case "branch.upstream":
				upstream = val
			case "branch.ab":
				ahead, behind, _ := strings.Cut(val, " ")
				s.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ahead, "+"))
				s.Behind, _ = strconv.Atoi(strings.TrimPrefix(behind, "-"))
				divergence = true
			}
			continue
		}
		// --no-renames leaves ordinary, unmerged and untracked records.
		// Split only the fixed prefix so whitespace in paths is preserved.
		switch record[0] {
		case '?':
			record = "?? " + record[2:]
		case '1', 'u':
			n := 9
			if record[0] == 'u' {
				n = 11
			}
			fields := strings.SplitN(record, " ", n)
			if len(fields) != n || len(fields[1]) != 2 {
				return Snapshot{Error: "Invalid Git status entry."}
			}
			if strings.HasPrefix(fields[2], "S") && record[0] == '1' && fields[4] == "160000" && fields[5] == "160000" {
				if s.modules == nil {
					s.modules = make(map[string]string)
				}
				s.modules[fields[n-1]] = fields[2]
			}
			code := strings.ReplaceAll(fields[1], ".", " ")
			if code[0] != ' ' {
				io.WriteString(index, record+"\x00")
			}
			record = code + " " + fields[n-1]
		default:
			return Snapshot{Error: "Unexpected Git status entry."}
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
	copy(s.indexHash[:], index.Sum(nil))
	switch {
	case s.Initial:
		s.Branch = "No commits yet on " + s.Branch
	case s.Branch == "(detached)":
		s.Branch = "HEAD (no branch)"
	case upstream != "":
		s.Branch += "..." + upstream
		var parts []string
		if !divergence {
			parts = append(parts, "gone")
		}
		if s.Ahead > 0 {
			parts = append(parts, fmt.Sprintf("ahead %d", s.Ahead))
		}
		if s.Behind > 0 {
			parts = append(parts, fmt.Sprintf("behind %d", s.Behind))
		}
		if len(parts) > 0 {
			s.Branch += " [" + strings.Join(parts, ", ") + "]"
		}
	}
	return s
}

var ErrStaleRepository = errors.New("Repository state changed. Review the refreshed branch and staged files, then try again.")

func (s Snapshot) SameIndex(other Snapshot) bool { return s.indexHash == other.indexHash }

func (s Snapshot) Validate(ctx context.Context) error {
	if s.Root == "" || s.Head == "" {
		return ErrStaleRepository
	}
	current := ReadWorkspace(ctx, s.Root)
	if current.Error != "" {
		return fmt.Errorf("Could not verify repository state: %s", current.Error)
	}
	if current.Root != s.Root || current.Branch != s.Branch || current.Head != s.Head || current.Operation != s.Operation || current.indexHash != s.indexHash {
		return ErrStaleRepository
	}
	return nil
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
	if v == Changes && s.ModuleEdits(s.Selected) {
		info := "Local edits inside this submodule. Right-click to stash or discard them."
		if out == "" {
			return info
		}
		return info + "\n\n" + out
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
