package gitrepo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cloneOf makes a bare "origin" from src and a clone of it, so upstreams are real.
func cloneOf(t *testing.T, src, dst string) string {
	t.Helper()
	bare := dst + ".git"
	gitT(t, filepath.Dir(src), "clone", "-q", "--bare", src, bare)
	gitT(t, filepath.Dir(src), "clone", "-q", bare, dst)
	return dst
}

func commitFile(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	write(t, filepath.Join(dir, name), content)
	gitT(t, dir, "add", "--", name)
	gitT(t, dir, "commit", "-qm", msg)
}

func TestOverviewStates(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	tmp := t.TempDir()
	src := newRepo(t, filepath.Join(tmp, "src"))
	dir := cloneOf(t, src, filepath.Join(tmp, "work"))
	// ahead 2, behind 1 against origin/main
	commitFile(t, src, "s.txt", "s\n", "upstream change")
	gitT(t, src, "push", "-q", dir+".git", "main")
	gitT(t, dir, "fetch", "-q")
	commitFile(t, dir, "l1.txt", "1\n", "local one")
	commitFile(t, dir, "l2.txt", "2\n", "local two")
	// staged 1, modified 1, untracked 2, stash 1
	write(t, filepath.Join(dir, "a.txt"), "one\nstash me\n")
	gitT(t, dir, "stash", "-q")
	write(t, filepath.Join(dir, "l1.txt"), "1 changed\n")
	write(t, filepath.Join(dir, "staged.txt"), "x\n")
	gitT(t, dir, "add", "staged.txt")
	write(t, filepath.Join(dir, "u1.txt"), "u\n")
	write(t, filepath.Join(dir, "sub", "u2.txt"), "u\n")

	o := g.overview(c, Found{ID: "w", Dir: dir}, BaseDefault)
	if o.Problem != "" {
		t.Fatal(o.Problem)
	}
	if o.Branch != "main" || o.Detached || o.Upstream != "origin/main" {
		t.Errorf("branch: %+v", o)
	}
	if o.Ahead != 2 || o.Behind != 1 {
		t.Errorf("ahead/behind = %d/%d, want 2/1", o.Ahead, o.Behind)
	}
	if o.Staged != 1 || o.Modified != 1 || o.Untracked != 2 || o.Stashes != 1 || o.Conflicts != 0 {
		t.Errorf("counts: staged %d modified %d untracked %d stashes %d", o.Staged, o.Modified, o.Untracked, o.Stashes)
	}
	if o.Last == nil || o.Last.Subject != "local two" || o.Last.Author != "Test" {
		t.Errorf("last commit: %+v", o.Last)
	}
	if o.FetchedAt == nil {
		t.Error("a repository that fetched has fetched_at")
	}
	if o.Base != "main" || o.BaseAhead != 0 || o.BaseBehind != 0 {
		t.Errorf("on the default branch itself: base %q %d/%d", o.Base, o.BaseAhead, o.BaseBehind)
	}

	// a feature branch: base counts against main
	gitT(t, dir, "stash", "-q", "-u")
	gitT(t, dir, "checkout", "-q", "-b", "feature/x")
	commitFile(t, dir, "f.txt", "f\n", "feature work")
	o = g.overview(c, Found{ID: "w", Dir: dir}, BaseDefault)
	if o.Branch != "feature/x" || o.Upstream != "" || o.Base != "main" || o.BaseAhead != 1 || o.BaseBehind != 0 {
		t.Errorf("feature branch: %+v", o)
	}

	// detached
	gitT(t, dir, "checkout", "-q", "--detach", "HEAD~1")
	o = g.overview(c, Found{ID: "w", Dir: dir}, BaseDefault)
	if !o.Detached || o.Branch != "" || len(o.Head) != 7 {
		t.Errorf("detached: %+v", o)
	}
}

