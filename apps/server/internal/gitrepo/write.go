package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Writes change a repository. They run the user's git as his own terminal would:
// his global and the repository's config apply, including filters (git-lfs) and, for
// a commit, hooks. That is what he expects from "stage" and "commit"; it is also why
// writes are behind settings.git_write_enabled. What stays off: the pager, prompts,
// network transports, colour, and optional locks of reads.

// writeFlags go before every write subcommand. Local writes need no transport; the
// network commands add networkFlags (no ext:: or fd:: remotes).
var writeFlags = []string{
	"--no-pager",
	"--literal-pathspecs",
	"-c", "core.pager=cat",
	"-c", "core.fsmonitor=false", // a daemon is not needed for one stage; it is a program from config
	"-c", "core.quotePath=false",
	"-c", "color.ui=false",
	"-c", "advice.detachedHead=false",
}

// ErrNotChanged is a path that is not in the right list of changes for the action
// (staging a file that has no unstaged change, discarding an unknown path ...).
var ErrNotChanged = errors.New("this file has no such change")

// ErrNothingStaged is a commit with nothing staged (and no amend).
var ErrNothingStaged = errors.New("nothing is staged")

// ErrEmptyMessage is a commit without a message.
var ErrEmptyMessage = errors.New("the commit message is empty")

// write runs a git command that changes dir. stdin may be nil. path is the PATH it
// runs with ("" = the server's).
func (g Git) write(ctx context.Context, dir, path string, stdin []byte, args ...string) ([]byte, error) {
	bin, err := g.bin()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	flags := writeFlags
	if len(args) > 0 && args[0] == "stash" {
		// `stash push -u` finds untracked files with the pathspec ":/", which
		// --literal-pathspecs reads as a file named ":/": they would stay behind.
		// No stash command here takes a path from the client.
		flags = slices.DeleteFunc(slices.Clone(writeFlags), func(s string) bool { return s == "--literal-pathspecs" })
	}
	argv := append(append(append([]string{"-C", dir}, flags...), localFlags...), args...)
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Env = withPath(env(), path)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, &Error{Args: args, Code: ee.ExitCode(), Stderr: firstLines(stderr.String(), 6)}
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: %w", args[0], ctx.Err())
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

func withPath(env []string, path string) []string {
	if path == "" {
		return env
	}
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "PATH=") {
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+path)
}

// firstLines keeps the first n non-empty lines (git explains a refusal on stderr).
func firstLines(s string, n int) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
		if len(out) == n {
			break
		}
	}
	return strings.Join(out, "\n")
}

// hasHead reports whether the repository has a first commit.
func (g Git) hasHead(ctx context.Context, dir string) bool {
	_, err := g.read(ctx, dir, nil, []string{"rev-parse", "--verify", "--quiet", "HEAD^{commit}"})
	return err == nil
}

// pick checks that every path is in one of the given lists and returns the paths to
// pass to git (a rename also names its old path).
func pick(paths []string, lists ...[]FileChange) ([]string, error) {
	if len(paths) == 0 {
		return nil, ErrNotChanged
	}
	byPath := map[string]FileChange{}
	for _, l := range lists {
		for _, f := range l {
			byPath[f.Path] = f
		}
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range paths {
		if !validPath(p) {
			return nil, ErrBadName
		}
		f, ok := byPath[p]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrNotChanged, p)
		}
		add(f.Path)
		if f.Orig != "" {
			add(f.Orig)
		}
	}
	return out, nil
}

// Stage adds paths to the index (all = every change, including untracked files).
// Staging a conflicted file marks it resolved, as `git add` does.
func (s *Service) Stage(ctx context.Context, f Found, paths []string, all bool) error {
	path := s.userPath(ctx)
	if all {
		_, err := s.Git.write(ctx, f.Dir, path, nil, "add", "-A")
		return err
	}
	ch, err := s.Changes(ctx, f)
	if err != nil {
		return err
	}
	list, err := pick(paths, ch.Unstaged, ch.Untracked, ch.Conflicts)
	if err != nil {
		return err
	}
	_, err = s.Git.write(ctx, f.Dir, path, nil, append([]string{"add", "-A", "--"}, list...)...)
	return err
}

