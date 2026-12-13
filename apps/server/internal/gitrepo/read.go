package gitrepo

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ErrBadName is a branch, revision or path the browser sent that is not acceptable.
var ErrBadName = errors.New("not a valid name")

// hashRe is a full or abbreviated commit id.
var hashRe = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// validRev accepts what a client may name as a revision: a commit id, or a ref name
// that git's own rules allow and that cannot be read as an option or a range.
func validRev(s string) bool {
	if hashRe.MatchString(s) || s == "HEAD" {
		return true
	}
	if s == "" || len(s) > 250 || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") ||
		strings.HasSuffix(s, "/") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, ".lock") ||
		strings.Contains(s, "..") || strings.Contains(s, "@{") || strings.Contains(s, "//") {
		return false
	}
	for _, r := range s {
		if r < 0x21 || r == 0x7f || strings.ContainsRune(`~^:?*[\`, r) {
			return false
		}
	}
	return true
}

// validPath accepts a repository-relative path: no absolute path, no `..` segment.
// It is passed after `--` with --literal-pathspecs, so it is never a pattern.
func validPath(p string) bool {
	if p == "" || len(p) > 4096 || strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	return true
}

// LogPage is a page of history, newest first, with parents for the graph.
type LogPage struct {
	Commits []LogCommit `json:"commits"`
	// More: there are older commits (ask again with skip = len so far).
	More bool `json:"more"`
}

// LogCommit is a commit with what the graph and the ref chips need.
type LogCommit struct {
	Commit
	Parents []string `json:"parents"`
	// Refs: HEAD, local branches, remote branches and tags pointing here.
	Refs []Ref `json:"refs"`
}

// Ref is a name that points at a commit.
type Ref struct {
	// Kind is head, local, remote or tag.
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// LogOptions narrow the history.
type LogOptions struct {
	// Rev is one branch or commit; "" = every branch and tag (--all).
	Rev   string
	Skip  int
	Limit int
	// Path limits to commits that touched this file (following renames).
	Path string
	// Remotes includes remote-tracking branches when Rev is "" (default on).
	NoRemotes bool
}

const logFormat = "%H%x00%an%x00%ae%x00%at%x00%s%x00%P%x00%D%x1e"

// Log returns a page of history in topological order (what a graph needs).
func (g Git) Log(ctx context.Context, dir string, o LogOptions) (LogPage, error) {
	if o.Limit <= 0 || o.Limit > 1000 {
		o.Limit = 200
	}
	args := []string{"log", "--no-color", "--topo-order", "--decorate=full", "--format=" + logFormat,
		"--skip=" + strconv.Itoa(o.Skip), "-n", strconv.Itoa(o.Limit + 1)}
	switch {
	case o.Rev != "":
		if !validRev(o.Rev) {
			return LogPage{}, ErrBadName
		}
		args = append(args, "--end-of-options", o.Rev)
	case o.NoRemotes:
		args = append(args, "--branches", "--tags", "HEAD")
	default:
		// a stash is two odd commits (index and work tree), not history
		args = append(args, "--exclude=refs/stash", "--all")
	}
	args = append(args, "--")
	if o.Path != "" {
		if !validPath(o.Path) {
			return LogPage{}, ErrBadName
		}
		// --follow needs exactly one path and must come before it
		args = append(args[:len(args)-1], "--follow", "--", o.Path)
	}
	out, err := g.read(ctx, dir, nil, args)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && strings.Contains(ge.Stderr, "does not have any commits") {
			return LogPage{Commits: []LogCommit{}}, nil
		}
		return LogPage{}, err
	}
	page := LogPage{Commits: []LogCommit{}}
	for _, rec := range strings.Split(string(out), "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		f := strings.SplitN(rec, "\x00", 7)
		if len(f) < 7 {
			continue
		}
		c, ok := parseCommit(strings.Join(f[:5], "\x00"))
		if !ok {
			continue
		}
		lc := LogCommit{Commit: c, Parents: strings.Fields(f[5]), Refs: parseDecoration(f[6])}
		page.Commits = append(page.Commits, lc)
	}
	if len(page.Commits) > o.Limit {
		page.Commits, page.More = page.Commits[:o.Limit], true
	}
	return page, nil
}

// parseDecoration reads `%D` with --decorate=full: "HEAD -> refs/heads/main,
// refs/remotes/origin/main, tag: refs/tags/v1".
func parseDecoration(s string) []Ref {
	refs := []Ref{}
	for _, part := range strings.Split(strings.TrimSpace(s), ", ") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if head, rest, ok := strings.Cut(part, " -> "); ok && head == "HEAD" {
			refs = append(refs, Ref{Kind: "head", Name: "HEAD"})
			part = rest
		}
		part = strings.TrimPrefix(part, "tag: ")
		switch {
		case part == "HEAD":
			refs = append(refs, Ref{Kind: "head", Name: "HEAD"})
		case strings.HasPrefix(part, "refs/heads/"):
			refs = append(refs, Ref{Kind: "local", Name: strings.TrimPrefix(part, "refs/heads/")})
		case strings.HasPrefix(part, "refs/remotes/"):
			name := strings.TrimPrefix(part, "refs/remotes/")
			if !strings.HasSuffix(name, "/HEAD") {
				refs = append(refs, Ref{Kind: "remote", Name: name})
			}
		case strings.HasPrefix(part, "refs/tags/"):
			refs = append(refs, Ref{Kind: "tag", Name: strings.TrimPrefix(part, "refs/tags/")})
		}
	}
	return refs
}

// CommitDetail is one commit with its message and changed files.
type CommitDetail struct {
	LogCommit
	Body      string `json:"body"`
	Committer string `json:"committer"`
	// CommitTime is the committer time (a rebase changes it, not the author time).
	CommitTime int64      `json:"commit_time"`
	Files      []FileStat `json:"files"`
}

// FileStat is a changed file with its line counts (-1 for a binary file).
type FileStat struct {
	Path    string `json:"path"`
	Orig    string `json:"orig,omitempty"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// Show returns a commit: message, author, committer, parents and changed files
// (against its first parent; a root commit against the empty tree).
func (g Git) Show(ctx context.Context, dir, rev string) (CommitDetail, error) {
	if !validRev(rev) {
		return CommitDetail{}, ErrBadName
	}
	out, err := g.read(ctx, dir, nil, []string{"log", "-1", "--no-color", "--decorate=full",
		"--format=%H%x00%an%x00%ae%x00%at%x00%s%x00%P%x00%D%x00%cn%x00%ct%x00%b", "--end-of-options", rev, "--"})
	if err != nil {
		return CommitDetail{}, err
	}
	f := strings.SplitN(string(out), "\x00", 10)
	if len(f) < 10 {
		return CommitDetail{}, errors.New("unexpected log output")
	}
	c, ok := parseCommit(strings.Join(f[:5], "\x00"))
	if !ok {
		return CommitDetail{}, errors.New("no commit")
	}
	ct, _ := strconv.ParseInt(f[8], 10, 64)
	d := CommitDetail{
		LogCommit: LogCommit{Commit: c, Parents: strings.Fields(f[5]), Refs: parseDecoration(f[6])},
		Committer: f[7], CommitTime: ct, Body: strings.TrimRight(f[9], "\n"),
	}
	from := emptyTree
	if len(d.Parents) > 0 {
		from = d.Parents[0]
	}
	d.Files, err = g.diffStat(ctx, dir, from, c.Hash)
	return d, err
}

// emptyTree is git's id of the empty tree (sha1 repositories).
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// diffStat lists the files changed between two commits with their line counts.
func (g Git) diffStat(ctx context.Context, dir, from, to string) ([]FileStat, error) {
	base := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M", "-z"}
	names, err := g.read(ctx, dir, nil, append(append([]string{}, base...), "--name-status", "--end-of-options", from, to, "--"))
	if err != nil {
		return nil, err
	}
	nums, err := g.read(ctx, dir, nil, append(append([]string{}, base...), "--numstat", "--end-of-options", from, to, "--"))
	if err != nil {
		return nil, err
	}
	files := []FileStat{}
	tok := strings.Split(strings.TrimRight(string(names), "\x00"), "\x00")
	for i := 0; i < len(tok); i++ {
		st := tok[i]
		if st == "" || i+1 >= len(tok) {
			continue
		}
		fs := FileStat{Status: st[:1]}
		if st[0] == 'R' || st[0] == 'C' {
			if i+2 >= len(tok) {
				break
			}
			fs.Orig, fs.Path = tok[i+1], tok[i+2]
			i += 2
		} else {
			fs.Path = tok[i+1]
			i++
		}
		files = append(files, fs)
	}
	// numstat -z: "added\tremoved\tpath\0" or, for a rename, "added\tremoved\t\0orig\0path\0"
	counts := map[string][2]int{}
	nt := strings.Split(string(nums), "\x00")
	for i := 0; i < len(nt); i++ {
		parts := strings.SplitN(nt[i], "\t", 3)
		if len(parts) < 3 {
			continue
		}
		a, b := atoiOr(parts[0], -1), atoiOr(parts[1], -1)
		path := parts[2]
		if path == "" && i+2 < len(nt) {
			path = nt[i+2]
			i += 2
		}
		counts[path] = [2]int{a, b}
	}
	for i := range files {
		if c, ok := counts[files[i].Path]; ok {
			files[i].Added, files[i].Removed = c[0], c[1]
		}
	}
	return files, nil
}

func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// Diff is the unified diff of one file, as git prints it (the UI lays it out).
type Diff struct {
	Path   string `json:"path"`
	Binary bool   `json:"binary"`
	// Patch is the unified diff text with full context lines around hunks (3).
	Patch string `json:"patch"`
	// Truncated: the patch was longer than the limit and was cut.
	Truncated bool `json:"truncated"`
	// Digest identifies this exact patch; hunk actions send it back.
	Digest string `json:"digest"`
}

// DiffKind says which two versions of a file are compared.
type DiffKind string

const (
	DiffUnstaged  DiffKind = "unstaged"  // index → working tree
	DiffStaged    DiffKind = "staged"    // HEAD → index
	DiffUntracked DiffKind = "untracked" // nothing → the new file
	DiffCommit    DiffKind = "commit"    // first parent → commit
	DiffRange     DiffKind = "range"     // from → to (compare)
)

// maxPatch bounds one file's diff sent to the browser.
const maxPatch = 2 << 20

// FileDiff returns one file's diff.
func (g Git) FileDiff(ctx context.Context, dir string, kind DiffKind, path, from, to string, context int) (Diff, error) {
	if !validPath(path) {
		return Diff{}, ErrBadName
	}
	if context < 0 || context > 1000 {
		context = 3
	}
	base := []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M", "-U" + strconv.Itoa(context)}
	var args []string
	codes := []int(nil)
	var extra []string
	switch kind {
	case DiffUnstaged:
		f, err := g.filterOverrides(ctx, dir)
		if err != nil {
			return Diff{}, err
		}
		extra = f
		args = append(base, "--", path)
	case DiffStaged:
		args = append(base, "--cached", "--", path)
	case DiffUntracked:
		f, err := g.filterOverrides(ctx, dir)
		if err != nil {
			return Diff{}, err
		}
		extra = f
		// exits 1 when the files differ, which they always do here
		args = append(base, "--no-index", "--", "/dev/null", path)
		codes = []int{1}
	case DiffCommit:
		if !validRev(to) {
			return Diff{}, ErrBadName
		}
		// always two revisions: with one, git compares it with the working tree
		// (`X^!` of a root commit is just X)
		if from == "" {
			from = to + "^"
		} else if !validRev(from) {
			return Diff{}, ErrBadName
		}
		args = append(base, "--end-of-options", from, to, "--", path)
	case DiffRange:
		if !validRev(from) || !validRev(to) {
			return Diff{}, ErrBadName
		}
		args = append(base, "--end-of-options", from, to, "--", path)
	default:
		return Diff{}, ErrBadName
	}
	out, err := g.read(ctx, dir, extra, args, codes...)
	if err != nil {
		var ge *Error
		// a root commit has no parent: compare with the empty tree
		if kind == DiffCommit && from == to+"^" && errors.As(err, &ge) {
			out, err = g.read(ctx, dir, nil, append(base, "--end-of-options", emptyTree, to, "--", path))
		}
		if err != nil {
			return Diff{}, err
		}
	}
	d := Diff{Path: path, Patch: string(out), Digest: Digest(string(out))}
	if len(d.Patch) > maxPatch {
		d.Patch, d.Truncated = d.Patch[:maxPatch], true
	}
	d.Binary = strings.Contains(d.Patch, "\nBinary files ") || strings.HasPrefix(d.Patch, "Binary files ")
	return d, nil
}

// Branch is a local or remote-tracking branch.
type Branch struct {
	Name     string `json:"name"`
	Remote   bool   `json:"remote"`
	Current  bool   `json:"current"`
	Upstream string `json:"upstream,omitempty"`
	// UpstreamGone: the upstream is configured but its branch was deleted.
	UpstreamGone bool `json:"upstream_gone,omitempty"`
	Ahead        int  `json:"ahead"`
	Behind       int  `json:"behind"`
	// BaseAhead and BaseBehind compare with the repository's base branch.
	BaseAhead  int    `json:"base_ahead"`
	BaseBehind int    `json:"base_behind"`
	Merged     bool   `json:"merged"` // fully merged into the base branch
	Last       Commit `json:"last"`
}

// Branches lists local and remote branches with tracking and base counts.
func (g Git) Branches(ctx context.Context, dir, baseWant string) (branches []Branch, base string, err error) {
	// only HEAD's upstream is needed: read the ref, never the working tree
	st := status{}
	if out, err := g.read(ctx, dir, nil, []string{"for-each-ref", "--points-at=HEAD", "--format=%(HEAD)%00%(upstream:short)", "refs/heads"}); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if head, up, ok := strings.Cut(line, "\x00"); ok && head == "*" {
				st.Upstream = up
			}
		}
	}
	base, baseRef := g.resolveBase(ctx, dir, baseWant, st)
	ab := ""
	if baseRef != "" {
		ab = "%00%(ahead-behind:" + baseRef + ")"
	}
	format := "%(refname)%00%(HEAD)%00%(upstream:short)%00%(upstream:track,nobracket)%00%(objectname)%00%(authorname)%00%(authoremail)%00%(authordate:unix)%00%(contents:subject)" + ab
	out, err := g.read(ctx, dir, nil, []string{"for-each-ref", "--sort=-committerdate", "--format=" + format, "refs/heads", "refs/remotes"})
	if err != nil {
		return nil, "", err
	}
	merged := map[string]bool{}
	if baseRef != "" {
		if mo, err := g.read(ctx, dir, nil, []string{"for-each-ref", "--format=%(refname)", "--merged=" + baseRef, "refs/heads", "refs/remotes"}); err == nil {
			for _, l := range strings.Split(string(mo), "\n") {
				merged[l] = true
			}
		}
	}
	branches = []Branch{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 9 {
			continue
		}
		b := Branch{Current: f[1] == "*", Upstream: f[2], Merged: merged[f[0]]}
		switch {
		case strings.HasPrefix(f[0], "refs/heads/"):
			b.Name = strings.TrimPrefix(f[0], "refs/heads/")
		case strings.HasPrefix(f[0], "refs/remotes/"):
			b.Name, b.Remote = strings.TrimPrefix(f[0], "refs/remotes/"), true
			if strings.HasSuffix(b.Name, "/HEAD") || !strings.Contains(b.Name, "/") {
				continue
			}
		default:
			continue
		}
		track := f[3]
		b.UpstreamGone = track == "gone"
		for _, part := range strings.Split(track, ", ") {
			if n, ok := strings.CutPrefix(part, "ahead "); ok {
				b.Ahead, _ = strconv.Atoi(n)
			}
			if n, ok := strings.CutPrefix(part, "behind "); ok {
				b.Behind, _ = strconv.Atoi(n)
			}
		}
		t, _ := strconv.ParseInt(f[7], 10, 64)
		if len(f[4]) >= 7 {
			b.Last = Commit{Hash: f[4], Short: f[4][:7], Author: f[5], Email: strings.Trim(f[6], "<>"), Time: t, Subject: f[8]}
		}
		if len(f) >= 10 {
			if n := strings.Fields(f[9]); len(n) == 2 {
				b.BaseAhead, _ = strconv.Atoi(n[0])
				b.BaseBehind, _ = strconv.Atoi(n[1])
			}
		}
		branches = append(branches, b)
	}
	return branches, base, nil
}

