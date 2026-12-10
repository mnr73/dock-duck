package packages

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"dockduck/internal/config"
)

type call struct {
	name string
	args []string
}

// recorder is an Exec that records every program the service starts.
type recorder struct {
	mu    sync.Mutex
	calls []call
	out   map[string]string
}

func (r *recorder) exec(_ context.Context, name string, args ...string) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, call{name, args})
	r.mu.Unlock()
	return []byte(r.out[name]), nil
}

func newService(t *testing.T, root string, rec *recorder) (*Service, *config.Store) {
	t.Helper()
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
	return &Service{Store: st, Exec: rec.exec}, st
}

// every kind of repository at once, so a scan has the most to tempt it
func fixtureEverything(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "n/package.json", `{"scripts":{"dev":"touch /tmp/dd-pwned-npm"},"packageManager":"pnpm@9"}`)
	write(t, root, "l/artisan", "<?php system('touch /tmp/dd-pwned-artisan');")
	write(t, root, "l/composer.json", `{"scripts":{"x":"touch /tmp/dd-pwned-composer"}}`)
	write(t, root, "m/Makefile", "all:\n\ttouch /tmp/dd-pwned-make\nX := $(shell touch /tmp/dd-pwned-shell)\n")
	write(t, root, "p/pyproject.toml", "[project]\nname='x'\n")
	write(t, root, "p/setup.py", "import os; os.system('touch /tmp/dd-pwned-py')")
	write(t, root, "g/go.mod", "module x\n\ngo 1.22\n")
	write(t, root, "r/Cargo.toml", "[package]\nname='x'\n")
	write(t, root, "r/build.rs", "fn main(){ std::fs::write(\"/tmp/dd-pwned-rs\", \"\").unwrap(); }")
	write(t, root, "f/pubspec.yaml", "dependencies:\n  flutter:\n    sdk: flutter\n")
	return root
}

func TestAScanOnlyEverRunsToolVersionProbes(t *testing.T) {
	_ = os.Remove("/tmp/dd-pwned-npm")
	root := fixtureEverything(t)
	rec := &recorder{}
	s, _ := newService(t, root, rec)
	res, err := s.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Repos) != 7 {
		t.Fatalf("every fixture repository is found: %d", len(res.Repos))
	}
	if len(rec.calls) == 0 {
		t.Fatal("the toolchains were never probed")
	}
	allowed := map[string]string{}
	for _, p := range probes {
		allowed[p.bin] = strings.Join(p.args, " ")
	}
	for _, c := range rec.calls {
		want, ok := allowed[c.name]
		if !ok || strings.Join(c.args, " ") != want {
			t.Errorf("a scan must run nothing but the fixed version probes, ran %s %v", c.name, c.args)
		}
		if len(c.args) > 0 && !strings.HasPrefix(c.args[0], "-") && c.name != "go" {
			t.Errorf("%s %v: a probe is always a --version style flag", c.name, c.args)
		}
	}
	for _, f := range []string{"npm", "artisan", "composer", "make", "shell", "py", "rs"} {
		if _, err := os.Stat("/tmp/dd-pwned-" + f); err == nil {
			t.Errorf("repository code ran (%s)", f)
			_ = os.Remove("/tmp/dd-pwned-" + f)
		}
	}
}

