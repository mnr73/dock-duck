package packages

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dockduck/internal/config"
)

// write creates dir/rel with content (and the directories above it).
func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, root string, depth int) []Repo {
	t.Helper()
	repos, err := Scan(context.Background(), []config.Root{{ID: "r", Path: root}}, depth)
	if err != nil {
		t.Fatal(err)
	}
	return repos
}

// toolOf returns the first tool with this id in the repository (any package).
func toolOf(t *testing.T, r Repo, id string) Tool {
	t.Helper()
	for _, p := range r.Packages {
		for _, tl := range p.Tools {
			if tl.ID == id {
				return tl
			}
		}
	}
	t.Fatalf("repo %s has no %s tool: %+v", r.Name, id, r.Tools)
	return Tool{}
}

func names(s []Script) []string {
	out := make([]string, len(s))
	for i, x := range s {
		out[i] = x.Name
	}
	return out
}

func find(t *testing.T, s []Script, name string) Script {
	t.Helper()
	for _, x := range s {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no script %q in %v", name, names(s))
	return Script{}
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNodeScriptsKeepTheAuthorsOrderAndUseTheLockfileManager(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	write(t, app, ".git/HEAD", "ref: refs/heads/feature/x\n")
	write(t, app, "package.json", `{"name":"app","scripts":{"dev":"vite","build":"vite build","lint":"eslint .","test":"vitest run"}}`)
	write(t, app, "pnpm-lock.yaml", "")
	repos := scan(t, root, 3)
	if len(repos) != 1 || repos[0].Name != "app" || !repos[0].Git || repos[0].Branch != "feature/x" {
		t.Fatalf("%+v", repos)
	}
	n := toolOf(t, repos[0], "npm")
	if n.Manager != "pnpm" || n.Label != "pnpm" || n.Bin != "pnpm" || n.Install != "pnpm install" {
		t.Errorf("manager: %+v", n)
	}
	eq(t, names(n.Scripts), []string{"dev", "build", "lint", "test"})
	dev := find(t, n.Scripts, "dev")
	eq(t, dev.Argv, []string{"pnpm", "run", "dev"})
	if dev.Command != "pnpm run dev" || dev.Body != "vite" || !dev.Runnable {
		t.Errorf("%+v", dev)
	}
	if repos[0].ScriptCount != 4 {
		t.Errorf("script count %d", repos[0].ScriptCount)
	}
}

func TestNodeManagerPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, pm string
		lock     string
		want     string
	}{
		{"field wins over the lockfile", "yarn@4.1.0", "pnpm-lock.yaml", "yarn"},
		{"pnpm lockfile", "", "pnpm-lock.yaml", "pnpm"},
		{"yarn lockfile", "", "yarn.lock", "yarn"},
		{"bun lockfile", "", "bun.lock", "bun"},
		{"bun binary lockfile", "", "bun.lockb", "bun"},
		{"npm by default", "", "", "npm"},
		{"npm lockfile", "", "package-lock.json", "npm"},
		{"unknown field is ignored", "rush@1", "yarn.lock", "yarn"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			pm := ""
			if tc.pm != "" {
				pm = `,"packageManager":"` + tc.pm + `"`
			}
			write(t, root, "package.json", `{"scripts":{"a":"b"}`+pm+`}`)
			if tc.lock != "" {
				write(t, root, tc.lock, "")
			}
			if got := toolOf(t, scan(t, root, 2)[0], "npm").Manager; got != tc.want {
				t.Errorf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestBrokenManifestsAreReportedNotFatal(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/package.json", `{"scripts": {`)
	write(t, root, "b/composer.json", `not json`)
	write(t, root, "c/package.json", `{"scripts": ["x"]}`)
	write(t, root, "d/Cargo.toml", `[package`)
	write(t, root, "e/pyproject.toml", `[[[`)
	write(t, root, "ok/package.json", `{"scripts":{"dev":"x"}}`)
	repos := scan(t, root, 2)
	if len(repos) != 6 {
		t.Fatalf("every directory is still listed: %d", len(repos))
	}
	byName := map[string]Repo{}
	for _, r := range repos {
		byName[r.Name] = r
	}
	for name, id := range map[string]string{"a": "npm", "b": "composer", "c": "npm", "d": "cargo", "e": "python"} {
		tl := toolOf(t, byName[name], id)
		if tl.Problem == "" || len(tl.Scripts) != 0 {
			t.Errorf("%s: want a problem and no scripts, got %+v", name, tl)
		}
	}
	if toolOf(t, byName["ok"], "npm").Problem != "" {
		t.Error("a good manifest next to broken ones is unaffected")
	}
}

func TestUnusualScriptNamesAreListedButNeverRunnable(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"ok":"x","--prefix=/etc":"y","a b":"z","$(id)":"w","x;rm -rf":"v","-rf":"u","":"empty"}}`)
	n := toolOf(t, scan(t, root, 1)[0], "npm")
	for _, s := range n.Scripts {
		if s.Name != "ok" && (s.Runnable || len(s.Argv) != 0) {
			t.Errorf("%q must not be runnable: %+v", s.Name, s)
		}
	}
	if !find(t, n.Scripts, "ok").Runnable {
		t.Error("a normal name is runnable")
	}
}

func TestComposerListsScriptsButNotComposersOwnEvents(t *testing.T) {
	root := t.TempDir()
	write(t, root, "composer.json", `{"require":{"php":"^8.3"},"scripts":{
		"post-install-cmd":["@php artisan x"],"post-autoload-dump":"y",
		"lint":"pint --test","ci":["@lint","phpstan analyse"]}}`)
	c := toolOf(t, scan(t, root, 1)[0], "composer")
	eq(t, names(c.Scripts), []string{"lint", "ci"})
	eq(t, find(t, c.Scripts, "ci").Argv, []string{"composer", "run-script", "ci"})
	if find(t, c.Scripts, "ci").Body != "@lint && phpstan analyse" || c.Info != "PHP ^8.3" || c.Install != "composer install" {
		t.Errorf("%+v", c)
	}
}

func TestLaravelHasAFixedCommandListAndReadsTheVersion(t *testing.T) {
	root := t.TempDir()
	write(t, root, "artisan", "#!/usr/bin/env php\n")
	write(t, root, "composer.json", `{"require":{"laravel/framework":"^11.0"}}`)
	write(t, root, "composer.lock", `{"packages":[{"name":"x/y","version":"9.9.9"},{"name":"laravel/framework","version":"v11.31.0"}]}`)
	r := scan(t, root, 1)[0]
	a := toolOf(t, r, "artisan")
	if a.Info != "Laravel 11.31" || a.Bin != "php" {
		t.Errorf("%+v", a)
	}
	eq(t, names(a.Scripts), []string{"serve", "migrate", "migrate:status", "queue:work", "test", "tinker", "optimize:clear"})
	eq(t, find(t, a.Scripts, "migrate:status").Argv, []string{"php", "artisan", "migrate:status"})
	// artisan comes before composer and package.json, as in the design
	eq(t, r.Tools, []string{"artisan", "composer"})
}

func TestPythonPickerAndEntryPoints(t *testing.T) {
	t.Run("uv", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "pyproject.toml", "[project]\nrequires-python = \">=3.11\"\n[project.scripts]\nserve = \"app:main\"\n")
		write(t, root, "uv.lock", "")
		write(t, root, "train.py", "")
		write(t, root, "helpers.py", "")
		p := toolOf(t, scan(t, root, 1)[0], "python")
		if p.Manager != "uv" || p.Bin != "uv" || p.Info != "Python >=3.11" || p.Install != "uv sync" {
			t.Errorf("%+v", p)
		}
		eq(t, names(p.Scripts), []string{"serve", "train.py"})
		eq(t, find(t, p.Scripts, "serve").Argv, []string{"uv", "run", "serve"})
		eq(t, find(t, p.Scripts, "train.py").Argv, []string{"uv", "run", "train.py"})
	})
	t.Run("poetry from the table", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "pyproject.toml", "[tool.poetry]\nname=\"x\"\n[tool.poetry.scripts]\ncli = \"x:main\"\n")
		p := toolOf(t, scan(t, root, 1)[0], "python")
		if p.Manager != "poetry" {
			t.Fatalf("%+v", p)
		}
		eq(t, find(t, p.Scripts, "cli").Argv, []string{"poetry", "run", "cli"})
	})
	t.Run("pip entry points need an environment and are not offered", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "pyproject.toml", "[project]\nname=\"x\"\n[project.scripts]\ncli = \"x:main\"\n")
		p := toolOf(t, scan(t, root, 1)[0], "python")
		if p.Manager != "pip" || p.Bin != "python3" {
			t.Fatalf("%+v", p)
		}
		if s := find(t, p.Scripts, "cli"); s.Runnable || len(s.Argv) != 0 {
			t.Errorf("must not run without an environment: %+v", s)
		}
	})
}

func TestFlutterIsToldFromPlainDart(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/pubspec.yaml", "name: app\ndependencies:\n  flutter:\n    sdk: flutter\n")
	write(t, root, "lib/pubspec.yaml", "name: lib\nenvironment:\n  sdk: ^3.5.0\n")
	repos := scan(t, root, 2)
	var app, lib Repo
	for _, r := range repos {
		if r.Name == "app" {
			app = r
		} else {
			lib = r
		}
	}
	f := toolOf(t, app, "flutter")
	eq(t, names(f.Scripts), []string{"run", "build apk", "build ios", "test", "analyze", "pub get"})
	eq(t, find(t, f.Scripts, "build apk").Argv, []string{"flutter", "build", "apk"})
	if d := toolOf(t, lib, "dart"); d.Bin != "dart" || d.Install != "dart pub get" {
		t.Errorf("%+v", d)
	}
}

func TestRustAndGo(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rs/Cargo.toml", "[package]\nname=\"x\"\n[[bin]]\nname = \"worker\"\npath = \"src/w.rs\"\n")
	write(t, root, "gw/go.mod", "module example.com/gw\n\ngo 1.23\n")
	write(t, root, "gw/cmd/gateway/main.go", "package main\n")
	write(t, root, "gw/cmd/admin/main.go", "package main\n")
	write(t, root, "gs/go.mod", "module example.com/gs\n\ngo 1.22.1\n")
	write(t, root, "gs/main.go", "package main\n")
	by := map[string]Repo{}
	for _, r := range scan(t, root, 2) {
		by[r.Name] = r
	}
	c := toolOf(t, by["rs"], "cargo")
	eq(t, names(c.Scripts), []string{"run", "build", "test", "check", "clippy", "run --bin worker"})
	eq(t, find(t, c.Scripts, "run --bin worker").Argv, []string{"cargo", "run", "--bin", "worker"})

	g := toolOf(t, by["gw"], "go")
	if g.Info != "Go 1.23" {
		t.Errorf("info %q", g.Info)
	}
	eq(t, names(g.Scripts), []string{"test", "build", "vet", "run ./cmd/admin", "run ./cmd/gateway"})
	eq(t, find(t, g.Scripts, "run ./cmd/gateway").Argv, []string{"go", "run", "./cmd/gateway"})

	s := toolOf(t, by["gs"], "go")
	eq(t, names(s.Scripts), []string{"run", "test", "build", "vet"})
	eq(t, find(t, s.Scripts, "run").Argv, []string{"go", "run", "."})
}

func TestMakeTargetsAreParsedNotExecuted(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Makefile", `CC := gcc
VERSION = 1
.PHONY: build clean

# Build everything
build: deps
	$(CC) main.c

clean: ## remove outputs
	rm -rf out

deps:
	@echo deps

%.o: %.c
	$(CC) -c $<

.DEFAULT_GOAL := build
dist/app: src
	touch dist/app
$(shell touch /tmp/pwned): x
`)
	m := toolOf(t, scan(t, root, 1)[0], "make")
	eq(t, names(m.Scripts), []string{"build", "clean", "deps"})
	if find(t, m.Scripts, "build").Body != "Build everything" || find(t, m.Scripts, "clean").Body != "remove outputs" {
		t.Errorf("%+v", m.Scripts)
	}
	eq(t, find(t, m.Scripts, "clean").Argv, []string{"make", "clean"})
	if _, err := os.Stat("/tmp/pwned"); err == nil {
		t.Error("a Makefile must never be evaluated")
	}
}

func TestHugeMakefileIsCappedAndAnyMakefileNameCounts(t *testing.T) {
	root := t.TempDir()
	var b strings.Builder
	for i := 0; i < maxScripts+200; i++ {
		b.WriteString("t")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString(string(rune('a' + i%26)))
		b.WriteString(strings.Repeat("y", i/26))
		b.WriteString(":\n\ttrue\n")
	}
	write(t, root, "GNUmakefile", b.String())
	m := toolOf(t, scan(t, root, 1)[0], "make")
	if m.File != "GNUmakefile" || len(m.Scripts) != maxScripts || m.Note == "" {
		t.Fatalf("file=%s scripts=%d note=%q", m.File, len(m.Scripts), m.Note)
	}
}

func TestMonorepoOneRepoManyPackages(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "dock-duck")
	write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
	write(t, repo, "package.json", `{"scripts":{"build":"x"}}`)
	write(t, repo, "apps/web/package.json", `{"scripts":{"dev":"vite"}}`)
	write(t, repo, "apps/server/go.mod", "module x\n\ngo 1.26\n")
	write(t, repo, "apps/web/node_modules/dep/package.json", `{"scripts":{"x":"y"}}`)
	repos := scan(t, root, 4)
	if len(repos) != 1 {
		t.Fatalf("one repository expected, got %d: %+v", len(repos), repos)
	}
	r := repos[0]
	var rels []string
	for _, p := range r.Packages {
		rels = append(rels, p.Rel)
	}
	eq(t, rels, []string{".", "apps/server", "apps/web"})
	eq(t, r.Tools, []string{"npm", "go"})
	if r.Branch != "main" {
		t.Errorf("branch %q", r.Branch)
	}
}

func TestDepthHiddenAndDependencyDirectories(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/package.json", `{}`)
	write(t, root, "a/b/c/d/package.json", `{}`)
	write(t, root, ".hidden/package.json", `{}`)
	write(t, root, "node_modules/x/package.json", `{}`)
	write(t, root, "vendor/y/composer.json", `{}`)
	write(t, root, "target/z/Cargo.toml", `[package]`)
	repos := scan(t, root, 3)
	if len(repos) != 1 || repos[0].Name != "a" || len(repos[0].Packages) != 1 {
		t.Fatalf("only a, shallow: %+v", repos)
	}
	// depth 4 reaches a/b/c/d. Without a .git the repository is the directory itself,
	// so it is a second repository, not a second package of "a".
	deeper := scan(t, root, 4)
	if len(deeper) != 2 || deeper[1].Name != "d" {
		t.Errorf("depth 4 reaches a/b/c/d: %+v", deeper)
	}
	// with a .git above them both belong to one repository
	write(t, root, "a/.git/HEAD", "ref: refs/heads/main\n")
	if g := scan(t, root, 4); len(g) != 1 || len(g[0].Packages) != 2 {
		t.Errorf("git decides what a repository is: %+v", g)
	}
}

func TestRepoRootNeverClimbsAboveTheScannedRoot(t *testing.T) {
	outer := t.TempDir()
	write(t, outer, ".git/HEAD", "ref: refs/heads/dotfiles\n")
	root := filepath.Join(outer, "code")
	write(t, root, "proj/package.json", `{}`)
	r := scan(t, root, 2)[0]
	if r.Git || r.Name != "proj" || r.Dir != filepath.Join(root, "proj") {
		t.Fatalf("a repository above the root must not swallow the project: %+v", r)
	}
}

func TestGitBranchForms(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a/.git/HEAD", "ref: refs/heads/main\n")
	write(t, dir, "b/.git/HEAD", "0123456789abcdef0123456789abcdef01234567\n")
	write(t, dir, "c/.git", "gitdir: ../real\n")
	write(t, dir, "real/HEAD", "ref: refs/heads/wt\n")
	for rel, want := range map[string]string{"a": "main", "b": "0123456", "c": "wt", "none": ""} {
		if got := gitBranch(filepath.Join(dir, rel)); got != want {
			t.Errorf("%s: got %q want %q", rel, got, want)
		}
	}
}

func TestOversizedManifestIsAProblemNotAnOutOfMemory(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"scripts":{"a":"`+strings.Repeat("x", maxFile+10)+`"}}`)
	n := toolOf(t, scan(t, root, 1)[0], "npm")
	if n.Problem == "" || len(n.Scripts) != 0 {
		t.Errorf("%+v", n)
	}
}

func TestAWorkspacePackageInheritsTheManagerOfItsWorkspaceRoot(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "mono")
	write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
	write(t, repo, "package.json", `{"name":"mono","scripts":{"build":"x"}}`)
	write(t, repo, "pnpm-lock.yaml", "")
	write(t, repo, "apps/web/package.json", `{"scripts":{"dev":"vite"}}`)
	write(t, repo, "apps/web/deep/er/package.json", `{"scripts":{"a":"b"}}`)
	// its own lockfile wins over the root's
	write(t, repo, "apps/old/package.json", `{"scripts":{"a":"b"}}`)
	write(t, repo, "apps/old/yarn.lock", "")
	// the packageManager field at the root is inherited too (Corepack applies it to the tree)
	other := filepath.Join(root, "other")
	write(t, other, ".git/HEAD", "ref: refs/heads/main\n")
	write(t, other, "package.json", `{"packageManager":"bun@1.1.0"}`)
	write(t, other, "pkg/package.json", `{"scripts":{"a":"b"}}`)

	by := map[string]map[string]string{}
	for _, r := range scan(t, root, 5) {
		by[r.Name] = map[string]string{}
		for _, p := range r.Packages {
			for _, tl := range p.Tools {
				by[r.Name][p.Rel] = tl.Manager
			}
		}
	}
	for rel, want := range map[string]string{".": "pnpm", "apps/web": "pnpm", "apps/web/deep/er": "pnpm", "apps/old": "yarn"} {
		if got := by["mono"][rel]; got != want {
			t.Errorf("mono %s: got %q want %q", rel, got, want)
		}
	}
	if got := by["other"]["pkg"]; got != "bun" {
		t.Errorf("a packageManager field at the workspace root applies below it: %q", got)
	}
	// and the commands follow
	n := toolOfPkg(t, scan(t, root, 5), "mono", "apps/web", "npm")
	if n.Install != "pnpm install" || strings.Join(find(t, n.Scripts, "dev").Argv, " ") != "pnpm run dev" {
		t.Errorf("%+v", n)
	}
}

