package gitrepo

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// withRemote makes a repository with an "origin" that is a local bare repository,
// both pushed to: main tracks origin/main.
func withRemote(t *testing.T) (*Service, Found, string, string) {
	t.Helper()
	g := testGit(t)
	tmp := t.TempDir()
	bare := filepath.Join(tmp, "origin.git")
	gitT(t, tmp, "init", "-q", "--bare", "-b", "main", bare)
	dir := newRepo(t, filepath.Join(tmp, "r"))
	gitT(t, dir, "remote", "add", "origin", bare)
	gitT(t, dir, "push", "-q", "-u", "origin", "main")
	svc := &Service{Store: storeWith(t, tmp), Git: g}
	return svc, Found{ID: "r", Name: "r", Dir: dir}, dir, bare
}

func head(t *testing.T, dir string) string { return gitT(t, dir, "rev-parse", "--abbrev-ref", "HEAD") }

func TestCheckoutRefusesDirtyUnlessStashOrCarry(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	gitT(t, dir, "branch", "feat")
	write(t, filepath.Join(dir, "a.txt"), "dirty\n")

	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "feat"}); !errors.Is(err, ErrDirty) {
		t.Fatalf("dirty checkout: %v", err)
	}
	if head(t, dir) != "main" {
		t.Fatal("must still be on main")
	}
	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "feat", Stash: true}); err != nil {
		t.Fatal(err)
	}
	if head(t, dir) != "feat" {
		t.Errorf("on %s", head(t, dir))
	}
	if list := gitT(t, dir, "stash", "list"); !strings.Contains(list, "DockDuck: before switching to feat") {
		t.Errorf("stash: %q", list)
	}
	if st := gitT(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("working tree after stash: %q", st)
	}
	// carry: a change that does not conflict goes along
	write(t, filepath.Join(dir, "new.txt"), "n\n")
	gitT(t, dir, "add", "new.txt")
	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "main", Carry: true}); err != nil {
		t.Fatal(err)
	}
	if head(t, dir) != "main" || !strings.Contains(gitT(t, dir, "status", "--porcelain"), "new.txt") {
		t.Errorf("carry: %s %q", head(t, dir), gitT(t, dir, "status", "--porcelain"))
	}
	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "--orphan"}); !errors.Is(err, ErrBadName) {
		t.Errorf("an option as branch: %v", err)
	}
	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "nope", Carry: true}); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown branch: %v", err)
	}
}

func TestCheckoutARemoteBranchCreatesATrackingBranch(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	// someone else pushed feat/x
	other := filepath.Join(t.TempDir(), "other")
	gitT(t, filepath.Dir(other), "clone", "-q", bare, other)
	gitT(t, other, "config", "user.name", "O")
	gitT(t, other, "config", "user.email", "o@example.com")
	gitT(t, other, "switch", "-q", "-c", "feat/x")
	gitT(t, other, "commit", "-q", "--allow-empty", "-m", "x")
	gitT(t, other, "push", "-q", "origin", "feat/x")
	gitT(t, dir, "fetch", "-q")

	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "origin/feat/x"}); err != nil {
		t.Fatal(err)
	}
	if head(t, dir) != "feat/x" {
		t.Errorf("on %s", head(t, dir))
	}
	if up := gitT(t, dir, "rev-parse", "--abbrev-ref", "@{upstream}"); up != "origin/feat/x" {
		t.Errorf("upstream %q", up)
	}
	// again from main: switches to the existing local branch
	gitT(t, dir, "switch", "-q", "main")
	if err := svc.Checkout(c, f, CheckoutOptions{Branch: "origin/feat/x"}); err != nil || head(t, dir) != "feat/x" {
		t.Errorf("second time: %v %s", err, head(t, dir))
	}
}