// Tag is a tag with the commit it points at.
type Tag struct {
	Name    string `json:"name"`
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	Time    int64  `json:"time"`
}

// Tags lists tags, newest first.
func (g Git) Tags(ctx context.Context, dir string) ([]Tag, error) {
	out, err := g.read(ctx, dir, nil, []string{"for-each-ref", "--sort=-creatordate",
		"--format=%(refname:short)%00%(*objectname)%(objectname)%00%(contents:subject)%00%(creatordate:unix)", "refs/tags"})
	if err != nil {
		return nil, err
	}
	tags := []Tag{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 4 {
			continue
		}
		hash := f[1]
		if len(hash) > 40 && len(hash)%2 == 0 {
			hash = hash[:len(hash)/2] // annotated: the peeled commit comes first
		}
		t, _ := strconv.ParseInt(f[3], 10, 64)
		tags = append(tags, Tag{Name: f[0], Hash: hash, Subject: f[2], Time: t})
	}
	return tags, nil
}

// Stash is one entry of `git stash list`.
type Stash struct {
	Index   int    `json:"index"`
	Message string `json:"message"`
	Branch  string `json:"branch"`
	Hash    string `json:"hash"`
	Time    int64  `json:"time"`
	Files   int    `json:"files"`
}

var stashBranch = regexp.MustCompile(`^(?:WIP on|On) ([^:]+): ?`)

