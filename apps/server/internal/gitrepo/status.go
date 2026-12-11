package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// filterOverrides empties the clean/smudge/process commands of every filter the
// repository's own config defines (also through include files), so `status` and
// `diff` never start them. Filters from the user's global config are left alone:
// those are programs he installed himself (git-lfs).
func (g Git) filterOverrides(ctx context.Context, dir string) ([]string, error) {
	out, err := g.read(ctx, dir, nil, []string{"config", "--show-scope", "--includes", "--name-only", "--get-regexp", `^filter\.`}, 1)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var flags []string
	for _, line := range strings.Split(string(out), "\n") {
		scope, key, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || (scope != "local" && scope != "worktree" && scope != "command") {
			continue
		}
		name, ok := strings.CutPrefix(key, "filter.")
		if !ok {
			continue
		}
		if i := strings.LastIndexByte(name, '.'); i > 0 {
			name = name[:i]
		}
		if seen[name] || strings.ContainsAny(name, "=\n") {
			continue
		}
		seen[name] = true
		flags = append(flags,
			"-c", "filter."+name+".clean=",
			"-c", "filter."+name+".smudge=",
			"-c", "filter."+name+".process=",
			"-c", "filter."+name+".required=false",
		)
	}
	return flags, nil
}

// FileChange is one changed path of the working tree.
type FileChange struct {
	Path string `json:"path"`
	// Orig is the old path of a rename or copy.
	Orig string `json:"orig,omitempty"`
	// Status is one letter: M A D R C T (type change) U (conflict) ? (untracked).
	Status string `json:"status"`
}

// Changes are the working-tree changes, the way the Changes panel groups them. A
// file both staged and changed again is in both lists.
type Changes struct {
	Staged    []FileChange `json:"staged"`
	Unstaged  []FileChange `json:"unstaged"`
	Untracked []FileChange `json:"untracked"`
	Conflicts []FileChange `json:"conflicts"`
}

// status is what `git status --porcelain=v2 --branch --show-stash -z` says.
type status struct {
	Oid      string // "" before the first commit
	Branch   string // "" when detached
	Upstream string
	HasAB    bool // false with an upstream = the upstream branch is gone
	Ahead    int
	Behind   int
	Stashes  int
	Changes  Changes
}

func parseStatus(out []byte) status {
	st := status{Changes: emptyChanges()}
	recs := bytes.Split(out, []byte{0})
	for i := 0; i < len(recs); i++ {
		r := string(recs[i])
		if r == "" {
			continue
		}
		switch r[0] {
		case '#':
			f := strings.Fields(r)
			if len(f) < 3 {
				continue
			}
			switch f[1] {
			case "branch.oid":
				if f[2] != "(initial)" {
					st.Oid = f[2]
				}
			case "branch.head":
				if f[2] != "(detached)" {
					st.Branch = f[2]
				}
			case "branch.upstream":
				st.Upstream = f[2]
			case "branch.ab":
				if len(f) >= 4 {
					st.HasAB = true
					st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(f[2], "+"))
					st.Behind, _ = strconv.Atoi(strings.TrimPrefix(f[3], "-"))
				}
			case "stash":
				st.Stashes, _ = strconv.Atoi(f[2])
			}
		case '1', '2':
			// 1 XY sub mH mI mW hH hI path / 2 XY sub mH mI mW hH hI Xscore path \0 orig
			n := 9
			if r[0] == '2' {
				n = 10
			}
			f := strings.SplitN(r, " ", n)
			if len(f) < n {
				continue
			}
			xy, path, orig := f[1], f[n-1], ""
			if r[0] == '2' && i+1 < len(recs) {
				i++
				orig = string(recs[i])
			}
			if x := xy[0]; x != '.' {
				st.Changes.Staged = append(st.Changes.Staged, FileChange{Path: path, Orig: orig, Status: string(x)})
			}
			if y := xy[1]; y != '.' {
				fc := FileChange{Path: path, Status: string(y)}
				if xy[0] == '.' {
					fc.Orig = orig
				}
				st.Changes.Unstaged = append(st.Changes.Unstaged, fc)
			}
		case 'u':
			f := strings.SplitN(r, " ", 11)
			if len(f) == 11 {
				st.Changes.Conflicts = append(st.Changes.Conflicts, FileChange{Path: f[10], Status: "U"})
			}
		case '?':
			if len(r) > 2 {
				st.Changes.Untracked = append(st.Changes.Untracked, FileChange{Path: r[2:], Status: "?"})
			}
		}
	}
	return st
}

