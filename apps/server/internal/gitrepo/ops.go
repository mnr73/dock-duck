package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Everyday commands (phase 20). Quick ones (checkout, branch, stash, abort) run here
// and answer when done; long or talkative ones (fetch, pull, push, merge, rebase,
// continue, a shell) are built as a command for a terminal session, where ssh can ask
// for a passphrase and hooks print as they go.

var (
	// ErrDirty is a checkout with uncommitted changes and no choice what to do with them.
	ErrDirty = errors.New("you have uncommitted changes")
	// ErrNotMerged is deleting a branch whose commits are not merged anywhere.
	ErrNotMerged = errors.New("this branch has commits that are not merged")
	// ErrNoUpstream is a pull on a branch without an upstream.
	ErrNoUpstream = errors.New("this branch has no upstream to pull from")
	// ErrNoRemote is a push or fetch in a repository without a remote.
	ErrNoRemote = errors.New("this repository has no remote")
	// ErrDetached is a pull or push with a detached HEAD.
	ErrDetached = errors.New("HEAD is detached: check out a branch first")
	// ErrNothingInProgress is continue/abort with no merge, rebase or cherry-pick going on.
	ErrNothingInProgress = errors.New("no merge or rebase is in progress")
	// ErrBranchExists is creating or renaming to a name that is taken.
	ErrBranchExists = errors.New("a branch with this name already exists")
)

// validBranch checks a new branch name the way git does.
func (g Git) validBranch(ctx context.Context, dir, name string) bool {
	if !validRev(name) || strings.HasPrefix(name, "refs/") || name == "HEAD" || hashRe.MatchString(name) {
		return false
	}
	_, err := g.read(ctx, dir, nil, []string{"check-ref-format", "--branch", name})
	return err == nil
}

// isCommit: hash names a commit in the repository.
func (g Git) isCommit(ctx context.Context, dir, hash string) bool {
	out, err := g.read(ctx, dir, nil, []string{"cat-file", "-t", "--end-of-options", hash})
	return err == nil && strings.TrimSpace(string(out)) == "commit"
}

func (g Git) refExists(ctx context.Context, dir, ref string) bool {
	_, err := g.read(ctx, dir, nil, []string{"show-ref", "--verify", "--quiet", ref})
	return err == nil
}

func (g Git) dirty(ch Changes) bool {
	return len(ch.Staged)+len(ch.Unstaged)+len(ch.Conflicts) > 0
}

// CheckoutOptions say what to check out and what to do with uncommitted changes.
type CheckoutOptions struct {
	// Branch is a local branch, a remote branch ("origin/feat", checked out as a new
	// local branch tracking it) or, with Detach, any commit.
	Branch string `json:"branch"`
	Detach bool   `json:"detach"`
	// Stash saves uncommitted changes first (they stay in the stash list); Carry lets
	// git take them along when they do not conflict. Neither: refused with ErrDirty.
	Stash bool `json:"stash"`
	Carry bool `json:"carry"`
}

// Checkout switches branches.
func (s *Service) Checkout(ctx context.Context, f Found, o CheckoutOptions) error {
	if !validRev(o.Branch) {
		return ErrBadName
	}
	ch, err := s.Changes(ctx, f)
	if err != nil {
		return err
	}
	if len(ch.Conflicts) > 0 {
		return ErrConflicts
	}
	path := s.userPath(ctx)
	if s.Git.dirty(ch) && !o.Carry {
		if !o.Stash {
			return ErrDirty
		}
		msg := "DockDuck: before switching to " + o.Branch
		if _, err := s.Git.write(ctx, f.Dir, path, nil, "stash", "push", "-m", msg); err != nil {
			return err
		}
	}
	var args []string
	switch {
	case o.Detach:
		args = []string{"switch", "--detach", "--end-of-options", o.Branch}
	case s.Git.refExists(ctx, f.Dir, "refs/heads/"+o.Branch):
		args = []string{"switch", "--end-of-options", o.Branch}
	case s.Git.refExists(ctx, f.Dir, "refs/remotes/"+o.Branch):
		local := o.Branch[strings.IndexByte(o.Branch, '/')+1:]
		if s.Git.refExists(ctx, f.Dir, "refs/heads/"+local) {
			// the local twin exists: switch to it rather than fail on "already exists"
			args = []string{"switch", "--end-of-options", local}
		} else {
			args = []string{"switch", "--create", local, "--track", "--end-of-options", o.Branch}
		}
	default:
		return fmt.Errorf("%w: %s", ErrBadName, o.Branch)
	}
	_, err = s.Git.write(ctx, f.Dir, path, nil, args...)
	return err
}

