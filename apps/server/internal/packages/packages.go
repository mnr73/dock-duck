// Package packages finds the repositories below the configured roots and the things
// that can be run in them: package.json and composer.json scripts, artisan commands,
// Make targets, cargo/go/flutter tasks, Python entry points.
//
// Nothing here executes a repository's code. Detection only reads files. The one
// thing that is executed is `<tool> --version` (see toolchain.go), to tell the user
// which tools are installed. The commands that a later phase will run are derived
// here from what was detected plus fixed templates (Script.Argv); a client never
// sends a command line.
package packages

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dockduck/internal/config"
)

// Script is one thing that can be run in a package directory.
type Script struct {
	// Name identifies the script within its tool and is what clients send back.
	Name string `json:"name"`
	// Label is what the UI shows ("build apk" for the id "build-apk").
	Label string `json:"label"`
	// Command is the exact command line that will run, for display only.
	Command string `json:"command"`
	// Body is what the script does when the file says so (the package.json value).
	Body string `json:"body,omitempty"`
	// Runnable is false when DockDuck cannot run it safely (pip entry points need
	// an activated environment).
	Runnable bool `json:"runnable"`
	// Argv is what will be executed. Never sent to clients.
	Argv []string `json:"-"`
}

// Tool is one toolchain detected in a package directory.
type Tool struct {
	ID        string   `json:"id"`    // npm | composer | artisan | python | flutter | dart | cargo | go | make
	Label     string   `json:"label"` // what the UI calls it: pnpm, Composer, Artisan, uv, ...
	File      string   `json:"file"`  // the file that told us
	Manager   string   `json:"manager,omitempty"`
	Info      string   `json:"info,omitempty"` // "Laravel 11.31", "Python >=3.11"
	Bin       string   `json:"bin"`            // the program that runs the scripts
	Installed bool     `json:"installed"`      // Bin is on the PATH of the server
	Scripts   []Script `json:"scripts"`
	// Install is the command that installs dependencies ("" when there is none).
	Install string `json:"install,omitempty"`
	// InstallArgv is what will be executed. Never sent to clients.
	InstallArgv []string `json:"-"`
	// Problem says why the file could not be read (a broken package.json).
	Problem string `json:"problem,omitempty"`
	// Note is something the user should know about this tool's scripts.
	Note string `json:"note,omitempty"`
}

// Package is a directory that holds at least one tool. A repository has one or more.
type Package struct {
	ID    string `json:"id"`
	Dir   string `json:"dir"`
	Rel   string `json:"rel"` // "." for the repository root, else relative to it
	Tools []Tool `json:"tools"`
}

// Repo is the nearest `.git` ancestor of its packages (or the package itself when
// there is no git repository).
type Repo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Dir         string    `json:"dir"`
	Root        string    `json:"root"`
	Git         bool      `json:"git"`
	Branch      string    `json:"branch,omitempty"`
	Tools       []string  `json:"tools"` // distinct tool ids, in detection order
	ScriptCount int       `json:"script_count"`
	Packages    []Package `json:"packages"`
}

// Result is what the API returns.
type Result struct {
	Repos []Repo `json:"repos"`
	// ToolCounts is the number of repositories that have each tool.
	ToolCounts map[string]int `json:"tool_counts"`
	Toolchains []Toolchain    `json:"toolchains"`
	ScannedAt  time.Time      `json:"scanned_at"`
	Roots      int            `json:"roots"`
}

// Service scans on demand and keeps the last result. Scanning is lazy (the first
// request) and again whenever the roots or the scan depth changed.
type Service struct {
	Store *config.Store
	// Exec runs `<tool> --version`. nil = the real thing, with the PATH scripts use.
	Exec Exec
	// Path is the PATH scripts run with (the user's shell PATH, resolved once). nil =
	// the server's own PATH.
	Path *UserPath
	// Now is the clock (tests).
	Now func() time.Time

	mu      sync.Mutex
	scanned bool
	key     string
	repos   []Repo
	counts  map[string]int
	at      time.Time

	tc   []Toolchain
	tcAt time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) exec(ctx context.Context) Exec {
	if s.Exec != nil {
		return s.Exec
	}
	path, _ := s.pathFor(ctx)
	return ExecWithPath(path)
}

// Warm starts looking up the PATH scripts use, so the first request does not wait
// for the user's shell. Safe to call any number of times.
func (s *Service) Warm() {
	if s.Path != nil {
		s.Path.Warm()
	}
}

// Get returns the last scan, scanning first when there is none or when the roots or
// the scan depth changed since.
func (s *Service) Get(ctx context.Context) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.scanned || s.key != s.settingsKey() {
		if err := s.scanLocked(ctx); err != nil {
			return Result{}, err
		}
	}
	return s.viewLocked(ctx), nil
}

// Rescan scans again, and probes the toolchains again.
func (s *Service) Rescan(ctx context.Context) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tc = nil
	if err := s.scanLocked(ctx); err != nil {
		return Result{}, err
	}
	return s.viewLocked(ctx), nil
}

// Repo returns one repository of the last scan.
func (s *Service) Repo(ctx context.Context, id string) (Repo, bool, error) {
	res, err := s.Get(ctx)
	if err != nil {
		return Repo{}, false, err
	}
	for _, r := range res.Repos {
		if r.ID == id {
			return r, true, nil
		}
	}
	return Repo{}, false, nil
}