func TestBranchCreateRenameDelete(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	first := gitT(t, dir, "rev-list", "--max-parents=0", "HEAD")
	if err := svc.CreateBranch(c, f, "fix/vat", first, false); err != nil {
		t.Fatal(err)
	}
	if got := gitT(t, dir, "rev-parse", "fix/vat"); got != first {
		t.Errorf("at %s", got)
	}
	if head(t, dir) != "main" {
		t.Error("must not check it out")
	}
	if err := svc.CreateBranch(c, f, "fix/vat", "", false); !errors.Is(err, ErrBranchExists) {
		t.Errorf("exists: %v", err)
	}
	for _, bad := range []string{"-x", "a..b", "a b", "HEAD", "refs/heads/x", "x.lock", "abc123"} {
		if err := svc.CreateBranch(c, f, bad, "", false); !errors.Is(err, ErrBadName) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := svc.CreateBranch(c, f, "work", "", true); err != nil || head(t, dir) != "work" {
		t.Errorf("create and check out: %v %s", err, head(t, dir))
	}
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "only on work")
	gitT(t, dir, "switch", "-q", "main")

	if err := svc.RenameBranch(c, f, "work", "work2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameBranch(c, f, "work2", "fix/vat"); !errors.Is(err, ErrBranchExists) {
		t.Errorf("rename onto existing: %v", err)
	}
	// not merged: refused without force
	if err := svc.DeleteBranch(c, f, "work2", false); !errors.Is(err, ErrNotMerged) {
		t.Errorf("unmerged delete: %v", err)
	}
	if err := svc.DeleteBranch(c, f, "work2", true); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteBranch(c, f, "fix/vat", false); err != nil {
		t.Errorf("merged delete: %v", err)
	}
	if out := gitT(t, dir, "branch", "--format=%(refname:short)"); out != "main" {
		t.Errorf("branches left: %q", out)
	}
}

func TestStashSaveApplyPopDropChecksTheHash(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	if err := svc.StashSave(c, f, "", false); !errors.Is(err, ErrNotChanged) {
		t.Errorf("clean stash: %v", err)
	}
	write(t, filepath.Join(dir, "a.txt"), "stashed\n")
	if err := svc.StashSave(c, f, "first", false); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "u.txt"), "untracked\n")
	if err := svc.StashSave(c, f, "second", true); err != nil {
		t.Fatal(err)
	}
	if st := gitT(t, dir, "status", "--porcelain"); st != "" {
		t.Fatalf("after stashes: %q", st)
	}
	list, _ := svc.Git.Stashes(c, dir)
	if len(list) != 2 || list[0].Message != "second" {
		t.Fatalf("list: %+v", list)
	}
	// stash@{0} is "second"; a hash of "first" at index 0 is stale
	if err := svc.StashAction(c, f, "pop", 0, list[1].Hash); !errors.Is(err, ErrStale) {
		t.Errorf("stale hash: %v", err)
	}
	if err := svc.StashAction(c, f, "apply", 1, list[1].Hash); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "stashed\n" {
		t.Errorf("apply: %q", b)
	}
	gitT(t, dir, "checkout", "--", "a.txt")
	if err := svc.StashAction(c, f, "pop", 0, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "u.txt")); err != nil {
		t.Error("pop should bring the untracked file back")
	}
	list, _ = svc.Git.Stashes(c, dir)
	if err := svc.StashAction(c, f, "drop", 0, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	if out := gitT(t, dir, "stash", "list"); out != "" {
		t.Errorf("stashes left: %q", out)
	}
	if err := svc.StashAction(c, f, "clear", 0, list[0].Hash); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown action: %v", err)
	}
}

