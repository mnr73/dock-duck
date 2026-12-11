package gitrepo

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ---- file history ----

// FileCommit is one commit that touched a file, with the file's name in that commit
// (it changes across renames) and its +/- lines there (-1 = binary).
type FileCommit struct {
	Commit
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// FileHistory is a page of the commits that touched one file, newest first.
type FileHistory struct {
	Commits []FileCommit `json:"commits"`
	More    bool         `json:"more"`
}

const fileLogFormat = "%x1e%H%x00%an%x00%ae%x00%at%x00%s"

// FileLog lists the commits that touched path, following renames, from rev
// ("" = HEAD). The numstat of each commit carries the name the file had then.
func (g Git) FileLog(ctx context.Context, dir, path, rev string, skip, limit int) (FileHistory, error) {
	if !validPath(path) {
		return FileHistory{}, ErrBadName
	}
	if rev == "" {
		rev = "HEAD"
	} else if !validRev(rev) {
		return FileHistory{}, ErrBadName
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if skip < 0 {
		skip = 0
	}
	if skip > 50000 {
		skip = 50000
	}
	// --skip counts commits before --follow filters them by path (it pages wrong),
	// so read skip+limit+1 and cut here
	args := []string{"log", "--no-color", "--no-ext-diff", "--no-textconv", "--follow", "-M",
		"--format=" + fileLogFormat, "--numstat", "-z",
		"-n", strconv.Itoa(skip + limit + 1),
		"--end-of-options", rev, "--", path}
	out, err := g.read(ctx, dir, nil, args)
	if err != nil {
		if isEmptyRepo(err) {
			return FileHistory{Commits: []FileCommit{}}, nil
		}
		return FileHistory{}, err
	}
	all := parseFileLog(string(out))
	h := FileHistory{Commits: []FileCommit{}}
	if skip < len(all) {
		h.Commits = all[skip:]
	}
	if len(h.Commits) > limit {
		h.Commits, h.More = h.Commits[:limit], true
	}
	return h, nil
}

// parseFileLog reads `--format=<\x1e>H\0an\0ae\0at\0s` + `--numstat -z`: after the
// subject comes "\0\n" then "add\tdel\tpath\0", or for a rename
// "add\tdel\t\0old\0new\0".
func parseFileLog(s string) []FileCommit {
	list := []FileCommit{}
	for _, rec := range strings.Split(s, "\x1e") {
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\x00", 6)
		if len(f) < 5 {
			continue
		}
		c, ok := parseCommit(strings.Join(f[:5], "\x00"))
		if !ok {
			continue
		}
		fc := FileCommit{Commit: c}
		if len(f) == 6 {
			rest := strings.TrimLeft(f[5], "\n")
			parts := strings.Split(rest, "\x00")
			if len(parts) > 0 {
				cols := strings.SplitN(parts[0], "\t", 3)
				if len(cols) == 3 {
					fc.Added, fc.Removed = numstat(cols[0]), numstat(cols[1])
					if cols[2] != "" {
						fc.Path = cols[2]
					} else if len(parts) >= 3 {
						fc.OldPath, fc.Path = parts[1], parts[2]
					}
				}
			}
		}
		list = append(list, fc)
	}
	return list
}

func numstat(s string) int {
	if s == "-" {
		return -1
	}
	return atoiOr(s, 0)
}

// ---- blame ----

// BlameCommit is a commit that owns lines of the file.
type BlameCommit struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Email   string `json:"email"`
	Time    int64  `json:"time"`
	Subject string `json:"subject"`
	// Path is the file's name in that commit when it differs (a rename or copy).
	Path string `json:"path,omitempty"`
	// Boundary: the oldest commit blame looked at (lines older than the history
	// in a shallow clone).
	Boundary bool `json:"boundary,omitempty"`
}

// BlameLine is one line and the commit that last changed it. Orig is its line
// number in that commit.
type BlameLine struct {
	Hash string `json:"hash"`
	Orig int    `json:"orig"`
	Text string `json:"text"`
}

// Blame is who last changed each line of a file.
type Blame struct {
	Path    string                 `json:"path"`
	Rev     string                 `json:"rev"`
	Lines   []BlameLine            `json:"lines"`
	Commits map[string]BlameCommit `json:"commits"`
	// Binary: blame of a binary file is not shown.
	Binary bool `json:"binary,omitempty"`
	// Truncated: the file has more lines than are sent.
	Truncated bool `json:"truncated,omitempty"`
}

// maxBlameLines bounds the lines sent for one file.
const maxBlameLines = 20000

// notCommitted is the hash blame gives lines that are not committed yet.
const notCommitted = "0000000000000000000000000000000000000000"

// ErrNotInRev: the file does not exist in that revision.
var ErrNotInRev = errors.New("no such file in this revision")

// FileBlame runs `git blame --porcelain` on path at rev ("" = the committed HEAD;
// the working tree is never blamed, so a filter of the repository cannot run).
// -w ignores whitespace-only changes, -M/-C follow moved lines like GitLens.
func (g Git) FileBlame(ctx context.Context, dir, path, rev string) (Blame, error) {
	if !validPath(path) {
		return Blame{}, ErrBadName
	}
	if rev == "" {
		rev = "HEAD"
	} else if !validRev(rev) {
		return Blame{}, ErrBadName
	}
	b := Blame{Path: path, Rev: rev, Lines: []BlameLine{}, Commits: map[string]BlameCommit{}}
	// a binary file: numstat of the blob against the empty tree says "-"
	if out, err := g.read(ctx, dir, nil, []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv",
		"--numstat", "--end-of-options", emptyTree, rev, "--", path}); err == nil {
		s := strings.TrimSpace(string(out))
		if s == "" {
			return Blame{}, ErrNotInRev
		}
		if strings.HasPrefix(s, "-\t-\t") {
			b.Binary = true
			return b, nil
		}
	} else {
		return Blame{}, err
	}
	// blame reads `--end-of-options` as the revision on some git versions; rev is
	// checked by validRev (never starts with "-"), so it cannot be taken for an option
	out, err := g.read(ctx, dir, nil, []string{"blame", "--porcelain", "--no-textconv", "--root", "-w", "-M", "-C",
		rev, "--", path})
	if err != nil {
		return Blame{}, err
	}
	parseBlame(string(out), &b)
	return b, nil
}

