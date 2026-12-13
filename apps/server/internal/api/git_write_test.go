package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dockduck/internal/config"
	"dockduck/internal/contexts"
	"dockduck/internal/dockercli"
	"dockduck/internal/gitrepo"
	"dockduck/internal/projects"
	"dockduck/internal/terminal"

	"context"
)

// gitWriteEnv is gitEnv with a terminal manager (commits run as sessions).
func gitWriteEnv(t *testing.T) (http.Handler, *config.Store, *terminal.Manager, string) {
	t.Helper()
	_, st, app := gitEnv(t)
	gitCmd(t, app, "config", "user.name", "Milad Test")
	gitCmd(t, app, "config", "user.email", "m@example.com")
	term := terminal.NewManager(terminal.SpawnPTY)
	t.Cleanup(term.Shutdown)
	d := dockercli.RunnerFunc(func(_ context.Context, args ...string) ([]byte, error) { return []byte("[]"), nil })
	h := New(Deps{
		UI: http.NotFoundHandler(), Store: st,
		Contexts:  &contexts.Service{Docker: fakeDocker{d}, Store: st},
		Projects:  &projects.Service{Docker: d, Store: st},
		Git:       &gitrepo.Service{Store: st},
		Terminals: term,
	})
	return h, st, term, app
}

func TestGitWritesAreOffByDefault(t *testing.T) {
	h, _, _, app := gitWriteEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	for _, p := range []string{"/stage", "/unstage", "/discard", "/hunk", "/commit"} {
		rec := post(h, base+p, `{"paths":["a.txt"],"all":true,"confirm":true,"message":"x"}`)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "git_read_only") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
	// nothing changed on disk
	if out := gitCmd(t, app, "status", "--porcelain"); !strings.Contains(out, "M a.txt") || strings.Contains(out, "A ") {
		t.Errorf("status changed: %q", out)
	}
	// reading still works
	if rec := getJSON(h, "GET", base); rec.Code != http.StatusOK {
		t.Errorf("read: %d", rec.Code)
	}
}