func TestOpSpecBuildsSafeCommands(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	argv := func(op Op, o OpOptions) string {
		t.Helper()
		cmd, err := svc.OpSpec(c, f, op, o)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return strings.Join(cmd.Argv, " ")
	}
	if a := argv(OpPull, OpOptions{}); !strings.HasSuffix(a, "pull --ff-only") || !strings.Contains(a, "protocol.ext.allow=never") {
		t.Errorf("pull: %s", a)
	}
	if a := argv(OpPull, OpOptions{Rebase: true}); !strings.HasSuffix(a, "pull --rebase --autostash") {
		t.Errorf("pull rebase: %s", a)
	}
	if a := argv(OpPush, OpOptions{}); !strings.HasSuffix(a, " push") {
		t.Errorf("push with upstream: %s", a)
	}
	if a := argv(OpPush, OpOptions{Force: true}); !strings.Contains(a, "--force-with-lease") || strings.Contains(a, "--force ") {
		t.Errorf("force push: %s", a)
	}
	if a := argv(OpFetch, OpOptions{}); !strings.HasSuffix(a, "fetch --all --prune") {
		t.Errorf("fetch: %s", a)
	}
	if _, err := svc.OpSpec(c, f, OpFetch, OpOptions{Remote: "--upload-pack=touch"}); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown remote: %v", err)
	}
	// a new branch: the first push sets its upstream
	gitT(t, dir, "switch", "-q", "-c", "new-work")
	if a := argv(OpPush, OpOptions{}); !strings.HasSuffix(a, "push --set-upstream --end-of-options origin new-work") {
		t.Errorf("first push: %s", a)
	}
	if _, err := svc.OpSpec(c, f, OpPull, OpOptions{}); !errors.Is(err, ErrNoUpstream) {
		t.Errorf("pull without upstream: %v", err)
	}
	if a := argv(OpMerge, OpOptions{Rev: "main"}); !strings.HasSuffix(a, "merge --no-edit --end-of-options main") {
		t.Errorf("merge: %s", a)
	}
	if _, err := svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "--abort"}); !errors.Is(err, ErrBadName) {
		t.Errorf("merge an option: %v", err)
	}
	write(t, filepath.Join(dir, "a.txt"), "dirty\n")
	if _, err := svc.OpSpec(c, f, OpRebase, OpOptions{Rev: "main"}); !errors.Is(err, ErrDirty) {
		t.Errorf("rebase dirty: %v", err)
	}
	if _, err := svc.OpSpec(c, f, OpContinue, OpOptions{}); !errors.Is(err, ErrNothingInProgress) {
		t.Errorf("continue: %v", err)
	}
	gitT(t, dir, "checkout", "--", "a.txt")
	gitT(t, dir, "switch", "-q", "--detach", "HEAD")
	if _, err := svc.OpSpec(c, f, OpPush, OpOptions{}); !errors.Is(err, ErrDetached) {
		t.Errorf("push detached: %v", err)
	}
	if _, err := svc.OpSpec(c, f, Op("gc"), OpOptions{}); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown op: %v", err)
	}
}

// run executes an OpSpec command the way the terminal would (no pty here).
func run(t *testing.T, cmd CommitCommand) (string, error) {
	t.Helper()
	e := exec.Command(cmd.Argv[0], cmd.Argv[1:]...)
	e.Dir = cmd.Dir
	e.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := e.CombinedOutput()
	return string(out), err
}

func TestMergeConflictThenAbortAndContinue(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	gitT(t, dir, "switch", "-q", "-c", "side")
	write(t, filepath.Join(dir, "a.txt"), "side\n")
	gitT(t, dir, "commit", "-qam", "side")
	gitT(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "a.txt"), "main\n")
	gitT(t, dir, "commit", "-qam", "main")

	cmd, err := svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "side"})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err == nil {
		t.Fatalf("the merge should conflict: %s", out)
	}
	ov := svc.One(c, f)
	if ov.Progress == nil || ov.Progress.Kind != "merge" || ov.Conflicts != 1 {
		t.Fatalf("state: %+v %+v", ov.Progress, ov)
	}
	if _, err := svc.OpSpec(c, f, OpContinue, OpOptions{}); !errors.Is(err, ErrConflicts) {
		t.Errorf("continue with conflicts: %v", err)
	}
	if err := svc.Abort(c, f); err != nil {
		t.Fatal(err)
	}
	if ov := svc.One(c, f); ov.Progress != nil || ov.Conflicts != 0 {
		t.Errorf("after abort: %+v", ov)
	}
	// again, resolve, continue
	cmd, _ = svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "side"})
	_, _ = run(t, cmd)
	write(t, filepath.Join(dir, "a.txt"), "both\n")
	if err := svc.Stage(c, f, []string{"a.txt"}, false); err != nil {
		t.Fatal(err)
	}
	cmd, err = svc.OpSpec(c, f, OpContinue, OpOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("continue: %v %s", err, out)
	}
	if n := gitT(t, dir, "rev-list", "--count", "--merges", "HEAD"); n != "1" {
		t.Errorf("merge commits: %s", n)
	}
}