// Unstage takes paths out of the index, keeping the working tree (all = everything).
func (s *Service) Unstage(ctx context.Context, f Found, paths []string, all bool) error {
	path := s.userPath(ctx)
	head := s.Git.hasHead(ctx, f.Dir)
	var list []string
	if all {
		list = []string{"."}
	} else {
		ch, err := s.Changes(ctx, f)
		if err != nil {
			return err
		}
		if list, err = pick(paths, ch.Staged); err != nil {
			return err
		}
	}
	args := []string{"restore", "--staged", "--"}
	if !head {
		// before the first commit there is nothing to restore from: drop from the index
		args = []string{"rm", "-r", "-q", "--cached", "--"}
	}
	_, err := s.Git.write(ctx, f.Dir, path, nil, append(args, list...)...)
	return err
}

// Discard throws away working-tree changes: a tracked file goes back to its staged
// (or committed) content, an untracked file is deleted. It cannot be undone.
func (s *Service) Discard(ctx context.Context, f Found, paths []string) error {
	ch, err := s.Changes(ctx, f)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return ErrNotChanged
	}
	unstaged, untracked := byPath(ch.Unstaged), byPath(ch.Untracked)
	var tracked, gone []string
	for _, p := range paths {
		if !validPath(p) {
			return ErrBadName
		}
		switch {
		case unstaged[p] != nil:
			tracked = append(tracked, p)
		case untracked[p] != nil:
			gone = append(gone, p)
		default:
			return fmt.Errorf("%w: %s", ErrNotChanged, p)
		}
	}
	path := s.userPath(ctx)
	if len(tracked) > 0 {
		if _, err := s.Git.write(ctx, f.Dir, path, nil, append([]string{"restore", "--worktree", "--"}, tracked...)...); err != nil {
			return err
		}
	}
	if len(gone) > 0 {
		if _, err := s.Git.write(ctx, f.Dir, path, nil, append([]string{"clean", "-f", "-q", "--"}, gone...)...); err != nil {
			return err
		}
	}
	return nil
}

func byPath(list []FileChange) map[string]*FileChange {
	m := make(map[string]*FileChange, len(list))
	for i := range list {
		m[list[i].Path] = &list[i]
	}
	return m
}

// HunkAction is what to do with one hunk.
type HunkAction string

const (
	HunkStage   HunkAction = "stage"   // from the unstaged diff into the index
	HunkUnstage HunkAction = "unstage" // from the staged diff back out of the index
	HunkDiscard HunkAction = "discard" // from the unstaged diff out of the working tree
)

// Hunk applies one hunk of a file's diff. digest is Digest() of the diff the client
// showed: if the file changed since, nothing is applied (ErrStale).
func (s *Service) Hunk(ctx context.Context, f Found, file string, index int, digest string, action HunkAction) error {
	kind := DiffUnstaged
	if action == HunkUnstage {
		kind = DiffStaged
	}
	d, err := s.Git.FileDiff(ctx, f.Dir, kind, file, "", "", 3)
	if err != nil {
		return err
	}
	if d.Truncated || Digest(d.Patch) != digest {
		return ErrStale
	}
	p, err := hunkPatch(d.Patch, index)
	if err != nil {
		return err
	}
	args := []string{"apply", "--whitespace=nowarn"}
	switch action {
	case HunkStage:
		args = append(args, "--cached")
	case HunkUnstage:
		args = append(args, "--cached", "-R")
	case HunkDiscard:
		args = append(args, "-R")
	default:
		return ErrBadName
	}
	_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), []byte(p), append(args, "-")...)
	return err
}

// Identity is who commits are made as (user.name and user.email as git resolves
// them for this repository), and where the name came from.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	// Scope: global, local (this repository), system, or "" when not set.
	Scope string `json:"scope"`
}

// Identity reads the commit identity of a repository.
func (g Git) Identity(ctx context.Context, dir string) Identity {
	var id Identity
	if out, err := g.read(ctx, dir, nil, []string{"config", "--show-scope", "--get", "user.name"}, 1); err == nil {
		scope, name, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
		id.Name, id.Scope = name, scope
	}
	if out, err := g.read(ctx, dir, nil, []string{"config", "--get", "user.email"}, 1); err == nil {
		id.Email = strings.TrimSpace(string(out))
	}
	return id
}

// CommitCommand is what CommitSpec builds: a git command to run in a terminal (hooks
// print as they go and may ask for a passphrase), plus the message file to delete
// once it ended.
type CommitCommand struct {
	Argv        []string
	Dir         string
	Env         []string
	MessageFile string
	Display     string
}