// CreateBranch makes a branch at from ("" = HEAD), optionally checking it out.
func (s *Service) CreateBranch(ctx context.Context, f Found, name, from string, checkout bool) error {
	if !s.Git.validBranch(ctx, f.Dir, name) {
		return ErrBadName
	}
	if from == "" {
		from = "HEAD"
	}
	if !validRev(from) {
		return ErrBadName
	}
	if s.Git.refExists(ctx, f.Dir, "refs/heads/"+name) {
		return ErrBranchExists
	}
	path := s.userPath(ctx)
	if checkout {
		ch, err := s.Changes(ctx, f)
		if err != nil {
			return err
		}
		if len(ch.Conflicts) > 0 {
			return ErrConflicts
		}
		// a new branch at HEAD keeps the changes as they are; elsewhere git checks
		_, err = s.Git.write(ctx, f.Dir, path, nil, "switch", "--no-track", "--create", name, "--end-of-options", from)
		return err
	}
	_, err := s.Git.write(ctx, f.Dir, path, nil, "branch", "--no-track", "--end-of-options", name, from)
	return err
}

// RenameBranch renames a local branch.
func (s *Service) RenameBranch(ctx context.Context, f Found, from, to string) error {
	if !validRev(from) || !s.Git.validBranch(ctx, f.Dir, to) {
		return ErrBadName
	}
	if !s.Git.refExists(ctx, f.Dir, "refs/heads/"+from) {
		return fmt.Errorf("%w: %s", ErrBadName, from)
	}
	if s.Git.refExists(ctx, f.Dir, "refs/heads/"+to) {
		return ErrBranchExists
	}
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "branch", "-m", "--end-of-options", from, to)
	return err
}

// DeleteBranch deletes a local branch. One that is not merged needs force, and the
// caller must have made the user type its name.
func (s *Service) DeleteBranch(ctx context.Context, f Found, name string, force bool) error {
	if !validRev(name) || !s.Git.refExists(ctx, f.Dir, "refs/heads/"+name) {
		return ErrBadName
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "branch", flag, "--end-of-options", name)
	var ge *Error
	if errors.As(err, &ge) && strings.Contains(ge.Stderr, "not fully merged") {
		return ErrNotMerged
	}
	return err
}

// stashRef checks that stash@{index} is still the stash the user saw (hash), so an
// action never hits a neighbour after the list moved.
func (s *Service) stashRef(ctx context.Context, f Found, index int, hash string) (string, error) {
	if index < 0 || index > 10000 || !hashRe.MatchString(hash) {
		return "", ErrBadName
	}
	ref := "stash@{" + strconv.Itoa(index) + "}"
	out, err := s.Git.read(ctx, f.Dir, nil, []string{"rev-parse", "--verify", "--quiet", ref}, 1)
	if err != nil {
		return "", err
	}
	if got := strings.TrimSpace(string(out)); got == "" || !strings.HasPrefix(got, hash) {
		return "", ErrStale
	}
	return ref, nil
}

// StashSave stashes the working tree (and untracked files when asked).
func (s *Service) StashSave(ctx context.Context, f Found, message string, untracked bool) error {
	if len(message) > 500 || strings.ContainsAny(message, "\x00\n") {
		return ErrBadName
	}
	ch, err := s.Changes(ctx, f)
	if err != nil {
		return err
	}
	if !s.Git.dirty(ch) && !(untracked && len(ch.Untracked) > 0) {
		return ErrNotChanged
	}
	args := []string{"stash", "push"}
	if untracked {
		args = append(args, "--include-untracked")
	}
	if message = strings.TrimSpace(message); message != "" {
		args = append(args, "-m", message)
	}
	_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, args...)
	return err
}