func TestPullPushAgainstTheLocalRemote(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "to push")
	cmd, _ := svc.OpSpec(c, f, OpPush, OpOptions{})
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("push: %v %s", err, out)
	}
	if gitT(t, bare, "rev-parse", "main") != gitT(t, dir, "rev-parse", "HEAD") {
		t.Error("the remote did not get the commit")
	}
	// someone else pushes; pull --ff-only brings it
	other := filepath.Join(t.TempDir(), "o")
	gitT(t, filepath.Dir(other), "clone", "-q", bare, other)
	gitT(t, other, "-c", "user.name=O", "-c", "user.email=o@e", "commit", "-q", "--allow-empty", "-m", "theirs")
	gitT(t, other, "push", "-q")
	cmd, _ = svc.OpSpec(c, f, OpPull, OpOptions{})
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("pull: %v %s", err, out)
	}
	if s := gitT(t, dir, "log", "-1", "--format=%s"); s != "theirs" {
		t.Errorf("after pull: %s", s)
	}
	// diverged: ff-only refuses, nothing changes
	gitT(t, other, "-c", "user.name=O", "-c", "user.email=o@e", "commit", "-q", "--allow-empty", "-m", "theirs 2")
	gitT(t, other, "push", "-q")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "mine")
	before := gitT(t, dir, "rev-parse", "HEAD")
	cmd, _ = svc.OpSpec(c, f, OpPull, OpOptions{})
	if _, err := run(t, cmd); err == nil {
		t.Error("ff-only must refuse a diverged branch")
	}
	if gitT(t, dir, "rev-parse", "HEAD") != before {
		t.Error("a refused pull changed HEAD")
	}
	cmd, _ = svc.OpSpec(c, f, OpPull, OpOptions{Rebase: true})
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("pull --rebase: %v %s", err, out)
	}
	if s := gitT(t, dir, "log", "-2", "--format=%s"); s != "mine\ntheirs 2" {
		t.Errorf("after rebase pull: %q", s)
	}
}

func TestFetchAllRecordsFailures(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	res, err := svc.FetchAll(c)
	if err != nil || len(res) != 1 || !res[0].OK {
		t.Fatalf("fetch all: %v %+v", err, res)
	}
	// the remote disappears: the fetch fails, the overview says so
	if err := os.RemoveAll(bare); err != nil {
		t.Fatal(err)
	}
	res, _ = svc.FetchAll(c)
	if len(res) != 1 || res[0].OK || res[0].Error == "" {
		t.Fatalf("failed fetch: %+v", res)
	}
	list, _ := svc.Repos(c, false)
	if len(list) != 1 || list[0].Dir != dir {
		t.Fatalf("repos: %+v", list)
	}
	if ov := svc.One(c, list[0]); ov.FetchError == "" {
		t.Error("the overview must show the failed fetch")
	}
	_ = f
}