// Stashes lists the stash entries, newest first.
func (g Git) Stashes(ctx context.Context, dir string) ([]Stash, error) {
	out, err := g.read(ctx, dir, nil, []string{"stash", "list", "--no-color", "--format=%gd%x00%H%x00%ct%x00%gs"})
	if err != nil {
		return nil, err
	}
	list := []Stash{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.SplitN(line, "\x00", 4)
		if len(f) < 4 {
			continue
		}
		s := Stash{Hash: f[1], Message: f[3]}
		s.Index = atoiOr(strings.TrimSuffix(strings.TrimPrefix(f[0], "stash@{"), "}"), len(list))
		s.Time, _ = strconv.ParseInt(f[2], 10, 64)
		if m := stashBranch.FindStringSubmatch(s.Message); m != nil {
			s.Branch, s.Message = m[1], strings.TrimSpace(s.Message[len(m[0]):])
		}
		if fs, err := g.read(ctx, dir, nil, []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "--name-only", "-z", "--end-of-options", s.Hash + "^1", s.Hash, "--"}); err == nil {
			s.Files = strings.Count(string(fs), "\x00")
		}
		list = append(list, s)
	}
	return list, nil
}

// Remote is a configured remote, with any credentials in its URL masked.
type Remote struct {
	Name string `json:"name"`
	// URL is what git fetches and pulls from (after url.*.insteadOf rules).
	URL string `json:"url"`
	// StoredURL: the URL as written in .git/config, when a url.<base>.insteadOf
	// rule makes git use another one (why an ssh remote can show up as https).
	StoredURL string `json:"stored_url,omitempty"`
	// Push lists where `git push` goes, in order, when that is not just URL: one
	// or more remote.<name>.pushurl (git pushes to every one of them), or URL
	// rewritten by a pushInsteadOf rule. Empty: push goes to URL.
	Push []PushURL `json:"push"`
}