// StashAction is apply, pop or drop.
func (s *Service) StashAction(ctx context.Context, f Found, action string, index int, hash string) error {
	if action != "apply" && action != "pop" && action != "drop" {
		return ErrBadName
	}
	ref, err := s.stashRef(ctx, f, index, hash)
	if err != nil {
		return err
	}
	args := []string{"stash", action}
	if action != "drop" {
		args = append(args, "--index")
	}
	_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, append(args, ref)...)
	var ge *Error
	if errors.As(err, &ge) && action != "drop" && strings.Contains(ge.Stderr, "--index") {
		// the staged part cannot be restored as staged: apply it as plain changes
		_, err = s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "stash", action, ref)
	}
	return err
}

// Abort ends a merge, rebase, cherry-pick or revert in progress, back to before it.
func (s *Service) Abort(ctx context.Context, f Found) error {
	p := progress(gitDir(f.Dir))
	if p == nil {
		return ErrNothingInProgress
	}
	var args []string
	switch p.Kind {
	case "rebase":
		args = []string{"rebase", "--abort"}
	case "merge":
		args = []string{"merge", "--abort"}
	case "cherry-pick":
		args = []string{"cherry-pick", "--abort"}
	case "revert":
		args = []string{"revert", "--abort"}
	case "am":
		args = []string{"am", "--abort"}
	default:
		return ErrNothingInProgress
	}
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, args...)
	return err
}

// pickRemote is the remote a push goes to: the one named (it must exist), else
// origin, else the only remote.
func (s *Service) pickRemote(ctx context.Context, f Found, want string) (string, error) {
	rs, err := s.remotes(ctx, f)
	if err != nil {
		return "", err
	}
	switch {
	case want != "" && !slices.Contains(rs, want):
		return "", ErrBadName
	case want != "":
		return want, nil
	case slices.Contains(rs, "origin"):
		return "origin", nil
	case len(rs) == 1:
		return rs[0], nil
	}
	return "", ErrNoRemote
}

// validTag checks a tag name the way git does (and refuses anything that could be
// read as an option or a revision expression).
func (g Git) validTag(ctx context.Context, dir, name string) bool {
	if !validRev(name) || strings.HasPrefix(name, "refs/") || name == "HEAD" || len(name) > 200 {
		return false
	}
	_, err := g.read(ctx, dir, nil, []string{"check-ref-format", "refs/tags/" + name})
	return err == nil
}

// ErrTagExists: a tag with this name is already there.
var ErrTagExists = errors.New("a tag with this name already exists")

// CreateTag makes a tag at a commit (whole hash, or "" = HEAD). With a message the
// tag is annotated (what --follow-tags pushes), otherwise lightweight.
func (s *Service) CreateTag(ctx context.Context, f Found, name, at, message string) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	if !s.Git.validTag(ctx, f.Dir, name) {
		return ErrBadName
	}
	if at == "" {
		at = "HEAD"
	} else if !fullHash(at) || !s.Git.isCommit(ctx, f.Dir, at) {
		return ErrBadName
	}
	if s.Git.refExists(ctx, f.Dir, "refs/tags/"+name) {
		return ErrTagExists
	}
	message = strings.TrimSpace(message)
	if len(message) > maxMessage || strings.ContainsRune(message, 0) {
		return ErrBadName
	}
	args := []string{"tag"}
	if message != "" {
		// an annotated tag records a tagger, like a commit records a committer
		if id := s.Git.Identity(ctx, f.Dir); id.Name == "" || id.Email == "" {
			return ErrNoIdentity
		}
		// the message as its own argument; git reads it, never a shell
		args = append(args, "-a", "-m", message)
	}
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, append(args, "--end-of-options", name, at)...)
	return err
}

// DeleteTag removes a local tag. The caller sends the name typed back.
func (s *Service) DeleteTag(ctx context.Context, f Found, name string) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	if !s.Git.validTag(ctx, f.Dir, name) || !s.Git.refExists(ctx, f.Dir, "refs/tags/"+name) {
		return ErrBadName
	}
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "tag", "-d", "--end-of-options", name)
	return err
}

// fullHash: a commit named by its whole hash (sha1 or sha256), the way the history
// panel sends it, so a ref name can never be taken for something else.
func fullHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ErrConfirm: a hard reset needs the short hash typed back.
var ErrConfirm = errors.New("type the commit's short hash to confirm")

