package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dockduck/internal/config"
	"dockduck/internal/contexts"
	"dockduck/internal/dockercli"
	"dockduck/internal/packages"
	"dockduck/internal/projects"
)

// packagesEnv serves the API with a Packages service over a temp root that holds a
// monorepo, and with a fake `<tool> --version` so no program is started.
func packagesEnv(t *testing.T) (http.Handler, *config.Store, string) {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "mono")
	for rel, body := range map[string]string{
		".git/HEAD":                 "ref: refs/heads/main\n",
		"package.json":              `{"scripts":{"build":"vite build"}}`,
		"apps/web/package.json":     `{"scripts":{"dev":"vite"}}`,
		"apps/web/pnpm-lock.yaml":   "",
		"apps/server/go.mod":        "module x\n\ngo 1.26\n",
		"apps/server/cmd/app/x.txt": "",
	} {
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
	if err := st.Update(func(c *config.Config) error {
		c.Roots = []config.Root{{ID: config.RootID(root), Path: root}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	d := dockercli.RunnerFunc(func(_ context.Context, args ...string) ([]byte, error) { return []byte("[]"), nil })
	fake := func(context.Context, string, ...string) ([]byte, error) { return []byte("1.2.3\n"), nil }
	h := New(Deps{
		UI: http.NotFoundHandler(), Store: st,
		Contexts: &contexts.Service{Docker: fakeDocker{d}, Store: st},
		Projects: &projects.Service{Docker: d, Store: st},
		Packages: &packages.Service{Store: st, Exec: fake},
	})
	return h, st, repo
}

func getJSON(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localReq(method, path, nil))
	return rec
}

func enablePackages(t *testing.T, h http.Handler) {
	t.Helper()
	if rec := put(h, `{"packages_enabled":true}`); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestPackagesAreOffByDefaultAndEveryRouteSaysSo(t *testing.T) {
	h, _, _ := packagesEnv(t)
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/v1/packages"},
		{"POST", "/api/v1/packages/rescan"},
		{"GET", "/api/v1/packages/abc123"},
	} {
		rec := getJSON(h, c.method, c.path)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"packages_disabled"`) {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	rec := getJSON(h, "GET", "/api/v1/settings")
	if !strings.Contains(rec.Body.String(), `"packages_enabled":false`) {
		t.Errorf("settings must show the switch off: %s", rec.Body)
	}
}

func TestTheSwitchWorksWithoutARestartAndIsRevocable(t *testing.T) {
	h, st, _ := packagesEnv(t)
	enablePackages(t, h)
	if !st.Get().Settings.PackagesEnabled {
		t.Fatal("not saved")
	}
	if rec := getJSON(h, "GET", "/api/v1/packages"); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := put(h, `{"packages_enabled":false}`); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if rec := getJSON(h, "GET", "/api/v1/packages"); rec.Code != http.StatusForbidden {
		t.Errorf("switching it off takes effect at once: %d", rec.Code)
	}
	// saving another setting must not flip the switch
	enablePackages(t, h)
	if rec := put(h, `{"sync_cli":true}`); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if !st.Get().Settings.PackagesEnabled {
		t.Error("a partial update left the switch alone")
	}
}

func TestListAndDetailOfARepository(t *testing.T) {
	h, _, _ := packagesEnv(t)
	enablePackages(t, h)
	rec := getJSON(h, "GET", "/api/v1/packages")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"name":"mono"`, `"branch":"main"`, `"tool_counts":{"go":1,"npm":1}`, `"rel":"apps/web"`,
		`"manager":"pnpm"`, `"command":"pnpm run dev"`, `"toolchains":[`, `"scanned_at":`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	// what runs is never sent to the browser
	for _, forbidden := range []string{`"argv"`, `"Argv"`, `"install_argv"`, `"InstallArgv"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("argv must stay on the server: %s", forbidden)
		}
	}
	// the detail by id
	var id string
	if i := strings.Index(body, `"id":"`); i >= 0 {
		id = body[i+6 : i+16]
	}
	detail := getJSON(h, "GET", "/api/v1/packages/"+id)
	if detail.Code != 200 || !strings.Contains(detail.Body.String(), `"name":"mono"`) {
		t.Errorf("%d %s", detail.Code, detail.Body)
	}
	if nf := getJSON(h, "GET", "/api/v1/packages/doesnotexist"); nf.Code != 404 || !strings.Contains(nf.Body.String(), "repo_not_found") {
		t.Errorf("%d %s", nf.Code, nf.Body)
	}
}

func TestNoListIsEverJSONNull(t *testing.T) {
	h, st, _ := packagesEnv(t)
	enablePackages(t, h)
	// an empty root: no repositories at all
	empty := t.TempDir()
	if err := st.Update(func(c *config.Config) error {
		c.Roots = []config.Root{{ID: "e", Path: empty}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rec := getJSON(h, "GET", "/api/v1/packages")
	b := rec.Body.String()
	if rec.Code != 200 || strings.Contains(b, "null") {
		t.Fatalf("the UI reads .length on these: %d %s", rec.Code, b)
	}
	if !strings.Contains(b, `"repos":[]`) || !strings.Contains(b, `"tool_counts":{}`) {
		t.Errorf("%s", b)
	}
	// no roots at all
	if err := st.Update(func(c *config.Config) error { c.Roots = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	if rec = getJSON(h, "GET", "/api/v1/packages"); rec.Code != 200 || strings.Contains(rec.Body.String(), "null") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	// and every repository in a real answer has non-null lists
	h2, _, _ := packagesEnv(t)
	enablePackages(t, h2)
	if b := getJSON(h2, "GET", "/api/v1/packages").Body.String(); strings.Contains(b, "null") {
		t.Errorf("null in a real answer: %s", b)
	}
}

func TestRescanPicksUpNewRepositories(t *testing.T) {
	h, st, _ := packagesEnv(t)
	enablePackages(t, h)
	if b := getJSON(h, "GET", "/api/v1/packages").Body.String(); strings.Contains(b, `"name":"fresh"`) {
		t.Fatal("not there yet")
	}
	root := st.Get().Roots[0].Path
	if err := os.MkdirAll(filepath.Join(root, "fresh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fresh", "package.json"), []byte(`{"scripts":{"a":"b"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if b := getJSON(h, "GET", "/api/v1/packages").Body.String(); strings.Contains(b, `"name":"fresh"`) {
		t.Error("a plain read is served from the last scan")
	}
	rec := getJSON(h, "POST", "/api/v1/packages/rescan")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"fresh"`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