// parseBlame reads porcelain output: a header "<hash> <orig> <final> [<count>]",
// the commit's fields the first time it appears, then "\t<line>".
func parseBlame(s string, b *Blame) {
	var cur string
	var orig int
	info := map[string]*BlameCommit{}
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "\t") {
			if len(b.Lines) == maxBlameLines {
				b.Truncated = true
				continue
			}
			text := line[1:]
			if !utf8.ValidString(text) {
				text = strings.ToValidUTF8(text, "\uFFFD")
			}
			b.Lines = append(b.Lines, BlameLine{Hash: cur, Orig: orig, Text: text})
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if len(key) == 40 || len(key) == 64 {
			if hashRe.MatchString(key) {
				cur = key
				f := strings.Fields(val)
				if len(f) > 0 {
					orig = atoiOr(f[0], 0)
				}
				if info[cur] == nil {
					info[cur] = &BlameCommit{Hash: cur}
				}
				continue
			}
		}
		c := info[cur]
		if c == nil {
			continue
		}
		switch key {
		case "author":
			c.Author = val
		case "author-mail":
			c.Email = strings.Trim(val, "<>")
		case "author-time":
			c.Time, _ = strconv.ParseInt(val, 10, 64)
		case "summary":
			c.Subject = val
		case "filename":
			if val != b.Path {
				c.Path = val
			}
		case "boundary":
			c.Boundary = true
		}
	}
	for h, c := range info {
		if h == notCommitted || strings.Trim(h, "0") == "" {
			c.Author, c.Subject = "Not committed yet", ""
		}
		b.Commits[h] = *c
	}
}

// ---- files of a revision ----

// FileList is every file of a revision, for the file finder.
type FileList struct {
	Rev   string   `json:"rev"`
	Files []string `json:"files"`
	// Truncated: the tree has more files than are listed.
	Truncated bool `json:"truncated,omitempty"`
}

const maxFiles = 100000

// Files lists the files of rev ("" = HEAD), from the object store only.
func (g Git) Files(ctx context.Context, dir, rev string) (FileList, error) {
	if rev == "" {
		rev = "HEAD"
	} else if !validRev(rev) {
		return FileList{}, ErrBadName
	}
	l := FileList{Rev: rev, Files: []string{}}
	out, err := g.read(ctx, dir, nil, []string{"ls-tree", "-r", "-z", "--name-only", "--full-tree",
		"--end-of-options", rev})
	if err != nil {
		var ge *Error
		if isEmptyRepo(err) || (errors.As(err, &ge) && strings.Contains(ge.Stderr, "Not a valid object name HEAD")) {
			return l, nil
		}
		return FileList{}, err
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		if len(l.Files) == maxFiles {
			l.Truncated = true
			break
		}
		l.Files = append(l.Files, p)
	}
	return l, nil
}

// ---- activity ----

// Contributor is one author's share of the commits in the period.
type Contributor struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Commits int    `json:"commits"`
	// First and Last are the author times of their oldest and newest commit there.
	First int64 `json:"first"`
	Last  int64 `json:"last"`
}

// Activity is the commits of a branch per week and per author.
type Activity struct {
	Rev string `json:"rev"`
	// Weeks: commits per week, oldest first; Weeks[i] starts at Since + i*7 days
	// (Monday 00:00 UTC).
	Since        int64         `json:"since"`
	Weeks        []int         `json:"weeks"`
	Total        int           `json:"total"`
	Contributors []Contributor `json:"contributors"`
	// Weekdays/Hours: commits per weekday (0 = Monday) and per hour, author's own
	// clock, in the period.
	Weekdays [7]int  `json:"weekdays"`
	Hours    [24]int `json:"hours"`
	// Truncated: the period has more commits than were counted.
	Truncated bool `json:"truncated,omitempty"`
}