// Reset moves the current branch to a commit. mode is soft, mixed or hard; hard
// throws away uncommitted changes, so the caller must send the commit's first 7
// characters as confirm.
func (s *Service) Reset(ctx context.Context, f Found, sha, mode, confirm string) error {
	if !owned(f.Dir) {
		return ErrNotOwned
	}
	if !fullHash(sha) || !s.Git.isCommit(ctx, f.Dir, sha) {
		return ErrBadName
	}
	switch mode {
	case "soft", "mixed":
	case "hard":
		if confirm != sha[:7] {
			return ErrConfirm
		}
	default:
		return ErrBadName
	}
	if p := progress(gitDir(f.Dir)); p != nil {
		return ErrConflicts
	}
	// no --end-of-options: git reset before 2.46 refuses it, and sha is a checked
	// hex hash, which cannot look like an option
	_, err := s.Git.write(ctx, f.Dir, s.userPath(ctx), nil, "reset", "--"+mode, "-q", sha)
	return err
}

// ---- long commands: built for a terminal session ----

// Op names a long command.
type Op string

const (
	OpFetch    Op = "fetch"
	OpPull     Op = "pull"
	OpPush     Op = "push"
	OpMerge    Op = "merge"
	OpRebase   Op = "rebase"
	OpContinue Op = "continue"
	OpShell    Op = "shell"
	// one commit, by its full hash: they make a commit and may conflict, so they run
	// in a terminal like a merge (hooks and passphrase prompts included)
	OpCherryPick Op = "cherry-pick"
	OpRevert     Op = "revert"
	// OpPushTag pushes one tag; OpDeleteRemoteTag removes one from the remote.
	OpPushTag         Op = "push-tag"
	OpDeleteRemoteTag Op = "delete-remote-tag"
)

// OpOptions are the choices of a long command.
type OpOptions struct {
	// Rebase: pull with --rebase instead of --ff-only.
	Rebase bool `json:"rebase"`
	// Force: push --force-with-lease (the caller asked the user first).
	Force bool `json:"force"`
	// Rev: what to merge in or rebase onto.
	Rev string `json:"rev"`
	// Remote: for fetch ("" = all remotes) and a first push ("" = the only remote or origin).
	Remote string `json:"remote"`
	// FollowTags: push also sends the annotated tags of the commits it pushes.
	FollowTags bool `json:"follow_tags"`
	// Tag: push-tag pushes this one tag (to Remote, or origin / the only remote).
	Tag string `json:"tag"`
	// Mode of a merge: "" (git's default: fast-forward when it can), "ff-only",
	// "no-ff" (always a merge commit) or "squash" (the changes staged, no commit).
	Mode string `json:"mode"`
	// Message of a merge commit ("" = git's own "Merge branch …").
	Message string `json:"message"`
}

// networkFlags: no ext:: or fd:: transports, whatever the repository's config says.
var networkFlags = []string{"-c", "protocol.ext.allow=never", "-c", "protocol.fd.allow=never"}

// localFlags: a local command (stage, checkout, stash, merge of a local branch) must
// never reach a remote, e.g. to fetch missing objects of a partial clone.
var localFlags = []string{"-c", "protocol.allow=never"}