func TestUpstreamGoneAndNoCommits(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	tmp := t.TempDir()
	src := newRepo(t, filepath.Join(tmp, "src"))
	gitT(t, src, "branch", "topic")
	dir := cloneOf(t, src, filepath.Join(tmp, "work"))
	gitT(t, dir, "checkout", "-q", "-b", "topic", "--track", "origin/topic")
	gitT(t, tmp, "--git-dir="+filepath.Join(tmp, "work.git"), "branch", "-D", "topic")
	gitT(t, dir, "fetch", "-q", "--prune")
	o := g.overview(c, Found{Dir: dir}, BaseDefault)
	if !o.UpstreamGone || o.Upstream != "origin/topic" {
		t.Errorf("upstream gone: %+v", o)
	}

	empty := filepath.Join(tmp, "empty")
	_ = os.MkdirAll(empty, 0o755)
	gitT(t, empty, "init", "-q", "-b", "main")
	write(t, filepath.Join(empty, "new.txt"), "x\n")
	o = g.overview(c, Found{Dir: empty}, BaseDefault)
	if o.Problem != "" || o.Branch != "main" || o.Head != "" || o.Last != nil || o.Untracked != 1 {
		t.Errorf("no commits yet: %+v", o)
	}
	page, err := g.Log(c, empty, LogOptions{})
	if err != nil || len(page.Commits) != 0 {
		t.Errorf("log of an empty repository: %v %+v", err, page)
	}
}

func TestRebaseAndConflictProgress(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	commitFile(t, dir, "a.txt", "main side\n", "main 2")
	gitT(t, dir, "checkout", "-q", "-b", "side", "HEAD~1")
	commitFile(t, dir, "a.txt", "side one\n", "side 1")
	commitFile(t, dir, "b.txt", "b\n", "side 2")
	// the rebase stops at the first commit with a conflict
	cmd := []string{"rebase", "main"}
	_ = runAllowFail(dir, cmd...)
	o := g.overview(c, Found{Dir: dir}, BaseDefault)
	if o.Progress == nil || o.Progress.Kind != "rebase" || o.Progress.Step != 1 || o.Progress.Total != 2 || o.Progress.Branch != "side" {
		t.Fatalf("rebase progress: %+v", o.Progress)
	}
	if o.Conflicts != 1 || !o.Detached {
		t.Errorf("conflict during rebase: %+v", o)
	}
	ch, err := (&Service{Git: g}).Changes(c, Found{Dir: dir})
	if err != nil || len(ch.Conflicts) != 1 || ch.Conflicts[0].Path != "a.txt" || ch.Conflicts[0].Status != "U" {
		t.Errorf("changes: %v %+v", err, ch)
	}
	_ = runAllowFail(dir, "rebase", "--abort")

	// merge conflict
	_ = runAllowFail(dir, "merge", "main")
	o = g.overview(c, Found{Dir: dir}, BaseDefault)
	if o.Progress == nil || o.Progress.Kind != "merge" || o.Conflicts != 1 {
		t.Errorf("merge: %+v %+v", o.Progress, o)
	}
}

// runAllowFail runs git in dir and ignores its exit code (a stopped rebase exits 1).
func runAllowFail(dir string, args ...string) error {
	cmd := execGit(dir, args...)
	return cmd.Run()
}

func TestBaseChoice(t *testing.T) {
	r := refs{
		local:      map[string]bool{"main": true, "develop": true, "feature/x": true},
		remote:     map[string]bool{"origin/main": true, "origin/develop": true},
		originHead: "origin/main",
	}
	cases := []struct{ mode, override, upstream, want string }{
		{BaseDefault, "", "", "main"},
		{BaseDevelop, "", "", "develop"},
		{BaseUpstream, "", "origin/develop", "origin/develop"},
		{BaseUpstream, "", "", "main"}, // no upstream: fall back to the default branch
		{BaseDefault, "feature/x", "", "feature/x"},
		{BaseDefault, "gone-branch", "", "main"}, // an override that no longer exists is ignored
	}
	for _, c := range cases {
		if got := r.pickBase(c.mode, c.override, c.upstream); got != c.want {
			t.Errorf("pickBase(%q, %q, %q) = %q, want %q", c.mode, c.override, c.upstream, got, c.want)
		}
	}
	noOrigin := refs{local: map[string]bool{"master": true}, remote: map[string]bool{}}
	if got := noOrigin.pickBase(BaseDevelop, "", ""); got != "master" {
		t.Errorf("develop missing, no origin: %q", got)
	}
	if got := (refs{local: map[string]bool{}, remote: map[string]bool{}}).pickBase(BaseDefault, "", ""); got != "" {
		t.Errorf("nothing to compare with: %q", got)
	}
}

