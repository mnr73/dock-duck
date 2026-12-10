package api

import (
	"context"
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
	"dockduck/internal/packages"
	"dockduck/internal/projects"
	"dockduck/internal/terminal"
)

// runEnv serves the API with a root holding one Node repository whose scripts are
// real shell one-liners, and a fake `npm` that runs them (so no Node is needed).
func runEnv(t *testing.T) (http.Handler, *terminal.Manager, string, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "app")
	bin := t.TempDir()
	// a fake npm: `npm run <name>` runs the line stored in ./scripts/<name>
	fake := "#!/bin/sh\nif [ \"$1\" = install ]; then echo installing-deps; exit 0; fi\nshift\nexec /bin/sh \"./scripts/$1\"\n"
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"package.json":  `{"scripts":{"hello":"x","dev":"x","noisy":"x"}}`,
		"scripts/hello": "echo hello-from-script; echo cwd=$(pwd); echo has-invocation=${INVOCATION_ID:-no}\n",
		"scripts/dev":   "echo up; (sleep 300) & sleep 300\n",
		"scripts/noisy": "printf '\\033[31mred\\033[0m\\n'\n",
	}
	for rel, body := range files {
		p := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := config.Open(filepath.Join(t.TempDir(), "c.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Update(func(c *config.Config) error {
		c.Roots = []config.Root{{ID: "r", Path: root}}
		c.Settings.PackagesEnabled = true
		return nil
	})
	d := dockercli.RunnerFunc(func(context.Context, ...string) ([]byte, error) { return []byte("[]"), nil })
	term := terminal.NewManager(terminal.SpawnPTY)
	t.Cleanup(term.Shutdown)
	// the fake npm first, then the system tools its scripts call (sleep, printf ...)
	up := &packages.UserPath{Base: bin + ":/usr/bin:/bin", Shell: "/bin/sh",
		Run: func(context.Context, string, ...string) ([]byte, error) { return nil, os.ErrNotExist }}
	h := New(Deps{
		UI: http.NotFoundHandler(), Store: st, Terminals: term,
		Contexts: &contexts.Service{Docker: fakeDocker{d}, Store: st},
		Projects: &projects.Service{Docker: d, Store: st},
		Packages: &packages.Service{Store: st, Path: up, Exec: func(context.Context, string, ...string) ([]byte, error) { return []byte("1.0.0"), nil }},
	})
	return h, term, repo, bin
}

