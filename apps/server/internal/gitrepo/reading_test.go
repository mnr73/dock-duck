package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readingRepo: old.txt (3 commits) renamed to "new name.txt" (1 more), a second
// author, a binary file and a merge.
func readingRepo(t *testing.T) (Git, string) {
	t.Helper()
	g := testGit(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	write(t, filepath.Join(dir, "old.txt"), "a\nb\nc\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-qm", "add old")
	write(t, filepath.Join(dir, "old.txt"), "a\nB\nc\nd\n")
	gitT(t, dir, "commit", "-qam", "edit old")
	gitT(t, dir, "mv", "old.txt", "new name.txt")
	gitT(t, dir, "commit", "-qm", "rename")
	write(t, filepath.Join(dir, "new name.txt"), "a\nB\nc\nd\ne\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "-c", "user.name=Other", "-c", "user.email=other@example.com",
		"commit", "-q", "--author=Other <other@example.com>", "-m", "add e")
	write(t, filepath.Join(dir, "img.bin"), "\x00\x01\x02binary")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-qm", "binary")
	return g, dir
}

func TestFileLogFollowsRenames(t *testing.T) {
	g, dir := readingRepo(t)
	h, err := g.FileLog(ctx(t), dir, "new name.txt", "", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range h.Commits {
		got = append(got, c.Subject+"|"+c.Path+"|"+c.OldPath)
	}
	want := []string{"add e|new name.txt|", "rename|new name.txt|old.txt", "edit old|old.txt|", "add old|old.txt|"}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Fatalf("history:\n got %v\nwant %v", got, want)
	}
	if c := h.Commits[2]; c.Added != 2 || c.Removed != 1 {
		t.Errorf("edit old numstat: +%d -%d", c.Added, c.Removed)
	}
	if h.Commits[0].Author != "Other" {
		t.Errorf("author: %q", h.Commits[0].Author)
	}
	// paging
	p, err := g.FileLog(ctx(t), dir, "new name.txt", "", 1, 2)
	if err != nil || len(p.Commits) != 2 || !p.More || p.Commits[0].Subject != "rename" {
		t.Fatalf("page: %+v %v", p, err)
	}
	for _, bad := range []string{"../x", "/etc/passwd", ""} {
		if _, err := g.FileLog(ctx(t), dir, bad, "", 0, 10); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := g.FileLog(ctx(t), dir, "a", "--output=/tmp/x", 0, 10); !errors.Is(err, ErrBadName) {
		t.Errorf("option as rev: %v", err)
	}
}

func TestBlameNamesTheCommitOfEachLine(t *testing.T) {
	g, dir := readingRepo(t)
	// uncommitted edits are never blamed: blame reads the commit
	write(t, filepath.Join(dir, "new name.txt"), "zzz\n")
	b, err := g.FileBlame(ctx(t), dir, "new name.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Lines) != 5 {
		t.Fatalf("lines: %+v", b.Lines)
	}
	subj := func(i int) string { return b.Commits[b.Lines[i].Hash].Subject }
	for i, want := range []string{"add old", "edit old", "add old", "edit old", "add e"} {
		if subj(i) != want {
			t.Errorf("line %d (%q): %q, want %q", i+1, b.Lines[i].Text, subj(i), want)
		}
	}
	first := b.Commits[b.Lines[0].Hash]
	if first.Path != "old.txt" || first.Author != "Test" || first.Time == 0 || first.Email != "t@example.com" {
		t.Errorf("first commit: %+v", first)
	}
	if last := b.Commits[b.Lines[4].Hash]; last.Author != "Other" {
		t.Errorf("last author: %+v", last)
	}
	if b.Lines[2].Orig != 3 || b.Lines[2].Text != "c" {
		t.Errorf("line 3: %+v", b.Lines[2])
	}
	// at an older revision, under the old name
	editOld := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD~3"))
	old, err := g.FileBlame(ctx(t), dir, "old.txt", editOld)
	if err != nil || len(old.Lines) != 4 {
		t.Fatalf("old: %+v %v", old, err)
	}
	if _, err := g.FileBlame(ctx(t), dir, "nope.txt", ""); !errors.Is(err, ErrNotInRev) {
		t.Errorf("missing file: %v", err)
	}
	bin, err := g.FileBlame(ctx(t), dir, "img.bin", "")
	if err != nil || !bin.Binary || len(bin.Lines) != 0 {
		t.Errorf("binary: %+v %v", bin, err)
	}
}

func TestFilesListsTheTree(t *testing.T) {
	g, dir := readingRepo(t)
	write(t, filepath.Join(dir, "untracked.txt"), "x")
	l, err := g.Files(ctx(t), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(l.Files, ",") != "a.txt,img.bin,new name.txt" {
		t.Errorf("files: %v", l.Files)
	}
	empty := newRepo(t, filepath.Join(t.TempDir(), "e"))
	gitT(t, empty, "checkout", "-q", "--orphan", "fresh")
	gitT(t, empty, "rm", "-rqf", ".")
	if l, err := g.Files(ctx(t), empty, ""); err != nil || len(l.Files) != 0 {
		t.Errorf("empty: %+v %v", l, err)
	}
}

func TestActivityCountsWeeksAndPeople(t *testing.T) {
	g := testGit(t)
	dir := filepath.Join(t.TempDir(), "r")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	now := time.Now()
	// and an old first commit, so "too old" is not the root
	commitAt := func(who string, at time.Time, msg string) {
		cmd := execGit(dir, "commit", "-q", "--allow-empty", "-m", msg, "--author="+who)
		d := at.Format(time.RFC3339)
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	commitAt("Ann <ANN@example.com>", now.AddDate(0, 0, -9), "ann 1") // same person, other case
	// an old author date in the middle (a rebased commit): the walk must go on past it
	commitAt("Bob <bob@example.com>", now.AddDate(0, 0, -400), "too old")
	commitAt("Ann <ann@example.com>", now.AddDate(0, 0, -8), "ann 2")
	gitT(t, dir, "checkout", "-qb", "side")
	commitAt("Cy <cy@example.com>", now.AddDate(0, 0, -1), "side")
	gitT(t, dir, "checkout", "-q", "main")
	gitT(t, dir, "merge", "-q", "--no-ff", "-m", "merge", "side")

	a, err := g.Activity(ctx(t), dir, "", 4, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Weeks) != 4 || a.Total != 3 { // Ann x2, Cy; Bob too old; merge left out
		t.Fatalf("activity: %+v", a)
	}
	sum := 0
	for _, n := range a.Weeks {
		sum += n
	}
	if sum != a.Total {
		t.Errorf("weeks %v sum %d != %d", a.Weeks, sum, a.Total)
	}
	if a.Contributors[0].Name != "Ann" || a.Contributors[0].Commits != 2 || len(a.Contributors) != 2 {
		t.Errorf("contributors: %+v", a.Contributors)
	}
	wd, hr := 0, 0
	for _, n := range a.Weekdays {
		wd += n
	}
	for _, n := range a.Hours {
		hr += n
	}
	if wd != a.Total || hr != a.Total {
		t.Errorf("weekdays %v hours %v", a.Weekdays, a.Hours)
	}
	if time.Unix(a.Since, 0).UTC().Weekday() != time.Monday {
		t.Errorf("weeks start on %v", time.Unix(a.Since, 0).UTC().Weekday())
	}
	if _, err := g.Activity(ctx(t), dir, "-n1", 4, now); !errors.Is(err, ErrBadName) {
		t.Errorf("bad rev: %v", err)
	}
}

func TestParseFileLogWithoutNumstat(t *testing.T) {
	// a commit that only changed the mode (no numstat line) still parses
	s := "\x1e" + strings.Repeat("a", 40) + "\x00N\x00e\x001\x00subj\x00\n"
	l := parseFileLog(s)
	if len(l) != 1 || l[0].Subject != "subj" {
		t.Fatalf("%+v", l)
	}
}