// PushURL is one push destination.
type PushURL struct {
	URL string `json:"url"`
	// Stored: as written in .git/config, when a rewrite rule changes it.
	Stored string `json:"stored,omitempty"`
}

// Remotes lists the remotes.
func (g Git) Remotes(ctx context.Context, dir string) ([]Remote, error) {
	out, err := g.read(ctx, dir, nil, []string{"remote"})
	if err != nil {
		return nil, err
	}
	list := []Remote{}
	for _, name := range strings.Fields(string(out)) {
		r := Remote{Name: name, Push: []PushURL{}}
		lines := func(args ...string) []string {
			b, err := g.read(ctx, dir, nil, args, 1, 2)
			if err != nil {
				return nil
			}
			var l []string
			for _, x := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				if x = strings.TrimSpace(x); x != "" {
					l = append(l, MaskURL(x))
				}
			}
			return l
		}
		fetch := lines("remote", "get-url", "--all", "--", name)
		pushes := lines("remote", "get-url", "--push", "--all", "--", name)
		storedFetch, storedPush, _ := g.RawRemoteURLs(ctx, dir, name)
		if len(fetch) > 0 {
			r.URL = fetch[0]
		}
		if storedFetch != "" && storedFetch != r.URL {
			r.StoredURL = storedFetch
		}
		switch {
		case len(storedPush) > 0:
			// every pushurl, matched to what git really uses by position
			for i, st := range storedPush {
				p := PushURL{URL: st}
				if i < len(pushes) {
					p.URL = pushes[i]
				}
				if st != p.URL {
					p.Stored = st
				}
				r.Push = append(r.Push, p)
			}
			if len(r.Push) == 1 && r.Push[0].URL == r.URL && r.Push[0].Stored == "" {
				r.Push = []PushURL{} // a pushurl equal to the URL changes nothing
			}
		case len(pushes) > 0 && pushes[0] != r.URL:
			// no pushurl, but pushInsteadOf rewrites the URL for push
			r.Push = []PushURL{{URL: pushes[0], Stored: storedFetch}}
		}
		list = append(list, r)
	}
	return list, nil
}