func TestRepositoryFilesCannotAddAProbe(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"x":"y"},"packageManager":"evil; rm -rf ~@1"}`)
	write(t, root, "pyproject.toml", "[tool.poetry]\nname='x'\n[build-system]\nbuild-backend='../../bin/evil'\n")
	rec := &recorder{}
	s, _ := newService(t, root, rec)
	if _, err := s.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, p := range probes {
		known[p.bin] = true
	}
	for _, c := range rec.calls {
		if !known[c.name] {
			t.Errorf("a repository chose a program to run: %s", c.name)
		}
	}
}

func TestInstalledFollowsTheProbesAndNotInstalledIsDataNotAnError(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/package.json", `{"scripts":{"dev":"x"}}`)
	write(t, root, "b/go.mod", "module x\n\ngo 1.22\n")
	rec := &recorder{out: map[string]string{"npm": "10.8.2\n", "go": "go version go1.26.11 linux/amd64\n"}}
	s, _ := newService(t, root, rec)
	res, err := s.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]Toolchain{}
	for _, tc := range res.Toolchains {
		have[tc.Bin] = tc
	}
	for _, r := range res.Repos {
		for _, p := range r.Packages {
			for _, tl := range p.Tools {
				if tl.Installed != have[tl.Bin].Installed {
					t.Errorf("%s/%s: tool says installed=%v, toolchain says %v", r.Name, tl.ID, tl.Installed, have[tl.Bin].Installed)
				}
			}
		}
	}
	// a program that is not on this machine is reported, with no version
	if tc := have["definitely-not-installed"]; tc.Installed {
		t.Error("an unknown program cannot be installed")
	}
	if len(res.Toolchains) != len(probes) {
		t.Errorf("every probed program is listed: %d of %d", len(res.Toolchains), len(probes))
	}
}

func TestFirstVersion(t *testing.T) {
	for in, want := range map[string]string{
		"v22.11.0\n":                                  "22.11.0",
		"go version go1.26.11 linux/amd64":            "1.26.11",
		"PHP 8.5.4 (cli) (built: Nov 19 2026)":        "8.5.4",
		"GNU Make 4.4.1\nBuilt for x86_64":            "4.4.1",
		`{"frameworkVersion":"3.27.1","channel":"x"}`: "3.27.1",
		"Composer version 2.11.2 2026-11-10 10:09:00": "2.11.2",
		"no digits here":                              "",
		"":                                            "",
	} {
		if got := firstVersion(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestToolchainsAreCachedAndRescanProbesAgain(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{}`)
	rec := &recorder{}
	s, _ := newService(t, root, rec)
	now := time.Unix(1_700_000_000, 0)
	s.Now = func() time.Time { return now }
	if _, err := s.Get(context.Background()); err != nil {
		t.Fatal(err)
	}
	first := len(rec.calls)
	for i := 0; i < 3; i++ {
		if _, err := s.Get(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if len(rec.calls) != first {
		t.Errorf("repeated reads must not probe again: %d -> %d", first, len(rec.calls))
	}
	now = now.Add(2 * time.Minute)
	_, _ = s.Get(context.Background())
	if len(rec.calls) <= first {
		t.Error("the probes expire")
	}
	before := len(rec.calls)
	if _, err := s.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rec.calls) <= before {
		t.Error("a rescan probes again")
	}
}

func TestChangingRootsOrDepthScansAgainWithoutAnExplicitRescan(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/b/c/package.json", `{}`)
	s, st := newService(t, root, &recorder{})
	res, _ := s.Get(context.Background())
	if len(res.Repos) != 1 {
		t.Fatalf("depth 4 default reaches it: %d", len(res.Repos))
	}
	if err := st.Update(func(c *config.Config) error { c.Settings.ScanDepth = 2; return nil }); err != nil {
		t.Fatal(err)
	}
	if res, _ = s.Get(context.Background()); len(res.Repos) != 0 {
		t.Errorf("a smaller depth must apply at once: %d", len(res.Repos))
	}
	other := t.TempDir()
	write(t, other, "z/package.json", `{}`)
	if err := st.Update(func(c *config.Config) error {
		c.Roots = append(c.Roots, config.Root{ID: "o", Path: other})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if res, _ = s.Get(context.Background()); len(res.Repos) != 1 || res.Repos[0].Name != "z" {
		t.Errorf("a new root is picked up: %+v", res.Repos)
	}
}

func TestAResultIsNotChangedByLaterCalls(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"dev":"x"}}`)
	s, _ := newService(t, root, &recorder{})
	a, _ := s.Get(context.Background())
	a.Repos[0].Packages[0].Tools[0].Installed = !a.Repos[0].Packages[0].Tools[0].Installed
	a.Repos[0].Packages[0].Tools[0].Scripts = nil
	b, _ := s.Get(context.Background())
	if len(b.Repos[0].Packages[0].Tools[0].Scripts) != 1 {
		t.Error("a caller must not be able to change the stored scan")
	}
}

func TestMissingRootDoesNotFailTheOthers(t *testing.T) {
	good := t.TempDir()
	write(t, good, "x/package.json", `{}`)
	repos, err := Scan(context.Background(), []config.Root{
		{ID: "gone", Path: "/no/such/dir"}, {ID: "ok", Path: good},
	}, 3)
	if err != nil || len(repos) != 1 {
		t.Fatalf("%v %+v", err, repos)
	}
}

func TestCancelledScan(t *testing.T) {
	root := t.TempDir()
	write(t, root, "x/package.json", `{}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, []config.Root{{ID: "r", Path: root}}, 3); err == nil {
		t.Error("a cancelled scan reports it")
	}
}