func emptyChanges() Changes {
	return Changes{Staged: []FileChange{}, Unstaged: []FileChange{}, Untracked: []FileChange{}, Conflicts: []FileChange{}}
}

// Commit is one commit as lists show it.
type Commit struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	Email   string `json:"email"`
	Time    int64  `json:"time"` // author time, unix seconds
}

// Overview is one row of the Git tab.
type Overview struct {
	Found
	// Branch is "" when HEAD is detached (Head then names the commit).
	Branch   string `json:"branch"`
	Detached bool   `json:"detached"`
	Head     string `json:"head,omitempty"` // short commit; "" before the first commit
	Upstream string `json:"upstream,omitempty"`
	// UpstreamGone: an upstream is configured but its branch no longer exists.
	UpstreamGone bool `json:"upstream_gone,omitempty"`
	Ahead        int  `json:"ahead"`
	Behind       int  `json:"behind"`
	// Base is the branch the "behind · ahead" counts compare with (main, develop ...).
	Base       string `json:"base,omitempty"`
	BaseAhead  int    `json:"base_ahead"`
	BaseBehind int    `json:"base_behind"`

	Staged    int `json:"staged"`
	Modified  int `json:"modified"`
	Untracked int `json:"untracked"`
	Conflicts int `json:"conflicts"`
	Stashes   int `json:"stashes"`

	// Local branches: how many, and which have commits to push (ahead of their
	// upstream), commits to pull (behind), or no upstream at all.
	Branches       int          `json:"branches"`
	BranchesAhead  []BranchSync `json:"branches_ahead,omitempty"`
	BranchesBehind []BranchSync `json:"branches_behind,omitempty"`
	BranchesLocal  int          `json:"branches_local_only"`

	Last      *Commit    `json:"last,omitempty"`
	Progress  *Progress  `json:"progress,omitempty"`
	FetchedAt *time.Time `json:"fetched_at,omitempty"`
	// FetchError: the last "Fetch all" of this repository failed (git's reason).
	FetchError string `json:"fetch_error,omitempty"`
	// Problem is set when the repository could not be read: not_owned (owned by
	// another user; git refuses it), unreadable, or timeout.
	Problem string `json:"problem,omitempty"`
}

// overview reads one repository. It never fails: what went wrong is in Problem.
func (g Git) overview(ctx context.Context, f Found, baseWant string) Overview {
	o := Overview{Found: f}
	if !owned(f.Dir) {
		o.Problem = "not_owned"
		return o
	}
	gd := gitDir(f.Dir)
	o.Progress = progress(gd)
	if t := fetchedAt(gd); !t.IsZero() {
		o.FetchedAt = &t
	}
	extra, err := g.filterOverrides(ctx, f.Dir)
	if err != nil {
		o.Problem = problemOf(err)
		return o
	}
	out, err := g.read(ctx, f.Dir, extra, []string{"status", "--porcelain=v2", "--branch", "--show-stash", "-z", "--untracked-files=normal", "--ignore-submodules=dirty"})
	if err != nil {
		o.Problem = problemOf(err)
		return o
	}
	st := parseStatus(out)
	o.Branch, o.Detached = st.Branch, st.Branch == "" && st.Oid != ""
	if st.Oid != "" {
		o.Head = st.Oid[:min(7, len(st.Oid))]
	}
	o.Upstream, o.Ahead, o.Behind = st.Upstream, st.Ahead, st.Behind
	o.UpstreamGone = st.Upstream != "" && !st.HasAB
	o.Stashes = st.Stashes
	o.Staged, o.Modified = len(st.Changes.Staged), len(st.Changes.Unstaged)
	o.Untracked, o.Conflicts = len(st.Changes.Untracked), len(st.Changes.Conflicts)
	if st.Oid == "" {
		return o // no commits yet: nothing to compare or show
	}
	if c, err := g.lastCommit(ctx, f.Dir); err == nil {
		o.Last = &c
	}
	g.branchSummary(ctx, f.Dir, &o)
	if name, ref := g.resolveBase(ctx, f.Dir, baseWant, st); ref != "" {
		o.Base = name
		if name != st.Branch {
			o.BaseBehind, o.BaseAhead, _ = g.leftRight(ctx, f.Dir, ref, "HEAD")
		}
	}
	return o
}