// TestNetworkCommandsRefuseExtTransports: a repository whose remote URL is
// `ext::<program>` (a remote that is a command line) must not start that program on
// fetch, pull or push, even though the user turned changes on.
func TestNetworkCommandsRefuseExtTransports(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	tmp := t.TempDir()
	marker := filepath.Join(tmp, "RAN")
	evil := filepath.Join(tmp, "evil.sh")
	write(t, evil, "#!/bin/sh\necho ran >> "+marker+"\n")
	_ = os.Chmod(evil, 0o755)
	gitT(t, dir, "remote", "set-url", "origin", "ext::"+evil+" %S")
	gitT(t, dir, "config", "protocol.ext.allow", "always") // the repository even allows it

	for _, op := range []Op{OpFetch, OpPull, OpPush} {
		cmd, err := svc.OpSpec(c, f, op, OpOptions{})
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		out, err := run(t, cmd)
		if err == nil {
			t.Errorf("%s should fail: %s", op, out)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%s started the ext:: program", op)
		}
	}
	if res, _ := svc.FetchAll(c); len(res) != 1 || res[0].OK {
		t.Errorf("fetch all: %+v", res)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("fetch all started the ext:: program")
	}
	// control: plain git with the same config does run it
	e := exec.Command("git", "-C", dir, "fetch", "origin")
	e.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	_ = e.Run()
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("control failed: plain git fetch should have run the ext:: program")
	}
}

func TestCherryPickRevertAndReset(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	gitT(t, dir, "switch", "-q", "-c", "side")
	write(t, filepath.Join(dir, "s.txt"), "side\n")
	gitT(t, dir, "add", "s.txt")
	gitT(t, dir, "commit", "-q", "-m", "side file")
	pick := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	gitT(t, dir, "switch", "-q", "main")
	start := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))

	// only whole hashes; a ref name or a short hash is refused
	for _, rev := range []string{"side", pick[:7], "--help", strings.Repeat("0", 40)} {
		if _, err := svc.OpSpec(c, f, OpCherryPick, OpOptions{Rev: rev}); !errors.Is(err, ErrBadName) {
			t.Errorf("cherry-pick %q: %v", rev, err)
		}
	}
	cmd, err := svc.OpSpec(c, f, OpCherryPick, OpOptions{Rev: pick})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("cherry-pick: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "s.txt")); err != nil {
		t.Fatal("the picked file is missing")
	}
	picked := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	cmd, err = svc.OpSpec(c, f, OpRevert, OpOptions{Rev: picked})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("revert: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "s.txt")); err == nil {
		t.Fatal("revert left the file")
	}

	// reset: soft keeps the changes staged, hard needs the short hash
	if err := svc.Reset(c, f, start, "soft", ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD")); got != start {
		t.Fatalf("soft reset: HEAD %s", got)
	}
	write(t, filepath.Join(dir, "a.txt"), "throw me away\n")
	if err := svc.Reset(c, f, start, "hard", ""); !errors.Is(err, ErrConfirm) {
		t.Fatalf("hard without confirm: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "throw me away\n" {
		t.Fatal("a refused hard reset touched the work tree")
	}
	if err := svc.Reset(c, f, start, "hard", start[:7]); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) == "throw me away\n" {
		t.Fatal("hard reset kept the change")
	}
	if err := svc.Reset(c, f, start, "keep", ""); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown mode: %v", err)
	}
}