func (s *Service) remotes(ctx context.Context, f Found) ([]string, error) {
	out, err := s.Git.read(ctx, f.Dir, nil, []string{"remote"})
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// OpSpec builds a long command. Display is what the session tab shows.
func (s *Service) OpSpec(ctx context.Context, f Found, op Op, o OpOptions) (CommitCommand, error) {
	if !owned(f.Dir) {
		return CommitCommand{}, ErrNotOwned
	}
	bin, err := s.Git.bin()
	if err != nil {
		return CommitCommand{}, err
	}
	ov := s.One(ctx, f)
	env := commitEnv(os.Environ(), s.userPath(ctx))
	base := append([]string{bin, "-C", f.Dir}, writeFlags...)
	cmd := func(display string, network bool, args ...string) CommitCommand {
		argv := slices.Clone(base)
		e := env
		if !network {
			argv = append(argv, localFlags...)
		} else {
			argv = append(argv, networkFlags...)
			// the session is a terminal: let git ask for a username or token there
			e = slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return kv == "GIT_TERMINAL_PROMPT=0" })
		}
		return CommitCommand{Argv: append(argv, args...), Dir: f.Dir, Env: e, Display: display}
	}
	switch op {
	case OpFetch:
		rs, err := s.remotes(ctx, f)
		if err != nil {
			return CommitCommand{}, err
		}
		if len(rs) == 0 {
			return CommitCommand{}, ErrNoRemote
		}
		if o.Remote != "" {
			if !slices.Contains(rs, o.Remote) {
				return CommitCommand{}, ErrBadName
			}
			return cmd("git fetch "+o.Remote, true, "fetch", "--prune", "--end-of-options", o.Remote), nil
		}
		return cmd("git fetch --all", true, "fetch", "--all", "--prune"), nil
	case OpPull:
		if ov.Detached {
			return CommitCommand{}, ErrDetached
		}
		if ov.Upstream == "" || ov.UpstreamGone {
			return CommitCommand{}, ErrNoUpstream
		}
		if ov.Conflicts > 0 {
			return CommitCommand{}, ErrConflicts
		}
		if o.Rebase {
			return cmd("git pull --rebase", true, "pull", "--rebase", "--autostash"), nil
		}
		return cmd("git pull --ff-only", true, "pull", "--ff-only"), nil
	case OpPush:
		if ov.Detached || ov.Branch == "" {
			return CommitCommand{}, ErrDetached
		}
		args := []string{"push"}
		display := "git push"
		if o.Force {
			args = append(args, "--force-with-lease")
			display += " --force-with-lease"
		}
		if o.FollowTags {
			args = append(args, "--follow-tags")
			display += " --follow-tags"
		}
		if ov.Upstream == "" || ov.UpstreamGone {
			remote, err := s.pickRemote(ctx, f, o.Remote)
			if err != nil {
				return CommitCommand{}, err
			}
			args = append(args, "--set-upstream", "--end-of-options", remote, ov.Branch)
			display += " -u " + remote + " " + ov.Branch
		}
		return cmd(display, true, args...), nil
	case OpPushTag, OpDeleteRemoteTag:
		if !s.Git.validTag(ctx, f.Dir, o.Tag) {
			return CommitCommand{}, ErrBadName
		}
		if op == OpPushTag && !s.Git.refExists(ctx, f.Dir, "refs/tags/"+o.Tag) {
			return CommitCommand{}, ErrBadName
		}
		remote, err := s.pickRemote(ctx, f, o.Remote)
		if err != nil {
			return CommitCommand{}, err
		}
		if op == OpDeleteRemoteTag {
			return cmd("git push "+remote+" --delete "+o.Tag, true,
				"push", "--end-of-options", remote, ":refs/tags/"+o.Tag), nil
		}
		return cmd("git push "+remote+" "+o.Tag, true,
			"push", "--end-of-options", remote, "refs/tags/"+o.Tag+":refs/tags/"+o.Tag), nil
	case OpCherryPick, OpRevert:
		if !fullHash(o.Rev) || !s.Git.isCommit(ctx, f.Dir, o.Rev) {
			return CommitCommand{}, ErrBadName
		}
		if ov.Progress != nil {
			return CommitCommand{}, ErrConflicts
		}
		ch, err := s.Changes(ctx, f)
		if err != nil {
			return CommitCommand{}, err
		}
		if s.Git.dirty(ch) {
			return CommitCommand{}, ErrDirty
		}
		short := o.Rev[:7]
		if op == OpRevert {
			return cmd("git revert "+short, false, "revert", "--no-edit", "--end-of-options", o.Rev), nil
		}
		return cmd("git cherry-pick "+short, false, "cherry-pick", "--end-of-options", o.Rev), nil
	case OpMerge, OpRebase:
		if !validRev(o.Rev) {
			return CommitCommand{}, ErrBadName
		}
		if ov.Progress != nil {
			return CommitCommand{}, ErrConflicts
		}
		ch, err := s.Changes(ctx, f)
		if err != nil {
			return CommitCommand{}, err
		}
		if s.Git.dirty(ch) {
			return CommitCommand{}, ErrDirty
		}
		if op == OpMerge {
			args := []string{"merge", "--no-edit"}
			display := "git merge"
			switch o.Mode {
			case "":
			case "ff-only", "no-ff", "squash":
				args = append(args, "--"+o.Mode)
				display += " --" + o.Mode
			default:
				return CommitCommand{}, ErrBadName
			}
			if m := strings.TrimSpace(o.Message); m != "" {
				if o.Mode == "squash" || o.Mode == "ff-only" || len(m) > maxMessage || strings.ContainsRune(m, 0) {
					return CommitCommand{}, ErrBadName
				}
				// -m with the text as its own argument: argv, never a shell
				args = append(args, "-m", m)
			}
			return cmd(display+" "+o.Rev, false, append(args, "--end-of-options", o.Rev)...), nil
		}
		return cmd("git rebase "+o.Rev, false, "rebase", "--end-of-options", o.Rev), nil
	case OpContinue:
		p := ov.Progress
		if p == nil {
			return CommitCommand{}, ErrNothingInProgress
		}
		if ov.Conflicts > 0 {
			return CommitCommand{}, ErrConflicts
		}
		switch p.Kind {
		case "rebase", "merge", "cherry-pick", "revert", "am":
			return cmd("git "+p.Kind+" --continue", false, p.Kind, "--continue"), nil
		}
		return CommitCommand{}, ErrNothingInProgress
	case OpShell:
		sh := os.Getenv("SHELL")
		if sh == "" || !strings.HasPrefix(sh, "/") {
			sh = "/bin/sh"
		}
		if _, err := os.Stat(sh); err != nil {
			sh = "/bin/sh"
		}
		shellEnv := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			return strings.HasPrefix(kv, "GIT_EDITOR=") || strings.HasPrefix(kv, "GIT_PAGER=") ||
				strings.HasPrefix(kv, "PAGER=") || kv == "GIT_TERMINAL_PROMPT=0"
		})
		return CommitCommand{Argv: []string{sh, "-l"}, Dir: f.Dir, Env: shellEnv, Display: "Terminal"}, nil
	}
	return CommitCommand{}, ErrBadName
}