func problemOf(err error) string {
	var ge *Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &ge) && strings.Contains(ge.Stderr, "dubious ownership"):
		return "not_owned"
	case errors.Is(err, ErrNoGit):
		return "no_git"
	}
	return "unreadable"
}

const commitFormat = "%H%x00%an%x00%ae%x00%at%x00%s"

func parseCommit(rec string) (Commit, bool) {
	f := strings.SplitN(strings.TrimRight(rec, "\n"), "\x00", 5)
	if len(f) < 5 || len(f[0]) < 7 {
		return Commit{}, false
	}
	t, _ := strconv.ParseInt(f[3], 10, 64)
	return Commit{Hash: f[0], Short: f[0][:7], Author: f[1], Email: f[2], Time: t, Subject: f[4]}, true
}

func (g Git) lastCommit(ctx context.Context, dir string) (Commit, error) {
	out, err := g.read(ctx, dir, nil, []string{"log", "-1", "--no-color", "--format=" + commitFormat, "HEAD", "--"})
	if err != nil {
		return Commit{}, err
	}
	c, ok := parseCommit(string(out))
	if !ok {
		return Commit{}, errors.New("no commit")
	}
	return c, nil
}

// leftRight counts the commits only in left and only in right (`a...b`).
func (g Git) leftRight(ctx context.Context, dir, left, right string) (int, int, error) {
	out, err := g.read(ctx, dir, nil, []string{"rev-list", "--left-right", "--count", left + "..." + right, "--"})
	if err != nil {
		return 0, 0, err
	}
	f := strings.Fields(string(out))
	if len(f) != 2 {
		return 0, 0, errors.New("unexpected rev-list output")
	}
	l, _ := strconv.Atoi(f[0])
	r, _ := strconv.Atoi(f[1])
	return l, r, nil
}

// BranchSync is a local branch with commits to push or pull.
type BranchSync struct {
	Name   string `json:"name"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
}

// maxSyncList bounds the branches named per list in the overview.
const maxSyncList = 20

// branchSummary counts the local branches and lists those ahead of or behind their
// upstream, from refs only (one for-each-ref, no status, no network).
func (g Git) branchSummary(ctx context.Context, dir string, o *Overview) {
	out, err := g.read(ctx, dir, nil, []string{"for-each-ref",
		"--format=%(refname:short)%00%(upstream)%00%(upstream:track,nobracket)", "refs/heads"})
	if err != nil {
		return
	}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 3 || f[0] == "" {
			continue
		}
		o.Branches++
		if f[1] == "" {
			o.BranchesLocal++
			continue
		}
		ahead, behind := parseTrack(f[2])
		b := BranchSync{Name: f[0], Ahead: ahead, Behind: behind}
		if ahead > 0 && len(o.BranchesAhead) < maxSyncList {
			o.BranchesAhead = append(o.BranchesAhead, b)
		}
		if behind > 0 && len(o.BranchesBehind) < maxSyncList {
			o.BranchesBehind = append(o.BranchesBehind, b)
		}
	}
}

// parseTrack reads "ahead 2, behind 3" / "ahead 2" / "behind 1" / "gone" / "".
func parseTrack(s string) (ahead, behind int) {
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), " ")
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(v)
		switch k {
		case "ahead":
			ahead = n
		case "behind":
			behind = n
		}
	}
	return
}