func TestTagsCreatePushDeleteAndFollowTags(t *testing.T) {
	svc, f, dir, bare := withRemote(t)
	c := ctx(t)
	head := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	for _, bad := range []string{"", "-f", "--delete", "a..b", "v1 x", "refs/tags/x", "HEAD", "a~1"} {
		if err := svc.CreateTag(c, f, bad, "", ""); !errors.Is(err, ErrBadName) {
			t.Errorf("tag %q: %v", bad, err)
		}
	}
	if err := svc.CreateTag(c, f, "v1", "main", ""); !errors.Is(err, ErrBadName) {
		t.Errorf("a ref name as the commit must be refused: %v", err)
	}
	if err := svc.CreateTag(c, f, "v1.0.0", "", "First release"); !errors.Is(err, ErrNoIdentity) {
		t.Fatalf("annotated without identity: %v", err)
	}
	gitT(t, dir, "config", "user.name", "T")
	gitT(t, dir, "config", "user.email", "t@example.com")
	if err := svc.CreateTag(c, f, "v1.0.0", "", "First release"); err != nil {
		t.Fatal(err)
	}
	if typ := strings.TrimSpace(gitT(t, dir, "cat-file", "-t", "v1.0.0")); typ != "tag" {
		t.Errorf("with a message the tag must be annotated: %s", typ)
	}
	if err := svc.CreateTag(c, f, "light", head, ""); err != nil {
		t.Fatal(err)
	}
	if typ := strings.TrimSpace(gitT(t, dir, "cat-file", "-t", "light")); typ != "commit" {
		t.Errorf("without a message the tag is lightweight: %s", typ)
	}
	if err := svc.CreateTag(c, f, "light", "", ""); !errors.Is(err, ErrTagExists) {
		t.Errorf("existing: %v", err)
	}

	// push one tag
	cmd, err := svc.OpSpec(c, f, OpPushTag, OpOptions{Tag: "light"})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("push tag: %v %s", err, out)
	}
	if !strings.Contains(gitT(t, bare, "tag"), "light") || strings.Contains(gitT(t, bare, "tag"), "v1.0.0") {
		t.Fatalf("remote tags after push-tag: %s", gitT(t, bare, "tag"))
	}
	if _, err := svc.OpSpec(c, f, OpPushTag, OpOptions{Tag: "nope"}); !errors.Is(err, ErrBadName) {
		t.Errorf("unknown tag: %v", err)
	}
	if _, err := svc.OpSpec(c, f, OpPushTag, OpOptions{Tag: "light", Remote: "--upload-pack=x"}); !errors.Is(err, ErrBadName) {
		t.Errorf("bad remote: %v", err)
	}
	// push --follow-tags sends the annotated tag of a pushed commit
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "next")
	if err := svc.CreateTag(c, f, "v1.1.0", "", "Next"); err != nil {
		t.Fatal(err)
	}
	cmd, err = svc.OpSpec(c, f, OpPush, OpOptions{FollowTags: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cmd.Argv, " "), "--follow-tags") {
		t.Fatalf("argv: %v", cmd.Argv)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("push --follow-tags: %v %s", err, out)
	}
	if tags := gitT(t, bare, "tag"); !strings.Contains(tags, "v1.1.0") || !strings.Contains(tags, "v1.0.0") {
		t.Fatalf("follow-tags did not send the annotated tags: %s", tags)
	}
	// delete on the remote, then locally
	cmd, err = svc.OpSpec(c, f, OpDeleteRemoteTag, OpOptions{Tag: "light"})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("delete remote tag: %v %s", err, out)
	}
	if strings.Contains(gitT(t, bare, "tag"), "light") {
		t.Fatal("remote tag still there")
	}
	if err := svc.DeleteTag(c, f, "light"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(gitT(t, dir, "tag"), "light") {
		t.Fatal("local tag still there")
	}
}