// MaskURL hides a password or token in a remote URL (https://user:TOKEN@host/…).
// A user name alone (git@host:…, ssh://git@host) is kept.
func MaskURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || u.Scheme == "" {
		return raw
	}
	if _, has := u.User.Password(); has {
		u.User = url.UserPassword(u.User.Username(), "***")
		return strings.Replace(u.String(), "%2A%2A%2A", "***", 1)
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		// a token is often the user part alone (https://TOKEN@github.com/...)
		u.User = url.User("***")
		return strings.Replace(u.String(), "%2A%2A%2A", "***", 1)
	}
	return raw
}

// CountCommits is the number of commits reachable from HEAD.
func (g Git) CountCommits(ctx context.Context, dir string) (int, error) {
	out, err := g.read(ctx, dir, nil, []string{"rev-list", "--count", "HEAD", "--"})
	if err != nil {
		return 0, err
	}
	return atoiOr(strings.TrimSpace(string(out)), 0), nil
}

// Comparison is what `to` has that `from` does not (`from...to` uses their merge base
// for the files, like a pull request does).
type Comparison struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Ahead   int      `json:"ahead"`  // commits only in to
	Behind  int      `json:"behind"` // commits only in from
	Commits []Commit `json:"commits"`
	// BehindCommits: the commits only in from (the other side), newest first.
	BehindCommits []Commit   `json:"behind_commits"`
	Files         []FileStat `json:"files"`
	// Direct: Files are from → to as they are (two dots), not since the merge base.
	Direct bool `json:"direct"`
	// MergeBase is where the two lines split ("" when they share no history).
	MergeBase string `json:"merge_base"`
}