func postJSON(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := localReq("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func ids(t *testing.T, h http.Handler) (repo, pkg string) {
	t.Helper()
	rec := getJSON(h, "GET", "/api/v1/packages")
	var v struct {
		Repos []struct {
			ID       string `json:"id"`
			Packages []struct {
				ID string `json:"id"`
			} `json:"packages"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || len(v.Repos) != 1 {
		t.Fatalf("%v %s", err, rec.Body)
	}
	return v.Repos[0].ID, v.Repos[0].Packages[0].ID
}

func runPath(repo, pkg, script string) string {
	return "/api/v1/packages/" + repo + "/" + pkg + "/npm/scripts/" + script + "/run"
}

func sessionOf(t *testing.T, rec *httptest.ResponseRecorder) terminal.Info {
	t.Helper()
	var i terminal.Info
	if err := json.Unmarshal(rec.Body.Bytes(), &i); err != nil {
		t.Fatalf("%v %s", err, rec.Body)
	}
	return i
}

func waitDone(t *testing.T, m *terminal.Manager, id string) terminal.Info {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, i := range m.List() {
			if i.ID == id && i.State == "exited" {
				return i
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("the script did not end")
	return terminal.Info{}
}

func TestRunStartsTheDetectedScriptAndItsOutputIsInTheSession(t *testing.T) {
	h, term, repo, _ := runEnv(t)
	rid, pid := ids(t, h)
	rec := postJSON(h, runPath(rid, pid, "hello"), `{"cols":100,"rows":30}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	info := sessionOf(t, rec)
	if info.Kind != "script" || info.Script != "hello" || info.Tool != "npm" || info.Display != "npm run hello" || info.RepoName != "app" {
		t.Errorf("%+v", info)
	}
	done := waitDone(t, term, info.ID)
	if done.ExitCode == nil || *done.ExitCode != 0 {
		t.Errorf("%+v", done)
	}
	s, _ := term.Get(info.ID)
	replay, _ := s.Attach()
	out := string(replay)
	if !strings.Contains(out, "hello-from-script") || !strings.Contains(out, "cwd="+repo) {
		t.Errorf("it ran in the package directory: %q", out)
	}
	if !strings.Contains(out, "has-invocation=no") {
		t.Errorf("a script must not inherit the service manager's INVOCATION_ID: %q", out)
	}
	// the argv never reaches the browser
	if strings.Contains(rec.Body.String(), "Argv") || strings.Contains(rec.Body.String(), "argv") {
		t.Errorf("%s", rec.Body)
	}
}

func TestStopEndsAScriptAndItsChildren(t *testing.T) {
	h, term, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	info := sessionOf(t, postJSON(h, runPath(rid, pid, "dev"), ``))
	// wait until it is really running
	time.Sleep(500 * time.Millisecond)
	if again := postJSON(h, runPath(rid, pid, "dev"), ``); again.Code != http.StatusConflict || !strings.Contains(again.Body.String(), "already_running") {
		t.Errorf("a running script is not started twice: %d %s", again.Code, again.Body)
	}
	list := getJSON(h, "GET", "/api/v1/packages/running")
	if list.Code != 200 || !strings.Contains(list.Body.String(), info.ID) || !strings.Contains(list.Body.String(), `"state":"running"`) {
		t.Errorf("%d %s", list.Code, list.Body)
	}
	stop := postJSON(h, "/api/v1/packages/running/"+info.ID+"/stop", ``)
	if stop.Code != http.StatusAccepted {
		t.Fatalf("%d %s", stop.Code, stop.Body)
	}
	waitDone(t, term, info.ID)
	// stopping something that ended is not an error
	if st := postJSON(h, "/api/v1/packages/running/"+info.ID+"/stop", ``); st.Code != http.StatusOK {
		t.Errorf("%d %s", st.Code, st.Body)
	}
	// and it can be started again
	if rec := postJSON(h, runPath(rid, pid, "dev"), ``); rec.Code != http.StatusCreated {
		t.Errorf("%d %s", rec.Code, rec.Body)
	} else {
		postJSON(h, "/api/v1/packages/running/"+sessionOf(t, rec).ID+"/stop", ``)
	}
}

func TestInstallRunsTheDetectedInstallCommand(t *testing.T) {
	h, term, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	rec := postJSON(h, "/api/v1/packages/"+rid+"/"+pid+"/npm/install", ``)
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	info := sessionOf(t, rec)
	if info.Script != "install" || info.Display != "npm install" {
		t.Errorf("%+v", info)
	}
	waitDone(t, term, info.ID)
	s, _ := term.Get(info.ID)
	if replay, _ := s.Attach(); !strings.Contains(string(replay), "installing-deps") {
		t.Errorf("%q", replay)
	}
}

func TestEveryNewRouteIsBehindTheSwitch(t *testing.T) {
	h, _, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	if rec := put(h, `{"packages_enabled":false}`); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	for _, c := range []struct{ method, path string }{
		{"POST", runPath(rid, pid, "hello")},
		{"POST", "/api/v1/packages/" + rid + "/" + pid + "/npm/install"},
		{"GET", "/api/v1/packages/running"},
		{"POST", "/api/v1/packages/running/abc/stop"},
	} {
		rec := postJSON(h, c.path, ``)
		if c.method == "GET" {
			rec = getJSON(h, "GET", c.path)
		}
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "packages_disabled") {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

func TestTheClientCannotChooseWhatRuns(t *testing.T) {
	h, term, repo, _ := runEnv(t)
	rid, pid := ids(t, h)
	marker := filepath.Join(repo, "pwned")
	for name, path := range map[string]string{
		"unknown script":          runPath(rid, pid, "nope"),
		"command in the segment":  runPath(rid, pid, "hello%3Btouch%20"+marker),
		"shell substitution":      runPath(rid, pid, "%24%28touch%20"+marker+"%29"),
		"an option":               runPath(rid, pid, "--prefix%3D%2Ftmp"),
		"path traversal":          runPath(rid, pid, "..%2F..%2Fetc%2Fpasswd"),
		"unknown repo":            runPath("nope", pid, "hello"),
		"unknown package":         runPath(rid, "nope", "hello"),
		"unknown tool":            "/api/v1/packages/" + rid + "/" + pid + "/cargo/scripts/run/run",
		"install of unknown tool": "/api/v1/packages/" + rid + "/" + pid + "/cargo/install",
	} {
		rec := postJSON(h, path, ``)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: want a 4xx, got %d %s", name, rec.Code, rec.Body)
		}
	}
	// a JSON body cannot carry a command either: unknown fields are not a way in
	rec := postJSON(h, runPath(rid, pid, "hello"), `{"argv":["sh","-c","touch `+marker+`"],"command":"touch `+marker+`","cols":80,"rows":24}`)
	if rec.Code == http.StatusCreated {
		waitDone(t, term, sessionOf(t, rec).ID)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("something a client supplied was executed")
	}
}

func TestAMissingProgramIs422NamingIt(t *testing.T) {
	h, _, repo, _ := runEnv(t)
	if err := os.WriteFile(filepath.Join(repo, "yarn.lock"), nil, 0o644); err != nil { // makes it a yarn project
		t.Fatal(err)
	}
	postJSON(h, "/api/v1/packages/rescan", ``)
	rid, pid := ids(t, h)
	rec := postJSON(h, runPath(rid, pid, "hello"), ``)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"not_installed"`) || !strings.Contains(rec.Body.String(), "yarn") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestOpenTerminalSessionsAreMarkedAsExecAndListedSeparately(t *testing.T) {
	h, term, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	info := sessionOf(t, postJSON(h, runPath(rid, pid, "noisy"), ``))
	waitDone(t, term, info.ID)
	run := getJSON(h, "GET", "/api/v1/packages/running").Body.String()
	if !strings.Contains(run, `"kind":"script"`) {
		t.Errorf("%s", run)
	}
	// the container terminal list is unchanged and still lists every session
	all := getJSON(h, "GET", "/api/v1/terminals").Body.String()
	if !strings.Contains(all, info.ID) {
		t.Errorf("scripts are sessions too: %s", all)
	}
	// a stop request for an id that is not a script session is a 404
	if rec := postJSON(h, "/api/v1/packages/running/doesnotexist/stop", ``); rec.Code != http.StatusNotFound {
		t.Errorf("%d", rec.Code)
	}
}

func TestTurningPackagesOffEndsEveryScriptButNotContainerShells(t *testing.T) {
	h, term, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	live := sessionOf(t, postJSON(h, runPath(rid, pid, "dev"), ``))
	done := sessionOf(t, postJSON(h, runPath(rid, pid, "hello"), ``))
	waitDone(t, term, done.ID)
	// a container shell must survive: it has nothing to do with Packages
	shell, err := term.Open(terminal.Meta{Project: "p", Service: "web"}, []string{"sh", "-c", "sleep 60"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)

	if rec := put(h, `{"packages_enabled":false}`); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	left := map[string]bool{}
	for _, i := range term.List() {
		left[i.ID] = true
	}
	if left[live.ID] || left[done.ID] {
		t.Errorf("scripts must be gone after the switch is turned off: %v", left)
	}
	if !left[shell.ID()] {
		t.Error("a container shell is not a script and must stay")
	}
	// the running one really ended (nothing carrying its marker is left)
	deadline := time.Now().Add(8 * time.Second)
	for len(procsWithMarker(live.ID)) > 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := len(procsWithMarker(live.ID)); n != 0 {
		t.Errorf("%d processes of the script survived", n)
	}
	// and the routes answer 403 now
	if rec := getJSON(h, "GET", "/api/v1/packages/running"); rec.Code != http.StatusForbidden {
		t.Errorf("%d", rec.Code)
	}
}

func TestTurningItOffTwiceOrOnDoesNotTouchRunningScripts(t *testing.T) {
	h, term, _, _ := runEnv(t)
	rid, pid := ids(t, h)
	live := sessionOf(t, postJSON(h, runPath(rid, pid, "dev"), ``))
	time.Sleep(300 * time.Millisecond)
	// saving "on" while it is on, or an unrelated setting, must not end anything
	for _, body := range []string{`{"packages_enabled":true}`, `{"scan_depth":3}`, `{"sync_cli":false}`} {
		if rec := put(h, body); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	found := false
	for _, i := range term.List() {
		if i.ID == live.ID && i.State == "running" {
			found = true
		}
	}
	if !found {
		t.Error("a script was ended by a setting that did not turn Packages off")
	}
	postJSON(h, "/api/v1/packages/running/"+live.ID+"/stop", ``)
}

func TestThePackagesAnswerSaysWhereThePathCameFrom(t *testing.T) {
	h, _, _, _ := runEnv(t)
	rec := getJSON(h, "GET", "/api/v1/packages")
	var v struct {
		PathSource  string `json:"path_source"`
		PathProblem string `json:"path_problem"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	// the test's login shell lookup fails on purpose: the server's PATH is used, with the reason
	if v.PathSource != "server" || v.PathProblem == "" {
		t.Errorf("%+v", v)
	}
}

// procsWithMarker lists the processes that carry DOCKDUCK_RUN=<id> in their environment.
func procsWithMarker(id string) []int {
	var out []int
	ents, _ := os.ReadDir("/proc")
	for _, e := range ents {
		b, err := os.ReadFile("/proc/" + e.Name() + "/environ")
		if err != nil || !strings.Contains(string(b), "DOCKDUCK_RUN="+id+"\x00") {
			continue
		}
		st, _ := os.ReadFile("/proc/" + e.Name() + "/stat")
		if i := strings.LastIndex(string(st), ")"); i >= 0 && len(st) > i+2 && st[i+2] == 'Z' {
			continue
		}
		n := 0
		for _, c := range e.Name() {
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}