// ---- fetch every repository (overview "Fetch all") ----

// FetchResult is how the fetch of one repository went.
type FetchResult struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// fetchParallel is how many repositories Fetch all fetches at a time.
const fetchParallel = 4

// fetchTimeout bounds one repository's fetch in Fetch all.
const fetchTimeout = 60 * time.Second

// FetchAll runs `git fetch --all --prune` in every repository with a remote, a few
// at a time, with no terminal: a fetch that would ask for a passphrase or a password
// fails (and says so) instead of waiting. The result of each is kept for the overview.
func (s *Service) FetchAll(ctx context.Context) ([]FetchResult, error) {
	list, err := s.Repos(ctx, false)
	if err != nil {
		return nil, err
	}
	bin, err := s.Git.bin()
	if err != nil {
		return nil, err
	}
	path := s.userPath(ctx)
	out := make([]FetchResult, 0, len(list))
	var mu sync.Mutex
	sem := make(chan struct{}, fetchParallel)
	var wg sync.WaitGroup
	for _, f := range list {
		if !owned(f.Dir) {
			continue
		}
		rs, err := s.remotes(ctx, f)
		if err != nil || len(rs) == 0 {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			r := FetchResult{ID: f.ID, OK: true}
			if msg := fetchQuiet(ctx, bin, f.Dir, path); msg != "" {
				r.OK, r.Error = false, msg
			}
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
			s.noteFetch(f.ID, r.Error)
		}()
	}
	wg.Wait()
	return out, ctx.Err()
}

func fetchQuiet(ctx context.Context, bin, dir, path string) string {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	argv := append(append([]string{"-C", dir}, writeFlags...), networkFlags...)
	argv = append(argv, "fetch", "--all", "--prune", "--quiet")
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Dir = dir
	cmd.Env = append(withPath(env(), path),
		"GIT_TERMINAL_PROMPT=0", "SSH_ASKPASS_REQUIRE=never", "GIT_SSH_VARIANT=ssh")
	// no controlling terminal: ssh cannot ask for a passphrase on /dev/tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = 2 * time.Second
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "timed out"
		}
		if msg := firstLines(stderr.String(), 2); msg != "" {
			return msg
		}
		return err.Error()
	}
	return ""
}

// noteFetch remembers the last Fetch all result of a repository ("" = it worked).
func (s *Service) noteFetch(id, errText string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fetchErr == nil {
		s.fetchErr = map[string]string{}
	}
	if errText == "" {
		delete(s.fetchErr, id)
	} else {
		s.fetchErr[id] = errText
	}
}

// FetchError is the error of the last Fetch all of a repository, if it failed.
func (s *Service) FetchError(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetchErr[id]
}