// maxCompareCommits bounds the commit list of a comparison.
const maxCompareCommits = 500

// Compare compares two revisions.
func (g Git) Compare(ctx context.Context, dir, from, to string, direct bool) (Comparison, error) {
	if !validRev(from) || !validRev(to) {
		return Comparison{}, ErrBadName
	}
	c := Comparison{From: from, To: to, Commits: []Commit{}, BehindCommits: []Commit{}, Files: []FileStat{}, Direct: direct}
	var err error
	if c.Behind, c.Ahead, err = g.leftRight(ctx, dir, from, to); err != nil {
		return c, err
	}
	if c.Commits, err = g.commitsIn(ctx, dir, from+".."+to); err != nil {
		return c, err
	}
	if c.BehindCommits, err = g.commitsIn(ctx, dir, to+".."+from); err != nil {
		return c, err
	}
	mb, err := g.read(ctx, dir, nil, []string{"merge-base", "--end-of-options", from, to}, 1)
	if err != nil {
		return c, err
	}
	c.MergeBase = strings.TrimSpace(string(mb))
	if direct {
		c.Files, err = g.diffStat(ctx, dir, from, to)
		return c, err
	}
	if c.MergeBase == "" {
		return c, nil
	}
	c.Files, err = g.diffStat(ctx, dir, c.MergeBase, to)
	return c, err
}

// commitsIn lists the commits of a range (a..b), newest first, at most maxCompareCommits.
func (g Git) commitsIn(ctx context.Context, dir, rng string) ([]Commit, error) {
	list := []Commit{}
	out, err := g.read(ctx, dir, nil, []string{"log", "--no-color", "--format=" + commitFormat + "%x1e",
		"-n", strconv.Itoa(maxCompareCommits), "--end-of-options", rng, "--"})
	if err != nil {
		return list, err
	}
	for _, rec := range strings.Split(string(out), "\x1e") {
		if cm, ok := parseCommit(strings.TrimLeft(rec, "\n")); ok {
			list = append(list, cm)
		}
	}
	return list, nil
}