func TestManagerLookupStopsAtTheRepositoryAndTheRoot(t *testing.T) {
	outer := t.TempDir()
	write(t, outer, "pnpm-lock.yaml", "") // above the scanned root: must not leak in
	root := filepath.Join(outer, "code")
	write(t, root, "a/.git/HEAD", "ref: refs/heads/x\n")
	write(t, root, "a/package.json", `{}`)
	write(t, root, "yarn.lock", "") // in the scanned root but outside the repository
	write(t, root, "a/sub/package.json", `{}`)
	for _, r := range scan(t, root, 3) {
		for _, p := range r.Packages {
			for _, tl := range p.Tools {
				if tl.Manager != "npm" {
					t.Errorf("%s/%s took a manager from outside its repository: %s", r.Name, p.Rel, tl.Manager)
				}
			}
		}
	}
}

func toolOfPkg(t *testing.T, repos []Repo, repo, rel, id string) Tool {
	t.Helper()
	for _, r := range repos {
		if r.Name != repo {
			continue
		}
		for _, p := range r.Packages {
			if p.Rel == rel {
				for _, tl := range p.Tools {
					if tl.ID == id {
						return tl
					}
				}
			}
		}
	}
	t.Fatalf("no %s/%s/%s", repo, rel, id)
	return Tool{}
}