// maxMessage bounds a commit message.
const maxMessage = 64 << 10

// CommitSpec checks a commit can be made and prepares it. The message goes through a
// file (never the command line); with amend and an empty message the old one is kept.
func (s *Service) CommitSpec(ctx context.Context, f Found, message string, amend bool) (CommitCommand, error) {
	message = strings.TrimRight(message, " \t\r\n")
	if len(message) > maxMessage {
		return CommitCommand{}, ErrBadName
	}
	if strings.TrimSpace(message) == "" && !amend {
		return CommitCommand{}, ErrEmptyMessage
	}
	ch, err := s.Changes(ctx, f)
	if err != nil {
		return CommitCommand{}, err
	}
	if len(ch.Conflicts) > 0 {
		return CommitCommand{}, ErrConflicts
	}
	if len(ch.Staged) == 0 && !amend {
		return CommitCommand{}, ErrNothingStaged
	}
	if amend && !s.Git.hasHead(ctx, f.Dir) {
		return CommitCommand{}, ErrNoCommitToAmend
	}
	if id := s.Git.Identity(ctx, f.Dir); id.Name == "" || id.Email == "" {
		return CommitCommand{}, ErrNoIdentity
	}
	bin, err := s.Git.bin()
	if err != nil {
		return CommitCommand{}, err
	}
	argv := append(append([]string{bin, "-C", f.Dir}, writeFlags...), localFlags...)
	argv = append(argv, "commit", "--cleanup=strip")
	display := "git commit"
	var file string
	if strings.TrimSpace(message) == "" {
		argv = append(argv, "--no-edit")
	} else {
		tmp, err := os.CreateTemp("", "dockduck-commit-*.txt")
		if err != nil {
			return CommitCommand{}, err
		}
		_, werr := tmp.WriteString(message + "\n")
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			_ = os.Remove(tmp.Name())
			return CommitCommand{}, errors.Join(werr, cerr)
		}
		file = tmp.Name()
		argv = append(argv, "-F", file)
	}
	if amend {
		argv = append(argv, "--amend")
		display += " --amend"
	}
	// the user's own environment for hooks (node, php ...), never an editor or a pager
	e := commitEnv(os.Environ(), s.userPath(ctx))
	return CommitCommand{Argv: argv, Dir: f.Dir, Env: e, MessageFile: file, Display: display}, nil
}

// ErrConflicts is a commit while files still have merge conflicts.
var ErrConflicts = errors.New("resolve the conflicts first")

// ErrNoIdentity is a commit without user.name/user.email: git would refuse it.
var ErrNoIdentity = errors.New("git does not know who you are: set user.name and user.email (git config --global user.name \"Your Name\")")

// ErrNoCommitToAmend is an amend in a repository without commits.
var ErrNoCommitToAmend = errors.New("there is no commit to amend")

// serviceVars are the service manager's variables: a hook must not inherit them.
var serviceVars = map[string]bool{
	"INVOCATION_ID": true, "JOURNAL_STREAM": true, "NOTIFY_SOCKET": true, "MAINPID": true,
	"LISTEN_PID": true, "LISTEN_FDS": true, "LISTEN_FDNAMES": true, "WATCHDOG_PID": true,
	"WATCHDOG_USEC": true, "SYSTEMD_EXEC_PID": true, "MANAGERPID": true,
	"CREDENTIALS_DIRECTORY": true, "DOCKDUCK_RUN": true,
}

func commitEnv(base []string, path string) []string {
	out := make([]string, 0, len(base)+8)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if serviceVars[k] || (strings.HasPrefix(k, "GIT_") && !keepEnv[k]) {
			continue
		}
		switch k {
		case "PATH", "TERM", "COLORTERM", "EDITOR", "VISUAL", "PAGER":
			continue
		}
		out = append(out, kv)
	}
	if path == "" {
		path = os.Getenv("PATH")
	}
	return append(out, "PATH="+path, "TERM=xterm-256color", "COLORTERM=truecolor",
		"GIT_EDITOR=true", "GIT_PAGER=cat", "PAGER=cat", "GIT_TERMINAL_PROMPT=0")
}

// userPath is the PATH writes run with: the user's login-shell PATH when the server
// was given one (hooks call node, php ...), else the server's.
func (s *Service) userPath(ctx context.Context) string {
	if s.Path != nil {
		return s.Path(ctx)
	}
	return ""
}