func TestATagNamedLikeTheBaseDoesNotConfuseTheCounts(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	gitT(t, dir, "tag", "main", "HEAD") // ambiguous short name
	gitT(t, dir, "checkout", "-q", "-b", "feature")
	commitFile(t, dir, "f.txt", "f\n", "f1")
	gitT(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "m.txt", "m\n", "m1")
	gitT(t, dir, "checkout", "-q", "feature")
	o := g.overview(c, Found{Dir: dir}, BaseDefault)
	if o.Base != "main" || o.BaseAhead != 1 || o.BaseBehind != 1 {
		t.Errorf("with a tag named main: %+v", o)
	}
}

func TestLogGraphRefsAndPaging(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	gitT(t, dir, "checkout", "-q", "-b", "side")
	commitFile(t, dir, "s.txt", "s\n", "side work")
	gitT(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "m.txt", "m\n", "main work")
	gitT(t, dir, "merge", "-q", "--no-ff", "-m", "Merge side", "side")
	gitT(t, dir, "tag", "-a", "v1.0", "-m", "release")

	page, err := g.Log(c, dir, LogOptions{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Commits) != 2 || !page.More {
		t.Fatalf("page 1: %d more=%v", len(page.Commits), page.More)
	}
	top := page.Commits[0]
	if top.Subject != "Merge side" || len(top.Parents) != 2 {
		t.Errorf("merge commit: %+v", top)
	}
	kinds := map[string]string{}
	for _, r := range top.Refs {
		kinds[r.Name] = r.Kind
	}
	if kinds["HEAD"] != "head" || kinds["main"] != "local" || kinds["v1.0"] != "tag" {
		t.Errorf("refs: %+v", top.Refs)
	}
	rest, err := g.Log(c, dir, LogOptions{Skip: 2, Limit: 10})
	if err != nil || len(rest.Commits) != 2 || rest.More {
		t.Errorf("page 2: %v %d more=%v", err, len(rest.Commits), rest.More)
	}
	// one branch only
	side, _ := g.Log(c, dir, LogOptions{Rev: "side"})
	if len(side.Commits) != 2 || side.Commits[0].Subject != "side work" {
		t.Errorf("log side: %+v", side.Commits)
	}
	// file history follows a rename
	gitT(t, dir, "mv", "s.txt", "renamed.txt")
	gitT(t, dir, "commit", "-qm", "rename")
	hist, err := g.Log(c, dir, LogOptions{Path: "renamed.txt"})
	if err != nil || len(hist.Commits) != 2 {
		t.Errorf("file history with --follow: %v %d", err, len(hist.Commits))
	}
}

func TestShowAndDiffs(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	root := gitT(t, dir, "rev-parse", "HEAD")
	write(t, filepath.Join(dir, "a.txt"), "one\ntwo\n")
	write(t, filepath.Join(dir, "bin.dat"), "\x00\x01\x02")
	gitT(t, dir, "mv", "a.txt", "b.txt")
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-qm", "rename and grow", "-m", "Body line one.\n\nRefs #1")
	head := gitT(t, dir, "rev-parse", "HEAD")

	d, err := g.Show(c, dir, head)
	if err != nil {
		t.Fatal(err)
	}
	if d.Subject != "rename and grow" || !strings.Contains(d.Body, "Refs #1") || len(d.Parents) != 1 {
		t.Errorf("show: %+v", d)
	}
	byPath := map[string]FileStat{}
	for _, f := range d.Files {
		byPath[f.Path] = f
	}
	if b := byPath["b.txt"]; b.Status != "R" || b.Orig != "a.txt" || b.Added != 1 || b.Removed != 0 {
		t.Errorf("rename stat: %+v (all %+v)", b, d.Files)
	}
	if b := byPath["bin.dat"]; b.Status != "A" || b.Added != -1 {
		t.Errorf("binary stat: %+v", b)
	}
	// root commit: against the empty tree
	r, err := g.Show(c, dir, root)
	if err != nil || len(r.Files) != 1 || r.Files[0].Status != "A" {
		t.Errorf("root commit: %v %+v", err, r.Files)
	}
	rd, err := g.FileDiff(c, dir, DiffCommit, "a.txt", "", root, 3)
	if err != nil || !strings.Contains(rd.Patch, "+one") {
		t.Errorf("diff of the root commit: %v %q", err, rd.Patch)
	}

	// working tree, index, untracked
	write(t, filepath.Join(dir, "b.txt"), "one\ntwo\nthree\n")
	un, err := g.FileDiff(c, dir, DiffUnstaged, "b.txt", "", "", 3)
	if err != nil || !strings.Contains(un.Patch, "+three") {
		t.Errorf("unstaged: %v %q", err, un.Patch)
	}
	gitT(t, dir, "add", "b.txt")
	st, err := g.FileDiff(c, dir, DiffStaged, "b.txt", "", "", 3)
	if err != nil || !strings.Contains(st.Patch, "+three") {
		t.Errorf("staged: %v %q", err, st.Patch)
	}
	write(t, filepath.Join(dir, "new file.txt"), "hello\n")
	nu, err := g.FileDiff(c, dir, DiffUntracked, "new file.txt", "", "", 3)
	if err != nil || !strings.Contains(nu.Patch, "+hello") {
		t.Errorf("untracked: %v %q", err, nu.Patch)
	}
	bd, err := g.FileDiff(c, dir, DiffCommit, "bin.dat", "", head, 3)
	if err != nil || !bd.Binary {
		t.Errorf("binary diff: %v %+v", err, bd)
	}
}

func TestBranchesTagsStashesRemotes(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	tmp := t.TempDir()
	src := newRepo(t, filepath.Join(tmp, "src"))
	gitT(t, src, "branch", "develop")
	dir := cloneOf(t, src, filepath.Join(tmp, "work"))
	gitT(t, dir, "checkout", "-q", "-b", "feature/merged")
	gitT(t, dir, "checkout", "-q", "-b", "feature/open")
	commitFile(t, dir, "o.txt", "o\n", "open work")
	commitFile(t, dir, "o2.txt", "o\n", "more open work")
	gitT(t, dir, "tag", "-a", "v2", "-m", "two")
	gitT(t, dir, "tag", "light")
	write(t, filepath.Join(dir, "o.txt"), "stash\n")
	write(t, filepath.Join(dir, "o2.txt"), "stash\n")
	gitT(t, dir, "stash", "push", "-q", "-m", "wip rounding")

	list, base, err := g.Branches(c, dir, BaseDefault)
	if err != nil {
		t.Fatal(err)
	}
	if base != "main" {
		t.Errorf("base = %q", base)
	}
	by := map[string]Branch{}
	for _, b := range list {
		by[b.Name] = b
	}
	if b := by["feature/open"]; !b.Current || b.BaseAhead != 2 || b.Merged || b.Last.Subject != "more open work" {
		t.Errorf("feature/open: %+v", b)
	}
	if b := by["feature/merged"]; !b.Merged || b.Current {
		t.Errorf("feature/merged: %+v", b)
	}
	if b := by["main"]; b.Upstream != "origin/main" {
		t.Errorf("main tracking: %+v", b)
	}
	if b, ok := by["origin/develop"]; !ok || !b.Remote {
		t.Errorf("remote branch: %+v", b)
	}
	if _, ok := by["origin/HEAD"]; ok {
		t.Error("origin/HEAD is not a branch")
	}

	tags, err := g.Tags(c, dir)
	if err != nil || len(tags) != 2 {
		t.Fatalf("tags: %v %+v", err, tags)
	}
	head := gitT(t, dir, "rev-parse", "HEAD")
	for _, tg := range tags {
		if tg.Hash != head {
			t.Errorf("tag %s points at %s, want the commit %s (annotated tags are peeled)", tg.Name, tg.Hash, head)
		}
	}

	st, err := g.Stashes(c, dir)
	if err != nil || len(st) != 1 || st[0].Message != "wip rounding" || st[0].Branch != "feature/open" || st[0].Files != 2 || st[0].Index != 0 {
		t.Errorf("stashes: %v %+v", err, st)
	}

	gitT(t, dir, "remote", "add", "tok", "https://user:s3cret-token@git.example.com/x.git")
	gitT(t, dir, "remote", "add", "bare", "https://ghp_abcdef@github.com/x.git")
	rem, err := g.Remotes(c, dir)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, r := range rem {
		all += r.Name + "=" + r.URL + " "
	}
	if strings.Contains(all, "s3cret") || strings.Contains(all, "ghp_abcdef") {
		t.Errorf("a credential reached the answer: %s", all)
	}
	if !strings.Contains(all, "tok=https://user:***@git.example.com/x.git") || !strings.Contains(all, "bare=https://***@github.com/x.git") {
		t.Errorf("masked urls: %s", all)
	}
}

func TestMaskURLKeepsSSHUsers(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:mnr73/dock-duck.git":           "git@github.com:mnr73/dock-duck.git",
		"ssh://git@git.shivadev.ir:2424/it/wallet.git": "ssh://git@git.shivadev.ir:2424/it/wallet.git",
		"https://github.com/mnr73/dock-duck.git":       "https://github.com/mnr73/dock-duck.git",
		"https://a:b@h/x":                              "https://a:***@h/x",
	} {
		if got := MaskURL(in); got != want {
			t.Errorf("MaskURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNamesFromTheBrowserAreChecked(t *testing.T) {
	for _, bad := range []string{"", "--output=/tmp/x", "-n", "main..dev", "a b", "HEAD@{1}", "x~1", "x^", "../x", "/abs", "a:b", "x.lock", "a\nb"} {
		if validRev(bad) {
			t.Errorf("validRev(%q) accepted", bad)
		}
	}
	for _, good := range []string{"main", "feature/packages-ui", "origin/fix/invoice-rounding", "v2.14.0", "a7c41e2", "HEAD"} {
		if !validRev(good) {
			t.Errorf("validRev(%q) refused", good)
		}
	}
	for _, bad := range []string{"", "/etc/passwd", "../x", "a/../../b", "a\x00b"} {
		if validPath(bad) {
			t.Errorf("validPath(%q) accepted", bad)
		}
	}
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	if _, err := g.Log(c, dir, LogOptions{Rev: "--output=" + filepath.Join(dir, "pwned")}); err != ErrBadName {
		t.Errorf("an option as a revision: %v", err)
	}
	if _, err := g.FileDiff(c, dir, DiffUnstaged, "../../etc/passwd", "", "", 3); err != ErrBadName {
		t.Errorf("a path outside: %v", err)
	}
	// a path that looks like a pathspec pattern is taken literally
	if _, err := g.FileDiff(c, dir, DiffUnstaged, ":(glob)**", "", "", 3); err != nil {
		t.Errorf("a magic-looking path must just be a (missing) file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); err == nil {
		t.Error("an option reached git")
	}
}

func TestDiscoverFindsNestedRepositoriesAndSkipsDependencies(t *testing.T) {
	testGit(t)
	tmp := t.TempDir()
	newRepo(t, filepath.Join(tmp, "a"))
	newRepo(t, filepath.Join(tmp, "a", "nested"))
	newRepo(t, filepath.Join(tmp, "group", "b"))
	newRepo(t, filepath.Join(tmp, "x", "node_modules", "dep"))
	newRepo(t, filepath.Join(tmp, ".hidden", "c"))
	newRepo(t, filepath.Join(tmp, "d1", "d2", "d3", "d4", "too-deep"))
	// a worktree: `.git` is a file
	gitT(t, filepath.Join(tmp, "a"), "worktree", "add", "-q", filepath.Join(tmp, "wt"))

	svc := &Service{Store: storeWith(t, tmp), Git: Git{}}
	list, err := svc.Repos(ctx(t), false)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range list {
		rel, _ := filepath.Rel(tmp, f.Dir)
		names = append(names, rel)
	}
	got := strings.Join(names, " ")
	if got != "a a/nested group/b wt" {
		t.Errorf("found %q", got)
	}
	o, err := svc.Overview(ctx(t), false)
	if err != nil || len(o) != 4 {
		t.Fatalf("overview: %v %d", err, len(o))
	}
	for _, r := range o {
		if r.Problem != "" {
			t.Errorf("%s: %s", r.Dir, r.Problem)
		}
	}
}

func TestSearchMessageAuthorAndHash(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	commitFile(t, dir, "a1.txt", "1\n", "Fix invoice rounding")
	gitT(t, dir, "commit", "-q", "--allow-empty", "--author", "Sara Karimi <sara@example.com>", "-m", "Add wallet ledger")
	commitFile(t, dir, "a2.txt", "2\n", "Refactor totals (.*) regex chars")
	gitT(t, dir, "stash", "list") // no stash; refs/stash must never matter
	all, _ := g.Log(c, dir, LogOptions{})

	byMsg, err := g.Search(c, dir, "INVOICE", "", false)
	if err != nil || len(byMsg.Hashes) != 1 {
		t.Fatalf("message, case-insensitive: %v %+v", err, byMsg)
	}
	byAuthor, _ := g.Search(c, dir, "sara@example", "", false)
	if len(byAuthor.Hashes) != 1 || byAuthor.Hashes[0] != all.Commits[1].Hash {
		t.Errorf("author: %+v", byAuthor)
	}
	// literal, not a regular expression
	lit, _ := g.Search(c, dir, "(.*)", "", false)
	if len(lit.Hashes) != 1 || lit.Hashes[0] != all.Commits[0].Hash {
		t.Errorf("literal: %+v", lit)
	}
	h := all.Commits[2].Hash
	byHash, _ := g.Search(c, dir, h[:8], "", false)
	if len(byHash.Hashes) != 1 || byHash.Hashes[0] != h {
		t.Errorf("hash prefix: %+v", byHash)
	}
	// message OR author, in graph order (newest first)
	both, _ := g.Search(c, dir, "a", "", false)
	if len(both.Hashes) < 3 || both.Hashes[0] != all.Commits[0].Hash {
		t.Errorf("order: %+v", both)
	}
	if none, _ := g.Search(c, dir, "nothing-like-this", "", false); len(none.Hashes) != 0 {
		t.Errorf("no match: %+v", none)
	}
	for _, bad := range []string{"", "a\nb", strings.Repeat("x", 201)} {
		if _, err := g.Search(c, dir, bad, "", false); err != ErrBadName {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := g.Search(c, dir, "x", "--all", false); err != ErrBadName {
		t.Errorf("an option as rev: %v", err)
	}
}

func TestLogLeavesStashesOut(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	write(t, filepath.Join(dir, "a.txt"), "dirty\n")
	gitT(t, dir, "stash", "-q")
	page, _ := g.Log(c, dir, LogOptions{})
	for _, cm := range page.Commits {
		if strings.Contains(cm.Subject, "WIP on") || strings.HasPrefix(cm.Subject, "index on") {
			t.Errorf("a stash commit in the graph: %q", cm.Subject)
		}
	}
}

func TestOverviewCountsBranchesAheadAndBehind(t *testing.T) {
	g := testGit(t)
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "o.git")
	gitT(t, tmp, "init", "-q", "--bare", "-b", "main", bare)
	dir := newRepo(t, filepath.Join(tmp, "r"))
	gitT(t, dir, "remote", "add", "origin", bare)
	gitT(t, dir, "push", "-q", "-u", "origin", "main")
	for _, b := range []string{"feat", "old"} {
		gitT(t, dir, "branch", b)
		gitT(t, dir, "push", "-q", "-u", "origin", b)
	}
	gitT(t, dir, "branch", "local-only")
	gitT(t, dir, "switch", "-q", "feat")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "f1")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "f2")
	// old falls behind: the remote moves on
	gitT(t, dir, "switch", "-q", "old")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "o1")
	gitT(t, dir, "push", "-q")
	gitT(t, dir, "reset", "-q", "--hard", "HEAD~1")
	gitT(t, dir, "switch", "-q", "main")

	o := g.overview(ctx(t), Found{ID: "r", Dir: dir}, BaseDefault)
	if o.Branches != 4 || o.BranchesLocal != 1 {
		t.Fatalf("branches %d local-only %d", o.Branches, o.BranchesLocal)
	}
	if len(o.BranchesAhead) != 1 || o.BranchesAhead[0] != (BranchSync{Name: "feat", Ahead: 2}) {
		t.Errorf("ahead: %+v", o.BranchesAhead)
	}
	if len(o.BranchesBehind) != 1 || o.BranchesBehind[0] != (BranchSync{Name: "old", Behind: 1}) {
		t.Errorf("behind: %+v", o.BranchesBehind)
	}
	if a, b := parseTrack("ahead 3, behind 12"); a != 3 || b != 12 {
		t.Errorf("parseTrack: %d %d", a, b)
	}
}