// maxActivityCommits bounds what one activity answer counts.
const maxActivityCommits = 100000

// Activity counts the commits of rev ("" = HEAD) in the last `weeks` weeks (1-260),
// merges left out, by author e-mail (git's mailmap applied: %aN/%aE).
func (g Git) Activity(ctx context.Context, dir, rev string, weeks int, now time.Time) (Activity, error) {
	if rev == "" {
		rev = "HEAD"
	} else if !validRev(rev) {
		return Activity{}, ErrBadName
	}
	if weeks <= 0 || weeks > 260 {
		weeks = 52
	}
	// weeks start on Monday, UTC
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	since := monday.AddDate(0, 0, -7*(weeks-1))
	a := Activity{Rev: rev, Since: since.Unix(), Weeks: make([]int, weeks), Contributors: []Contributor{}}
	out, err := g.read(ctx, dir, nil, []string{"log", "--no-color", "--no-merges",
		"--format=%at%x00%ad%x00%aN%x00%aE", "--date=format:%u %H",
		// no --since: git stops at the first older commit it meets, and a commit with
		// an old author date (rebased, cherry-picked) would hide newer ones behind it
		"-n", strconv.Itoa(maxActivityCommits + 1),
		"--end-of-options", rev, "--"})
	if err != nil {
		if isEmptyRepo(err) {
			return a, nil
		}
		return Activity{}, err
	}
	by := map[string]*Contributor{}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 4 {
			continue
		}
		if a.Total == maxActivityCommits {
			a.Truncated = true
			break
		}
		t, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || t < a.Since {
			continue
		}
		w := int((t - a.Since) / (7 * 24 * 3600))
		if w >= weeks {
			w = weeks - 1 // a commit dated in the future
		}
		a.Weeks[w]++
		a.Total++
		if wd, hr, ok := strings.Cut(f[1], " "); ok {
			if d := atoiOr(wd, 0); d >= 1 && d <= 7 {
				a.Weekdays[d-1]++
			}
			if h := atoiOr(hr, -1); h >= 0 && h < 24 {
				a.Hours[h]++
			}
		}
		key := strings.ToLower(f[3])
		if key == "" {
			key = f[2]
		}
		c := by[key]
		if c == nil {
			c = &Contributor{Name: f[2], Email: f[3], First: t, Last: t}
			by[key] = c
		}
		c.Commits++
		c.First = min(c.First, t)
		c.Last = max(c.Last, t)
	}
	for _, c := range by {
		a.Contributors = append(a.Contributors, *c)
	}
	sort.Slice(a.Contributors, func(i, j int) bool {
		x, y := a.Contributors[i], a.Contributors[j]
		if x.Commits != y.Commits {
			return x.Commits > y.Commits
		}
		return x.Last > y.Last
	})
	return a, nil
}

// ---- merge preview ----

// MergePreview tells, before a merge, what it would do: nothing (already merged),
// a fast-forward, or a merge commit, and which files would conflict. Read only:
// `git merge-tree --write-tree` works in the object store and changes no ref, index
// or file (git 2.38+; older git answers Conflicts unknown).
type MergePreview struct {
	Into string `json:"into"`
	From string `json:"from"`
	// Commits: how many commits of From are not in Into yet.
	Commits int `json:"commits"`
	// UpToDate: everything of From is in Into already.
	UpToDate bool `json:"up_to_date"`
	// FastForward: Into has nothing of its own, so it can just move to From.
	FastForward bool `json:"fast_forward"`
	// Conflicts: files a real merge would stop on (empty = clean).
	Conflicts []string `json:"conflicts"`
	// Checked: the conflict check ran (false on git older than 2.38).
	Checked bool `json:"checked"`
}

// PreviewMerge previews merging from into the current HEAD.
func (g Git) PreviewMerge(ctx context.Context, dir, from string) (MergePreview, error) {
	if !validRev(from) {
		return MergePreview{}, ErrBadName
	}
	p := MergePreview{Into: "HEAD", From: from, Conflicts: []string{}}
	behind, ahead, err := g.leftRight(ctx, dir, "HEAD", from)
	if err != nil {
		return p, err
	}
	p.Commits = ahead
	p.UpToDate = ahead == 0
	p.FastForward = ahead > 0 && behind == 0
	if p.UpToDate || p.FastForward {
		p.Checked = true
		return p, nil
	}
	out, err := g.read(ctx, dir, nil, []string{"merge-tree", "--write-tree", "--name-only", "--no-messages",
		"--end-of-options", "HEAD", from}, 1)
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && (strings.Contains(ge.Stderr, "usage") || strings.Contains(ge.Stderr, "unknown option")) {
			return p, nil // git < 2.38
		}
		return p, err
	}
	p.Checked = true
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	for _, l := range lines[1:] { // first line: the tree
		if l != "" {
			p.Conflicts = append(p.Conflicts, l)
		}
	}
	return p, nil
}