func TestGitStageDiscardNeedConfirmAndAnswerFreshChanges(t *testing.T) {
	h, _, _, app := gitWriteEnv(t)
	_ = put(h, `{"git_write_enabled":true}`)
	base := "/api/v1/git/" + config.RootID(app)

	rec := post(h, base+"/stage", `{"paths":["a.txt"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("stage: %d %s", rec.Code, rec.Body)
	}
	var v struct {
		Changes gitrepo.Changes  `json:"changes"`
		Repo    gitrepo.Overview `json:"repo"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	if len(v.Changes.Staged) != 1 || v.Repo.Staged != 1 {
		t.Errorf("answer: %+v", v)
	}
	if rec := post(h, base+"/discard", `{"paths":["new.txt"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("discard without confirm: %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(app, "new.txt")); err != nil {
		t.Fatal("new.txt must still be there")
	}
	if rec := post(h, base+"/discard", `{"paths":["new.txt"],"confirm":true}`); rec.Code != http.StatusOK {
		t.Errorf("discard: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(app, "new.txt")); !os.IsNotExist(err) {
		t.Error("new.txt should be deleted")
	}
	if rec := post(h, base+"/stage", `{"paths":["../../etc/passwd"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad path: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/stage", `{"paths":["nope.txt"]}`); rec.Code != http.StatusConflict {
		t.Errorf("unknown path: %d %s", rec.Code, rec.Body)
	}
	// a hunk with an old digest is refused
	if rec := post(h, base+"/hunk", `{"path":"a.txt","index":0,"digest":"old","action":"unstage"}`); rec.Code != http.StatusConflict {
		t.Errorf("stale hunk: %d %s", rec.Code, rec.Body)
	}
}

func waitSession(t *testing.T, term *terminal.Manager, id string) terminal.Info {
	t.Helper()
	s, ok := term.Get(id)
	if !ok {
		t.Fatal("no session")
	}
	select {
	case <-s.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("the commit did not finish")
	}
	return s.Info()
}

func TestGitCommitRunsHooksAndReportsTheirFailure(t *testing.T) {
	h, _, term, app := gitWriteEnv(t)
	_ = put(h, `{"git_write_enabled":true}`)
	base := "/api/v1/git/" + config.RootID(app)
	hooks := filepath.Join(app, ".git", "hooks")
	_ = os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte("#!/bin/sh\necho 'lint-staged: checking'\ncase \"$(git diff --cached --name-only)\" in *bad*) echo 'pint: binary_operator_spaces'; exit 1;; esac\n"), 0o755)

	if rec := post(h, base+"/commit", `{"message":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("nothing staged: %d %s", rec.Code, rec.Body)
	}
	// a commit whose hook passes
	_ = post(h, base+"/stage", `{"paths":["a.txt"]}`)
	rec := post(h, base+"/commit", `{"message":"Round totals per line\n\nRefs #412"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body)
	}
	var info terminal.Info
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info.Kind != terminal.KindGit || info.Title != "git commit" {
		t.Errorf("session: %+v", info)
	}
	done := waitSession(t, term, info.ID)
	if done.ExitCode == nil || *done.ExitCode != 0 {
		s, _ := term.Get(info.ID)
		t.Fatalf("commit exit %v: %s", *done.ExitCode, replayOf(s))
	}
	if subj := gitCmd(t, app, "log", "-1", "--format=%s%n%b"); !strings.HasPrefix(subj, "Round totals per line") || !strings.Contains(subj, "Refs #412") {
		t.Errorf("committed message: %q", subj)
	}
	if s, _ := term.Get(info.ID); !strings.Contains(replayOf(s), "lint-staged: checking") {
		t.Errorf("hook output not in the session: %q", replayOf(s))
	}
	// the message file is gone
	time.Sleep(100 * time.Millisecond)
	if m, _ := filepath.Glob(filepath.Join(os.TempDir(), "dockduck-commit-*.txt")); len(m) != 0 {
		t.Errorf("message files left: %v", m)
	}

	// a commit whose hook fails: exit 1, nothing committed, the reason in the output
	_ = os.WriteFile(filepath.Join(app, "bad.txt"), []byte("b\n"), 0o644)
	_ = post(h, base+"/stage", `{"paths":["bad.txt"]}`)
	head := gitCmd(t, app, "rev-parse", "HEAD")
	rec = post(h, base+"/commit", `{"message":"should not land"}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	done = waitSession(t, term, info.ID)
	if done.ExitCode == nil || *done.ExitCode == 0 {
		t.Errorf("a failing hook must fail the commit: %+v", done)
	}
	if gitCmd(t, app, "rev-parse", "HEAD") != head {
		t.Error("a commit landed although the hook failed")
	}
	if s, _ := term.Get(info.ID); !strings.Contains(replayOf(s), "binary_operator_spaces") {
		t.Errorf("hook failure not shown: %q", replayOf(s))
	}
	list := getJSON(h, "GET", base+"/sessions")
	if !strings.Contains(list.Body.String(), `"kind":"git"`) {
		t.Errorf("sessions: %s", list.Body)
	}
}

func TestTurningGitWritesOffEndsARunningCommit(t *testing.T) {
	h, _, term, app := gitWriteEnv(t)
	_ = put(h, `{"git_write_enabled":true}`)
	base := "/api/v1/git/" + config.RootID(app)
	_ = os.WriteFile(filepath.Join(app, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\necho waiting\nsleep 300\n"), 0o755)
	_ = post(h, base+"/stage", `{"paths":["a.txt"]}`)
	rec := post(h, base+"/commit", `{"message":"slow hook"}`)
	var info terminal.Info
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// a second commit while the first runs
	if rec := post(h, base+"/commit", `{"message":"again"}`); rec.Code != http.StatusConflict {
		t.Errorf("second commit: %d %s", rec.Code, rec.Body)
	}
	time.Sleep(300 * time.Millisecond)
	_ = put(h, `{"git_write_enabled":false}`)
	if _, ok := term.Get(info.ID); ok {
		t.Error("the commit session must be gone after the switch is turned off")
	}
	deadline := time.Now().Add(8 * time.Second)
	for len(procsWithMarker(info.ID)) > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := len(procsWithMarker(info.ID)); n != 0 {
		t.Errorf("%d processes of the commit survived", n)
	}
}

func replayOf(s *terminal.Session) string {
	b, a := s.Attach()
	if a != nil {
		s.Detach(a)
	}
	return string(b)
}

func TestGitOpsAreOffByDefaultAndDeleteNeedsTheTypedName(t *testing.T) {
	h, _, term, app := gitWriteEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	for _, p := range []string{"/checkout", "/branches", "/branches/rename", "/branches/delete", "/stash", "/stash/action", "/abort", "/run/fetch", "/run/shell"} {
		if rec := post(h, base+p, `{}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "git_read_only") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
	if rec := post(h, "/api/v1/git-fetch-all", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("fetch all: %d", rec.Code)
	}
	_ = put(h, `{"git_write_enabled":true}`)

	gitCmd(t, app, "branch", "side")
	gitCmd(t, app, "switch", "-q", "side")
	gitCmd(t, app, "commit", "-q", "--allow-empty", "-m", "only on side")
	gitCmd(t, app, "switch", "-q", "main")
	if rec := post(h, base+"/branches/delete", `{"name":"side"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "not_merged") {
		t.Errorf("unmerged delete: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/branches/delete", `{"name":"side","confirm":"sid"}`); rec.Code != http.StatusConflict {
		t.Errorf("wrong typed name: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/branches/delete", `{"name":"side","confirm":"side"}`); rec.Code != http.StatusOK {
		t.Errorf("typed delete: %d %s", rec.Code, rec.Body)
	}
	// checkout with the dirty a.txt of the fixture: refused, then with stash
	gitCmd(t, app, "branch", "other")
	if rec := post(h, base+"/checkout", `{"branch":"other"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "dirty") {
		t.Errorf("dirty checkout: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/checkout", `{"branch":"other","stash":true}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"branch":"other"`) {
		t.Errorf("checkout with stash: %d %s", rec.Code, rec.Body)
	}
	// a shell session in the repository; drop a stash needs confirm
	rec := post(h, base+"/run/shell", `{}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"kind":"git"`) {
		t.Fatalf("shell: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/stash/action", `{"action":"drop","index":0,"hash":"abcd"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("drop without confirm: %d", rec.Code)
	}
	// no remote: fetch is refused with a reason
	if rec := post(h, base+"/run/fetch", `{}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("fetch without remote: %d %s", rec.Code, rec.Body)
	}
	// turning changes off ends the shell too
	_ = put(h, `{"git_write_enabled":false}`)
	for _, i := range term.List() {
		if i.Kind == terminal.KindGit {
			t.Errorf("a git session survived: %+v", i)
		}
	}
}

func TestGitTagsAPIAndMergePreview(t *testing.T) {
	h, _, _, app := gitWriteEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	for _, p := range []string{"/tags", "/tags/delete", "/run/push-tag", "/run/delete-remote-tag"} {
		if rec := post(h, base+p, `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s with changes off: %d", p, rec.Code)
		}
	}
	// the preview only reads: it works with changes off
	gitCmd(t, app, "branch", "side")
	rec := get(h, base+"/merge-preview?from=side")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"up_to_date":true`) {
		t.Errorf("preview: %d %s", rec.Code, rec.Body)
	}
	if rec := get(h, base+"/merge-preview?from=--output=x"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad rev: %d", rec.Code)
	}
	if rec := get(h, base+"/compare?from=side&to=main&mode=direct"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"direct":true`) {
		t.Errorf("compare direct: %d %s", rec.Code, rec.Body)
	}
	_ = put(h, `{"git_write_enabled":true}`)
	if rec := post(h, base+"/tags", `{"name":"v1"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"v1"`) {
		t.Errorf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/tags", `{"name":"v1"}`); rec.Code != http.StatusConflict {
		t.Errorf("exists: %d", rec.Code)
	}
	if rec := post(h, base+"/tags", `{"name":"-d"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad name: %d", rec.Code)
	}
	if rec := post(h, base+"/tags/delete", `{"name":"v1","confirm":"v"}`); rec.Code != http.StatusConflict {
		t.Errorf("wrong typed name: %d", rec.Code)
	}
	if rec := post(h, base+"/tags/delete", `{"name":"v1","confirm":"v1"}`); rec.Code != http.StatusOK {
		t.Errorf("delete: %d %s", rec.Code, rec.Body)
	}
	// no remote: pushing a tag is refused with a reason
	gitCmd(t, app, "tag", "v2")
	if rec := post(h, base+"/run/push-tag", `{"tag":"v2"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("push tag without remote: %d %s", rec.Code, rec.Body)
	}
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localReq("GET", path, nil))
	return rec
}

func TestGitRemotesAPI(t *testing.T) {
	h, _, _, app := gitWriteEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	for _, p := range []string{"/remotes", "/remotes/edit", "/remotes/remove"} {
		if rec := post(h, base+p, `{}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s with changes off: %d", p, rec.Code)
		}
	}
	_ = put(h, `{"git_write_enabled":true}`)
	if rec := post(h, base+"/remotes", `{"name":"origin","url":"git@github.com:me/x.git","push":["git@github.com:me/x.git","ssh://git@git.example.com:2424/me/x.git"]}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"push":[{"url":"git@github.com:me/x.git"},{"url":"ssh://git@git.example.com:2424/me/x.git"}]`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/remotes", `{"name":"origin","url":"git@github.com:me/y.git"}`); rec.Code != http.StatusConflict {
		t.Errorf("dup: %d", rec.Code)
	}
	if rec := post(h, base+"/remotes", `{"name":"x","url":"ext::sh -c id"}`); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "bad_url") {
		t.Errorf("ext: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/remotes/edit", `{"name":"origin","new_name":"gh","url":"https://github.com/me/x.git","push":[]}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"name":"gh"`) || !strings.Contains(rec.Body.String(), `"push":[]`) {
		t.Errorf("edit: %d %s", rec.Code, rec.Body)
	}
	if rec := post(h, base+"/remotes/remove", `{"name":"gh","confirm":"g"}`); rec.Code != http.StatusConflict {
		t.Errorf("wrong typed name: %d", rec.Code)
	}
	if rec := post(h, base+"/remotes/remove", `{"name":"gh","confirm":"gh"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"remotes":[]`) {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
}
