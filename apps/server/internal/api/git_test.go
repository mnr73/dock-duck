package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"dockduck/internal/config"
	"dockduck/internal/contexts"
	"dockduck/internal/dockercli"
	"dockduck/internal/gitrepo"
	"dockduck/internal/projects"
)

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitEnv serves the API over a root with two repositories: "app" (main + develop +
// feature, a change, an untracked file) and "lib" (clean).
func gitEnv(t *testing.T) (http.Handler, *config.Store, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	app := filepath.Join(root, "app")
	for _, d := range []string{app, filepath.Join(root, "group", "lib")} {
		_ = os.MkdirAll(d, 0o755)
		gitCmd(t, d, "init", "-q", "-b", "main")
		_ = os.WriteFile(filepath.Join(d, "a.txt"), []byte("one\n"), 0o644)
		gitCmd(t, d, "add", ".")
		gitCmd(t, d, "commit", "-qm", "first")
	}
	gitCmd(t, app, "branch", "develop")
	gitCmd(t, app, "checkout", "-q", "-b", "feature")
	_ = os.WriteFile(filepath.Join(app, "f.txt"), []byte("f\n"), 0o644)
	gitCmd(t, app, "add", ".")
	gitCmd(t, app, "commit", "-qm", "feature work")
	_ = os.WriteFile(filepath.Join(app, "a.txt"), []byte("one\ntwo\n"), 0o644)
	_ = os.WriteFile(filepath.Join(app, "new.txt"), []byte("n\n"), 0o644)

	st, err := config.Open(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Update(func(c *config.Config) error {
		c.Roots = []config.Root{{ID: config.RootID(root), Path: root}}
		return nil
	})
	d := dockercli.RunnerFunc(func(_ context.Context, args ...string) ([]byte, error) { return []byte("[]"), nil })
	h := New(Deps{
		UI: http.NotFoundHandler(), Store: st,
		Contexts: &contexts.Service{Docker: fakeDocker{d}, Store: st},
		Projects: &projects.Service{Docker: d, Store: st},
		Git:      &gitrepo.Service{Store: st},
	})
	return h, st, app
}

func decodeT[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	return v
}

func TestGitOverviewIsOnWithoutASwitch(t *testing.T) {
	h, _, app := gitEnv(t)
	rec := getJSON(h, "GET", "/api/v1/git")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	v := decodeT[gitOverviewView](t, rec)
	if len(v.Repos) != 2 || v.GitVersion == "" || v.WriteEnabled || v.Base != "default" {
		t.Fatalf("%+v", v)
	}
	var a gitrepo.Overview
	for _, r := range v.Repos {
		if r.Dir == app {
			a = r
		}
	}
	if a.Branch != "feature" || a.Modified != 1 || a.Untracked != 1 || a.Base != "main" || a.BaseAhead != 1 {
		t.Errorf("app row: %+v", a)
	}
	// same id as the Packages tab gives the folder
	if a.ID != config.RootID(app) {
		t.Errorf("id %q", a.ID)
	}
	if strings.Contains(rec.Body.String(), "null") {
		t.Errorf("a JSON null reached the UI: %s", rec.Body)
	}
}

func TestGitDetailLogDiffCommitCompare(t *testing.T) {
	h, _, app := gitEnv(t)
	id := config.RootID(app)
	base := "/api/v1/git/" + id

	d := decodeT[gitRepoDetail](t, getJSON(h, "GET", base))
	if len(d.Changes.Unstaged) != 1 || len(d.Changes.Untracked) != 1 || len(d.Branches) != 3 || d.Commits != 2 {
		t.Errorf("detail: %+v", d)
	}
	for _, s := range []string{`"staged":[]`, `"tags":[]`, `"stashes":[]`, `"remotes":[]`, `"conflicts":[]`} {
		if !strings.Contains(getJSON(h, "GET", base).Body.String(), s) {
			t.Errorf("missing empty list %s", s)
		}
	}

	page := decodeT[gitrepo.LogPage](t, getJSON(h, "GET", base+"/log?limit=1"))
	if len(page.Commits) != 1 || !page.More || page.Commits[0].Subject != "feature work" {
		t.Errorf("log: %+v", page)
	}
	sha := page.Commits[0].Hash

	c := decodeT[gitrepo.CommitDetail](t, getJSON(h, "GET", base+"/commits/"+sha[:7]))
	if c.Subject != "feature work" || len(c.Files) != 1 || c.Files[0].Path != "f.txt" {
		t.Errorf("commit: %+v", c)
	}

	df := decodeT[gitrepo.Diff](t, getJSON(h, "GET", base+"/diff?kind=unstaged&path=a.txt"))
	if !strings.Contains(df.Patch, "+two") {
		t.Errorf("diff: %+v", df)
	}
	cmp := decodeT[gitrepo.Comparison](t, getJSON(h, "GET", base+"/compare?from=main&to=feature"))
	if cmp.Ahead != 1 || cmp.Behind != 0 || len(cmp.Commits) != 1 || len(cmp.Files) != 1 {
		t.Errorf("compare: %+v", cmp)
	}
}

func TestGitBadInputIsRefused(t *testing.T) {
	h, _, app := gitEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	for path, want := range map[string]int{
		"/api/v1/git/nope": http.StatusNotFound,
		base + "/log?rev=" + url.QueryEscape("--output=/tmp/x"):                  http.StatusBadRequest,
		base + "/diff?kind=unstaged&path=" + url.QueryEscape("../../etc/passwd"): http.StatusBadRequest,
		base + "/diff?kind=weird&path=a.txt":                                     http.StatusBadRequest,
		base + "/commits/" + url.PathEscape("HEAD@{1}"):                          http.StatusBadRequest,
		base + "/commits/deadbeefdeadbeef":                                       http.StatusNotFound,
		base + "/compare?from=main&to=" + url.QueryEscape("x..y"):                http.StatusBadRequest,
	} {
		rec := getJSON(h, "GET", path)
		if rec.Code != want {
			t.Errorf("%s: %d %s, want %d", path, rec.Code, rec.Body, want)
		}
		if strings.Contains(rec.Body.String(), "--no-pager") || strings.Contains(rec.Body.String(), app) {
			t.Errorf("%s: the answer leaks the command or the path: %s", path, rec.Body)
		}
	}
}

func TestGitBaseSettingAndPerRepoOverride(t *testing.T) {
	h, st, app := gitEnv(t)
	id := config.RootID(app)
	if rec := put(h, `{"git_base":"develop"}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := put(h, `{"git_base":"weird"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad mode: %d", rec.Code)
	}
	o := decodeT[gitRepoDetail](t, getJSON(h, "GET", "/api/v1/git/"+id)).Repo
	if o.Base != "develop" {
		t.Errorf("base after the setting: %q", o.Base)
	}
	rec := putBody(h, "/api/v1/git/"+id+"/base", `{"branch":"main"}`)
	if rec.Code != http.StatusOK || decodeT[gitrepo.Overview](t, rec).Base != "main" {
		t.Errorf("override: %d %s", rec.Code, rec.Body)
	}
	if st.Get().Settings.GitBaseOverrides[id] != "main" {
		t.Error("override not saved")
	}
	if rec := putBody(h, "/api/v1/git/"+id+"/base", `{"branch":"no-such"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown branch: %d", rec.Code)
	}
	if rec := putBody(h, "/api/v1/git/"+id+"/base", `{"branch":""}`); rec.Code != http.StatusOK {
		t.Errorf("clear: %d", rec.Code)
	}
	if st.Get().Settings.GitBaseOverrides != nil {
		t.Errorf("cleared override left: %v", st.Get().Settings.GitBaseOverrides)
	}
	// the write switch is stored and reported, off by default
	if v := decodeT[settingsView](t, getJSON(h, "GET", "/api/v1/settings")); v.GitWriteEnabled {
		t.Error("git writes must be off by default")
	}
	_ = put(h, `{"git_write_enabled":true}`)
	if !decodeT[gitOverviewView](t, getJSON(h, "GET", "/api/v1/git")).WriteEnabled {
		t.Error("write_enabled not reported")
	}
}

func TestGitNotInstalled(t *testing.T) {
	h, _, _ := gitEnv(t)
	t.Setenv("PATH", t.TempDir())
	v := decodeT[gitOverviewView](t, getJSON(h, "GET", "/api/v1/git"))
	if v.Problem != "no_git" || v.Repos == nil {
		t.Errorf("%+v", v)
	}
}

func putBody(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := localReq("PUT", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGitReadingRoutes(t *testing.T) {
	h, _, app := gitEnv(t)
	base := "/api/v1/git/" + config.RootID(app)
	q := func(p string, kv ...string) string {
		v := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return base + p + "?" + v.Encode()
	}
	fl := decodeT[gitrepo.FileHistory](t, getJSON(h, "GET", q("/file-log", "path", "a.txt")))
	if len(fl.Commits) != 1 || fl.Commits[0].Subject != "first" || fl.Commits[0].Path != "a.txt" {
		t.Errorf("file log: %+v", fl)
	}
	b := decodeT[gitrepo.Blame](t, getJSON(h, "GET", q("/blame", "path", "f.txt")))
	if len(b.Lines) != 1 || b.Commits[b.Lines[0].Hash].Subject != "feature work" {
		t.Errorf("blame: %+v", b)
	}
	files := decodeT[gitrepo.FileList](t, getJSON(h, "GET", q("/files")))
	if strings.Join(files.Files, ",") != "a.txt,f.txt" { // new.txt is untracked
		t.Errorf("files: %+v", files)
	}
	act := decodeT[gitrepo.Activity](t, getJSON(h, "GET", q("/activity", "weeks", "8")))
	if len(act.Weeks) != 8 || act.Total != 2 || len(act.Contributors) != 1 {
		t.Errorf("activity: %+v", act)
	}
	for _, c := range []struct {
		path string
		code int
	}{
		{q("/blame", "path", "nope.txt"), http.StatusNotFound},
		{q("/blame", "path", "../etc/passwd"), http.StatusBadRequest},
		{q("/blame", "path", "a.txt", "rev", "--output=/tmp/x"), http.StatusBadRequest},
		{q("/file-log", "path", "a.txt", "rev", "nosuchbranch"), http.StatusNotFound},
		{q("/files", "rev", "-p"), http.StatusBadRequest},
		{q("/activity", "rev", "..main"), http.StatusBadRequest},
	} {
		if rec := getJSON(h, "GET", c.path); rec.Code != c.code {
			t.Errorf("%s: %d %s", c.path, rec.Code, rec.Body)
		}
	}
	// reads need no switch, and nothing JSON-null reaches the UI
	for _, p := range []string{q("/file-log", "path", "zzz"), q("/activity")} {
		rec := getJSON(h, "GET", p)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "null") {
			t.Errorf("%s: %d %s", p, rec.Code, rec.Body)
		}
	}
}
