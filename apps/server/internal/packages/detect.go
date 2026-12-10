package packages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// maxFile bounds what the detectors read: a manifest larger than this is a sign of
// something else (a data file called package.json) and is reported, not parsed.
const maxFile = 2 << 20

// maxScripts bounds the scripts listed for one tool (a generated Makefile can have
// thousands of targets).
const maxScripts = 300

// validName is what a script name may look like to be runnable. It starts with a
// letter or digit (so it can never be read as an option) and has no spaces or shell
// characters. A script with another name is listed but not runnable.
var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:_.\-/@]{0,99}$`)

// dirInfo is one directory listing, read once for all the detectors.
type dirInfo struct {
	dir   string
	files map[string]bool
	dirs  map[string]bool
}

func (d dirInfo) has(name string) bool { return d.files[name] }
func (d dirInfo) path(name string) string {
	return filepath.Join(d.dir, name)
}

func readDir(dir string) (dirInfo, bool) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return dirInfo{}, false
	}
	d := dirInfo{dir: dir, files: map[string]bool{}, dirs: map[string]bool{}}
	for _, e := range ents {
		switch {
		case e.Type().IsRegular():
			d.files[e.Name()] = true
		case e.IsDir():
			d.dirs[e.Name()] = true
		}
	}
	return d, true
}

// detectTools reports every toolchain whose marker file is in dir, in the order the
// UI lists them. It only reads files.
func detectTools(dir, root string) []Tool {
	d, ok := readDir(dir)
	if !ok {
		return nil
	}
	var out []Tool
	add := func(t Tool) { out = append(out, t) }
	if d.has("artisan") {
		add(artisanTool(d))
	}
	if d.has("composer.json") {
		add(composerTool(d))
	}
	if d.has("package.json") {
		add(nodeTool(d, root))
	}
	if d.has("pyproject.toml") {
		add(pythonTool(d))
	}
	if d.has("pubspec.yaml") {
		add(dartTool(d))
	}
	if d.has("Cargo.toml") {
		add(cargoTool(d))
	}
	if d.has("go.mod") {
		add(goTool(d))
	}
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		if d.has(name) {
			add(makeTool(d, name))
			break
		}
	}
	return out
}

// script builds a runnable script from an argv.
func script(name, label string, argv []string, body string) Script {
	return Script{
		Name: name, Label: label, Command: strings.Join(argv, " "),
		Body: clip(body), Runnable: true, Argv: argv,
	}
}

// unrunnable lists a script DockDuck will not run, with the reason as its command.
func unrunnable(name, body, why string) Script {
	return Script{Name: name, Label: name, Command: why, Body: clip(body)}
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	const max = 240
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

func readSmall(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxFile {
		return nil, fmt.Errorf("file is larger than %d MiB", maxFile>>20)
	}
	return os.ReadFile(path)
}

type entry struct{ key, value string }

// orderedEntries reads a JSON object keeping the order of its keys (a Go map would
// lose it, and scripts read best in the order the author wrote them). Values that are
// arrays (Composer chains) are joined; anything else is shown as written.
func orderedEntries(raw json.RawMessage) ([]entry, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New(`"scripts" is not an object`)
	}
	var out []entry
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out = append(out, entry{key: k.(string), value: display(v)})
	}
	return out, nil
}

func display(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	var list []json.RawMessage
	if json.Unmarshal(v, &list) == nil {
		parts := make([]string, 0, len(list))
		for _, x := range list {
			parts = append(parts, display(x))
		}
		return strings.Join(parts, " && ")
	}
	return string(v)
}

/* --------------------------------- Node ---------------------------------- */

var nodeManagers = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true}

func nodeTool(d dirInfo, root string) Tool {
	var m struct {
		PackageManager string          `json:"packageManager"`
		Scripts        json.RawMessage `json:"scripts"`
	}
	inherited := inheritedManager(d.dir, root)
	manager := nodeManager(d, "", inherited)
	t := Tool{ID: "npm", File: "package.json", Scripts: []Script{}}
	b, err := readSmall(d.path("package.json"))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil {
		t.Problem = "package.json could not be read: " + firstLine(err.Error())
		t.Label, t.Manager, t.Bin = manager, manager, manager
		return t
	}
	manager = nodeManager(d, m.PackageManager, inherited)
	t.Label, t.Manager, t.Bin = manager, manager, manager
	t.Install = manager + " install"
	t.InstallArgv = []string{manager, "install"}

	items, err := orderedEntries(m.Scripts)
	if err != nil {
		t.Problem = "package.json: " + err.Error()
		return t
	}
	for _, it := range items {
		if len(t.Scripts) >= maxScripts {
			break
		}
		if !validName.MatchString(it.key) {
			t.Scripts = append(t.Scripts, unrunnable(it.key, it.value, "not runnable: unusual name"))
			continue
		}
		t.Scripts = append(t.Scripts, script(it.key, it.key, []string{manager, "run", it.key}, it.value))
	}
	return t
}

// nodeManager is the package manager of a Node project: its own `packageManager`
// field (Corepack), then its own lockfile, then what the workspace it belongs to
// uses (see inheritedManager), then npm.
func nodeManager(d dirInfo, field, inherited string) string {
	if m := managerFromField(field); m != "" {
		return m
	}
	if m := managerFromLockfile(d); m != "" {
		return m
	}
	if inherited != "" {
		return inherited
	}
	return "npm"
}

func managerFromField(field string) string {
	if name, _, _ := strings.Cut(field, "@"); nodeManagers[name] {
		return name
	}
	return ""
}

func managerFromLockfile(d dirInfo) string {
	switch {
	case d.has("pnpm-lock.yaml"):
		return "pnpm"
	case d.has("yarn.lock"):
		return "yarn"
	case d.has("bun.lock") || d.has("bun.lockb"):
		return "bun"
	}
	return ""
}

// inheritedManager is the manager of the workspace a package lives in: a monorepo
// keeps one lockfile (or one `packageManager` field) at its top, and `apps/web`
// below it is installed and run with that manager. The climb starts above dir and
// stops at the repository's top; it never goes above the scanned root, so a lockfile
// somewhere in $HOME cannot decide anything. A directory without a repository is its
// own boundary and inherits nothing.
func inheritedManager(dir, root string) string {
	top, _ := repoOf(dir, root)
	for cur := dir; cur != top; {
		cur = filepath.Dir(cur)
		d, ok := readDir(cur)
		if !ok {
			return ""
		}
		if d.has("package.json") {
			var m struct {
				PackageManager string `json:"packageManager"`
			}
			if b, err := readSmall(d.path("package.json")); err == nil && json.Unmarshal(b, &m) == nil {
				if f := managerFromField(m.PackageManager); f != "" {
					return f
				}
			}
		}
		if l := managerFromLockfile(d); l != "" {
			return l
		}
	}
	return ""
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

/* -------------------------------- Composer -------------------------------- */

// composerEvents are hooks Composer fires itself; running one by hand is not what
// anybody wants from a list of scripts.
var composerEvents = map[string]bool{
	"pre-install-cmd": true, "post-install-cmd": true, "pre-update-cmd": true,
	"post-update-cmd": true, "post-status-cmd": true, "pre-archive-cmd": true,
	"post-archive-cmd": true, "pre-autoload-dump": true, "post-autoload-dump": true,
	"post-root-package-install": true, "post-create-project-cmd": true,
	"pre-operations-exec": true, "pre-package-install": true, "post-package-install": true,
	"pre-package-update": true, "post-package-update": true,
	"pre-package-uninstall": true, "post-package-uninstall": true,
}

func composerTool(d dirInfo) Tool {
	t := Tool{ID: "composer", Label: "Composer", File: "composer.json", Bin: "composer", Scripts: []Script{}}
	var m struct {
		Scripts json.RawMessage   `json:"scripts"`
		Require map[string]string `json:"require"`
	}
	b, err := readSmall(d.path("composer.json"))
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil {
		t.Problem = "composer.json could not be read: " + firstLine(err.Error())
		return t
	}
	t.Install = "composer install"
	t.InstallArgv = []string{"composer", "install"}
	if v := m.Require["php"]; v != "" {
		t.Info = "PHP " + v
	}
	items, err := orderedEntries(m.Scripts)
	if err != nil {
		t.Problem = "composer.json: " + err.Error()
		return t
	}
	for _, it := range items {
		if composerEvents[it.key] || len(t.Scripts) >= maxScripts {
			continue
		}
		if !validName.MatchString(it.key) {
			t.Scripts = append(t.Scripts, unrunnable(it.key, it.value, "not runnable: unusual name"))
			continue
		}
		t.Scripts = append(t.Scripts, script(it.key, it.key, []string{"composer", "run-script", it.key}, it.value))
	}
	return t
}

/* --------------------------------- Laravel -------------------------------- */

// artisanCommands is a fixed list: `php artisan list` would boot the application
// (and so run its code), which a scan must never do.
var artisanCommands = []struct{ name, body string }{
	{"serve", "Start the development server"},
	{"migrate", "Run the database migrations"},
	{"migrate:status", "Show which migrations ran"},
	{"queue:work", "Process queued jobs"},
	{"test", "Run the application tests"},
	{"tinker", "Interactive shell"},
	{"optimize:clear", "Clear the cached bootstrap files"},
}

func artisanTool(d dirInfo) Tool {
	t := Tool{ID: "artisan", Label: "Artisan", File: "artisan", Bin: "php", Scripts: []Script{}, Info: laravelVersion(d)}
	for _, c := range artisanCommands {
		t.Scripts = append(t.Scripts, script(c.name, c.name, []string{"php", "artisan", c.name}, c.body))
	}
	return t
}

var majorMinor = regexp.MustCompile(`\d+\.\d+`)

// laravelVersion reads the installed framework version from composer.lock, else the
// constraint from composer.json. "" when neither says.
func laravelVersion(d dirInfo) string {
	if d.has("composer.lock") {
		if b, err := readSmall(d.path("composer.lock")); err == nil {
			var l struct {
				Packages []struct {
					Name    string `json:"name"`
					Version string `json:"version"`
				} `json:"packages"`
			}
			if json.Unmarshal(b, &l) == nil {
				for _, p := range l.Packages {
					if p.Name == "laravel/framework" {
						if v := majorMinor.FindString(p.Version); v != "" {
							return "Laravel " + v
						}
					}
				}
			}
		}
	}
	if b, err := readSmall(d.path("composer.json")); err == nil {
		var m struct {
			Require map[string]string `json:"require"`
		}
		if json.Unmarshal(b, &m) == nil {
			if v := m.Require["laravel/framework"]; v != "" {
				return "Laravel " + v
			}
		}
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