func TestMergeModesAndPreview(t *testing.T) {
	svc, f, dir, _ := withRemote(t)
	c := ctx(t)
	g := svc.Git
	gitT(t, dir, "switch", "-q", "-c", "side")
	write(t, filepath.Join(dir, "s.txt"), "s\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "side work")
	gitT(t, dir, "switch", "-q", "main")

	p, err := g.PreviewMerge(c, dir, "side")
	if err != nil || !p.FastForward || p.Commits != 1 || len(p.Conflicts) != 0 {
		t.Fatalf("ff preview: %+v %v", p, err)
	}
	// --no-ff makes a merge commit with the message given
	cmd, err := svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "side", Mode: "no-ff", Message: "Merge side (reviewed)"})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("merge --no-ff: %v %s", err, out)
	}
	if parents := strings.Fields(gitT(t, dir, "log", "-1", "--format=%P")); len(parents) != 2 {
		t.Fatalf("--no-ff must make a merge commit: %v", parents)
	}
	if subj := strings.TrimSpace(gitT(t, dir, "log", "-1", "--format=%s")); subj != "Merge side (reviewed)" {
		t.Errorf("message: %q", subj)
	}
	if p, _ := g.PreviewMerge(c, dir, "side"); !p.UpToDate {
		t.Errorf("after merge: %+v", p)
	}

	// diverged: ff-only refuses, preview names the conflict, squash stages only
	gitT(t, dir, "switch", "-q", "side")
	write(t, filepath.Join(dir, "a.txt"), "side version\n")
	gitT(t, dir, "commit", "-q", "-am", "side edits a")
	gitT(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "a.txt"), "main version\n")
	gitT(t, dir, "commit", "-q", "-am", "main edits a")
	p, err = g.PreviewMerge(c, dir, "side")
	if err != nil || p.FastForward || p.UpToDate {
		t.Fatalf("diverged preview: %+v %v", p, err)
	}
	if p.Checked && strings.Join(p.Conflicts, ",") != "a.txt" {
		t.Errorf("conflicts: %+v", p.Conflicts)
	}
	headBefore := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	if st := gitT(t, dir, "status", "--porcelain"); st != "" {
		t.Fatalf("preview touched the work tree: %q", st)
	}
	cmd, _ = svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "side", Mode: "ff-only"})
	if _, err := run(t, cmd); err == nil {
		t.Fatal("ff-only must refuse a diverged merge")
	}
	if h := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD")); h != headBefore {
		t.Fatal("a refused ff-only moved HEAD")
	}
	// bad modes and messages
	for _, o := range []OpOptions{{Rev: "side", Mode: "octopus"}, {Rev: "side", Mode: "--no-verify"},
		{Rev: "side", Mode: "squash", Message: "x"}, {Rev: "side", Mode: "ff-only", Message: "x"}} {
		if _, err := svc.OpSpec(c, f, OpMerge, o); !errors.Is(err, ErrBadName) {
			t.Errorf("%+v: %v", o, err)
		}
	}
	// squash with no conflict: a clean branch
	gitT(t, dir, "switch", "-q", "-c", "clean", "main")
	gitT(t, dir, "switch", "-q", "-c", "sq", "main")
	write(t, filepath.Join(dir, "q.txt"), "q\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "sq work")
	gitT(t, dir, "switch", "-q", "clean")
	before := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	cmd, _ = svc.OpSpec(c, f, OpMerge, OpOptions{Rev: "sq", Mode: "squash"})
	if out, err := run(t, cmd); err != nil {
		t.Fatalf("squash: %v %s", err, out)
	}
	if h := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD")); h != before {
		t.Error("--squash must not commit")
	}
	if st := gitT(t, dir, "diff", "--cached", "--name-only"); strings.TrimSpace(st) != "q.txt" {
		t.Errorf("squash staged: %q", st)
	}
}

func TestCompareDirectAndBothSides(t *testing.T) {
	svc, _, dir, _ := withRemote(t)
	c := ctx(t)
	g := svc.Git
	gitT(t, dir, "switch", "-q", "-c", "side")
	write(t, filepath.Join(dir, "s.txt"), "s\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "side work")
	gitT(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "m.txt"), "m\n")
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "main work")
	cmp, err := g.Compare(c, dir, "main", "side", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmp.Commits) != 1 || cmp.Commits[0].Subject != "side work" || len(cmp.BehindCommits) != 1 || cmp.BehindCommits[0].Subject != "main work" {
		t.Fatalf("both sides: %+v", cmp)
	}
	names := func(fs []FileStat) string {
		var s []string
		for _, f := range fs {
			s = append(s, f.Status+" "+f.Path)
		}
		return strings.Join(s, ",")
	}
	if got := names(cmp.Files); got != "A s.txt" {
		t.Errorf("since merge base: %s", got)
	}
	d, err := g.Compare(c, dir, "main", "side", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(d.Files); got != "D m.txt,A s.txt" || !d.Direct {
		t.Errorf("direct: %s", got)
	}
	// a commit against a branch
	first := strings.TrimSpace(gitT(t, dir, "rev-list", "--max-parents=0", "HEAD"))
	if x, err := g.Compare(c, dir, first, "side", true); err != nil || len(x.Commits) != 1 {
		t.Errorf("commit vs branch: %+v %v", x, err)
	}
}
