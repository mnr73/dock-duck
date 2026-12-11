package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lines(n int, prefix string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(prefix)
		b.WriteString(strings.Repeat("x", i%5))
		b.WriteString("\n")
	}
	return b.String()
}

// twoHunks makes a.txt with 30 lines and changes line 2 and line 28: two hunks.
func twoHunks(t *testing.T) (*Service, Found, string) {
	t.Helper()
	g := testGit(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	body := lines(30, "line ")
	write(t, filepath.Join(dir, "a.txt"), body)
	gitT(t, dir, "commit", "-qam", "thirty lines")
	ls := strings.Split(body, "\n")
	ls[1] = "CHANGED TOP"
	ls[27] = "CHANGED BOTTOM"
	write(t, filepath.Join(dir, "a.txt"), strings.Join(ls, "\n"))
	svc := &Service{Store: storeWith(t, filepath.Dir(dir)), Git: g}
	return svc, Found{ID: "r", Name: "r", Dir: dir}, dir
}

func TestStageUnstageDiscardFiles(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	svc := &Service{Store: storeWith(t, filepath.Dir(dir)), Git: g}
	f := Found{Dir: dir}
	write(t, filepath.Join(dir, "a.txt"), "one\ntwo\n")
	write(t, filepath.Join(dir, "new.txt"), "n\n")
	write(t, filepath.Join(dir, "junk.txt"), "j\n")

	if err := svc.Stage(c, f, []string{"a.txt", "new.txt"}, false); err != nil {
		t.Fatal(err)
	}
	ch, _ := svc.Changes(c, f)
	if len(ch.Staged) != 2 || len(ch.Unstaged) != 0 || len(ch.Untracked) != 1 {
		t.Fatalf("after stage: %+v", ch)
	}
	if err := svc.Stage(c, f, []string{"not-a-change.txt"}, false); !errors.Is(err, ErrNotChanged) {
		t.Errorf("staging an unchanged path: %v", err)
	}
	if err := svc.Stage(c, f, []string{"../../etc/passwd"}, false); !errors.Is(err, ErrBadName) {
		t.Errorf("a path outside: %v", err)
	}
	if err := svc.Unstage(c, f, []string{"a.txt"}, false); err != nil {
		t.Fatal(err)
	}
	ch, _ = svc.Changes(c, f)
	if len(ch.Staged) != 1 || ch.Staged[0].Path != "new.txt" || len(ch.Unstaged) != 1 {
		t.Fatalf("after unstage: %+v", ch)
	}
	// discard: a tracked change goes back, an untracked file is deleted
	if err := svc.Discard(c, f, []string{"a.txt", "junk.txt"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\n" {
		t.Errorf("a.txt after discard: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "junk.txt")); !os.IsNotExist(err) {
		t.Error("junk.txt should be gone")
	}
	// a staged file is not "discarded" by accident: it is not an unstaged change
	if err := svc.Discard(c, f, []string{"new.txt"}); !errors.Is(err, ErrNotChanged) {
		t.Errorf("discarding a staged-only file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
		t.Error("the staged file must still be there")
	}
	// stage all, unstage all
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	_ = svc.Stage(c, f, nil, true)
	ch, _ = svc.Changes(c, f)
	if len(ch.Staged) != 2 || len(ch.Untracked) != 0 {
		t.Errorf("stage all: %+v", ch)
	}
	_ = svc.Unstage(c, f, nil, true)
	ch, _ = svc.Changes(c, f)
	if len(ch.Staged) != 0 || len(ch.Untracked) != 2 {
		t.Errorf("unstage all: %+v", ch)
	}
}

func TestUnstageBeforeTheFirstCommit(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := filepath.Join(t.TempDir(), "empty")
	_ = os.MkdirAll(dir, 0o755)
	gitT(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	svc := &Service{Store: storeWith(t, filepath.Dir(dir)), Git: g}
	f := Found{Dir: dir}
	if err := svc.Stage(c, f, []string{"a.txt"}, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.Unstage(c, f, []string{"a.txt"}, false); err != nil {
		t.Fatalf("unstage with no HEAD: %v", err)
	}
	ch, _ := svc.Changes(c, f)
	if len(ch.Staged) != 0 || len(ch.Untracked) != 1 {
		t.Errorf("%+v", ch)
	}
}

func TestStageAndUnstageOneHunk(t *testing.T) {
	svc, f, dir := twoHunks(t)
	c := ctx(t)
	d, err := svc.Git.FileDiff(c, dir, DiffUnstaged, "a.txt", "", "", 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, h := splitPatch(d.Patch); len(h) != 2 {
		t.Fatalf("want 2 hunks, got %d:\n%s", len(h), d.Patch)
	}
	// stage only the second hunk
	if err := svc.Hunk(c, f, "a.txt", 1, d.Digest, HunkStage); err != nil {
		t.Fatal(err)
	}
	staged, _ := svc.Git.FileDiff(c, dir, DiffStaged, "a.txt", "", "", 3)
	unstaged, _ := svc.Git.FileDiff(c, dir, DiffUnstaged, "a.txt", "", "", 3)
	if !strings.Contains(staged.Patch, "+CHANGED BOTTOM") || strings.Contains(staged.Patch, "CHANGED TOP") {
		t.Errorf("staged:\n%s", staged.Patch)
	}
	if !strings.Contains(unstaged.Patch, "+CHANGED TOP") || strings.Contains(unstaged.Patch, "CHANGED BOTTOM") {
		t.Errorf("unstaged:\n%s", unstaged.Patch)
	}
	// the old digest no longer matches: nothing is applied
	if err := svc.Hunk(c, f, "a.txt", 0, d.Digest, HunkStage); !errors.Is(err, ErrStale) {
		t.Errorf("stale digest: %v", err)
	}
	// unstage it again
	if err := svc.Hunk(c, f, "a.txt", 0, staged.Digest, HunkUnstage); err != nil {
		t.Fatal(err)
	}
	if s, _ := svc.Git.FileDiff(c, dir, DiffStaged, "a.txt", "", "", 3); s.Patch != "" {
		t.Errorf("nothing should be staged:\n%s", s.Patch)
	}
	// discard the top hunk only: the working tree keeps the bottom change
	d, _ = svc.Git.FileDiff(c, dir, DiffUnstaged, "a.txt", "", "", 3)
	if err := svc.Hunk(c, f, "a.txt", 0, d.Digest, HunkDiscard); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if strings.Contains(string(b), "CHANGED TOP") || !strings.Contains(string(b), "CHANGED BOTTOM") {
		t.Errorf("after discarding the top hunk:\n%s", b)
	}
	if err := svc.Hunk(c, f, "a.txt", 7, "x", HunkStage); !errors.Is(err, ErrStale) {
		t.Errorf("a wrong digest is stale before the index is checked: %v", err)
	}
}

func TestHunkActionsRefuseWholeFileChanges(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	svc := &Service{Store: storeWith(t, filepath.Dir(dir)), Git: g}
	f := Found{Dir: dir}
	write(t, filepath.Join(dir, "bin.dat"), "\x00\x01")
	gitT(t, dir, "add", "bin.dat")
	gitT(t, dir, "commit", "-qm", "bin")
	write(t, filepath.Join(dir, "bin.dat"), "\x00\x02\x03")
	d, _ := g.FileDiff(c, dir, DiffUnstaged, "bin.dat", "", "", 3)
	if err := svc.Hunk(c, f, "bin.dat", 0, d.Digest, HunkStage); !errors.Is(err, ErrNoHunk) && !errors.Is(err, ErrWholeFile) {
		t.Errorf("binary hunk: %v", err)
	}
	gitT(t, dir, "rm", "-q", "a.txt")
	d, _ = g.FileDiff(c, dir, DiffStaged, "a.txt", "", "", 3)
	if err := svc.Hunk(c, f, "a.txt", 0, d.Digest, HunkUnstage); !errors.Is(err, ErrWholeFile) {
		t.Errorf("deleted file hunk: %v", err)
	}
}

func TestCommitSpecChecksAndBuildsASafeCommand(t *testing.T) {
	g := testGit(t)
	c := ctx(t)
	dir := newRepo(t, filepath.Join(t.TempDir(), "r"))
	svc := &Service{Store: storeWith(t, filepath.Dir(dir)), Git: g}
	f := Found{Dir: dir}
	if _, err := svc.CommitSpec(c, f, "msg", false); !errors.Is(err, ErrNothingStaged) {
		t.Errorf("nothing staged: %v", err)
	}
	write(t, filepath.Join(dir, "a.txt"), "x\n")
	_ = svc.Stage(c, f, []string{"a.txt"}, false)
	if _, err := svc.CommitSpec(c, f, "msg", false); !errors.Is(err, ErrNoIdentity) {
		t.Errorf("no user.name/user.email: %v", err)
	}
	gitT(t, dir, "config", "user.name", "T")
	gitT(t, dir, "config", "user.email", "t@example.com")
	if _, err := svc.CommitSpec(c, f, "  \n ", false); !errors.Is(err, ErrEmptyMessage) {
		t.Errorf("empty message: %v", err)
	}
	msg := "--amend; rm -rf / $(touch /tmp/pwned)\n\nbody with `backticks`"
	cmd, err := svc.CommitSpec(c, f, msg, false)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(cmd.MessageFile)
	joined := strings.Join(cmd.Argv, " ")
	if strings.Contains(joined, "rm -rf") || strings.Contains(joined, "--amend") {
		t.Errorf("the message reached argv: %v", cmd.Argv)
	}
	if b, _ := os.ReadFile(cmd.MessageFile); !strings.HasPrefix(string(b), "--amend; rm -rf /") {
		t.Errorf("message file: %q", b)
	}
	envs := strings.Join(cmd.Env, "\n")
	if !strings.Contains(envs, "GIT_EDITOR=true") || strings.Contains(envs, "INVOCATION_ID=") {
		t.Errorf("env: %v", cmd.Env)
	}
	// amend with no message keeps the old one
	cmd2, err := svc.CommitSpec(c, f, "", true)
	if err != nil || cmd2.MessageFile != "" || !strings.Contains(strings.Join(cmd2.Argv, " "), "--amend --no-edit") && !strings.Contains(strings.Join(cmd2.Argv, " "), "--no-edit --amend") {
		t.Errorf("amend no-edit: %v %v", err, cmd2.Argv)
	}
}