func (s *Service) settingsKey() string {
	c := s.Store.Get()
	var b strings.Builder
	for _, r := range c.Roots {
		b.WriteString(r.Path)
		b.WriteByte(0)
	}
	b.WriteString(string(rune('0' + c.Settings.ScanDepth)))
	return b.String()
}

func (s *Service) scanLocked(ctx context.Context) error {
	c := s.Store.Get()
	depth := c.Settings.ScanDepth
	if depth <= 0 {
		depth = config.DefaultScanDepth
	}
	repos, err := Scan(ctx, c.Roots, depth)
	if err != nil {
		return err
	}
	s.repos = repos
	s.counts = countTools(repos)
	s.at = s.now()
	s.key = s.settingsKey()
	s.scanned = true
	return nil
}

// viewLocked joins the scan with the installed toolchains. The tool flags are
// copy-on-write: the stored scan is never changed, so a returned Result can be
// encoded without the lock.
func (s *Service) viewLocked(ctx context.Context) Result {
	tc := s.toolchainsLocked(ctx)
	have := make(map[string]bool, len(tc))
	for _, t := range tc {
		have[t.Bin] = t.Installed
	}
	return Result{
		Repos:      withInstalled(s.repos, have),
		ToolCounts: s.counts,
		Toolchains: tc,
		ScannedAt:  s.at,
		Roots:      len(s.Store.Get().Roots),
	}
}

func withInstalled(repos []Repo, have map[string]bool) []Repo {
	out := make([]Repo, len(repos))
	for i, r := range repos {
		r.Packages = append([]Package(nil), r.Packages...)
		for j, p := range r.Packages {
			p.Tools = append([]Tool(nil), p.Tools...)
			for k := range p.Tools {
				p.Tools[k].Installed = have[p.Tools[k].Bin]
			}
			r.Packages[j] = p
		}
		out[i] = r
	}
	return out
}

func countTools(repos []Repo) map[string]int {
	out := map[string]int{}
	for _, r := range repos {
		for _, id := range r.Tools {
			out[id]++
		}
	}
	return out
}

// skipDirs are never entered: dependency and build output directories. Hidden
// directories are skipped as well.
var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true,
	"__pycache__": true, "venv": true, "Pods": true,
}

// Scan walks the roots up to depth levels below each (the root itself is level 0)
// and groups what it finds into repositories. Unlike the Compose scan it does not
// stop at the first match: a monorepo has a package.json at the top and more below.
func Scan(ctx context.Context, roots []config.Root, depth int) ([]Repo, error) {
	type found struct {
		pkg  Package
		root string
	}
	byDir := map[string]found{}
	var order []string

	for _, r := range roots {
		root := filepath.Clean(r.Path)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			if err != nil {
				if path == root {
					return err
				}
				return fs.SkipDir // unreadable subtree
			}
			if !d.IsDir() {
				return nil
			}
			if path != root {
				name := d.Name()
				if strings.HasPrefix(name, ".") || skipDirs[name] {
					return fs.SkipDir
				}
				rel, _ := filepath.Rel(root, path)
				if strings.Count(rel, string(filepath.Separator))+1 > depth {
					return fs.SkipDir
				}
			}
			if _, seen := byDir[path]; seen {
				return nil
			}
			if tools := detectTools(path, root); len(tools) > 0 {
				byDir[path] = found{pkg: Package{ID: config.RootID(path), Dir: path, Tools: tools}, root: root}
				order = append(order, path)
			}
			return nil
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// a root that vanished is not a reason to fail the others
			continue
		}
	}

	repos := map[string]*Repo{}
	var repoOrder []string
	for _, dir := range order {
		f := byDir[dir]
		repoDir, git := repoOf(dir, f.root)
		rp, ok := repos[repoDir]
		if !ok {
			rp = &Repo{
				ID: config.RootID(repoDir), Name: filepath.Base(repoDir), Dir: repoDir,
				Root: f.root, Git: git, Packages: []Package{}, Tools: []string{},
			}
			if git {
				rp.Branch = gitBranch(repoDir)
			}
			repos[repoDir] = rp
			repoOrder = append(repoOrder, repoDir)
		}
		pkg := f.pkg
		pkg.Rel = relDir(repoDir, dir)
		rp.Packages = append(rp.Packages, pkg)
	}

	out := make([]Repo, 0, len(repoOrder))
	for _, dir := range repoOrder {
		rp := repos[dir]
		sort.SliceStable(rp.Packages, func(i, j int) bool {
			a, b := rp.Packages[i].Rel, rp.Packages[j].Rel
			if (a == ".") != (b == ".") {
				return a == "."
			}
			return a < b
		})
		seen := map[string]bool{}
		for _, p := range rp.Packages {
			for _, t := range p.Tools {
				rp.ScriptCount += len(t.Scripts)
				if !seen[t.ID] {
					seen[t.ID] = true
					rp.Tools = append(rp.Tools, t.ID)
				}
			}
		}
		out = append(out, *rp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// repoOf climbs from dir up to (and including) root looking for a `.git`. Above the
// root it never looks: a dotfiles repository in $HOME must not swallow everything.
func repoOf(dir, root string) (string, bool) {
	for cur := dir; ; cur = filepath.Dir(cur) {
		if _, err := os.Lstat(filepath.Join(cur, ".git")); err == nil {
			return cur, true
		}
		if cur == root || cur == filepath.Dir(cur) {
			return dir, false
		}
	}
}

func relDir(base, dir string) string {
	rel, err := filepath.Rel(base, dir)
	if err != nil || rel == "" {
		return "."
	}
	return filepath.ToSlash(rel)
}
