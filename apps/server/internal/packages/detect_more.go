package packages

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

/* --------------------------------- Python --------------------------------- */

// pythonTool lists what a pyproject.toml declares. The manager (uv, poetry, pip) is
// chosen from the lockfile or the build backend. Console scripts are listed but not
// runnable for pip: they only exist inside an activated environment.
func pythonTool(d dirInfo) Tool {
	t := Tool{ID: "python", File: "pyproject.toml", Scripts: []Script{}}
	var m struct {
		Project struct {
			RequiresPython string            `toml:"requires-python"`
			Scripts        map[string]string `toml:"scripts"`
		} `toml:"project"`
		Tool struct {
			Poetry *struct {
				Scripts map[string]any `toml:"scripts"`
			} `toml:"poetry"`
			UV *struct{} `toml:"uv"`
		} `toml:"tool"`
		BuildSystem struct {
			Backend string `toml:"build-backend"`
		} `toml:"build-system"`
	}
	b, err := readSmall(d.path("pyproject.toml"))
	if err == nil {
		_, err = toml.Decode(string(b), &m)
	}
	manager := pythonManager(d, m.Tool.Poetry != nil, m.Tool.UV != nil, m.BuildSystem.Backend)
	t.Label, t.Manager = manager, manager
	t.Bin = map[string]string{"uv": "uv", "poetry": "poetry"}[manager]
	if t.Bin == "" {
		t.Bin = "python3"
	}
	if err != nil {
		t.Problem = "pyproject.toml could not be read: " + firstLine(err.Error())
		return t
	}
	if m.Project.RequiresPython != "" {
		t.Info = "Python " + m.Project.RequiresPython
	}
	switch manager {
	case "uv":
		t.Install, t.InstallArgv = "uv sync", []string{"uv", "sync"}
	case "poetry":
		t.Install, t.InstallArgv = "poetry install", []string{"poetry", "install"}
	default:
		t.Install, t.InstallArgv = "python3 -m pip install -e .", []string{"python3", "-m", "pip", "install", "-e", "."}
	}

	names := map[string]string{}
	for k, v := range m.Project.Scripts {
		names[k] = v
	}
	if m.Tool.Poetry != nil {
		for k, v := range m.Tool.Poetry.Scripts {
			names[k] = fmt.Sprint(v)
		}
	}
	for _, name := range sortedKeys(names) {
		if len(t.Scripts) >= maxScripts {
			break
		}
		switch {
		case !validName.MatchString(name):
			t.Scripts = append(t.Scripts, unrunnable(name, names[name], "not runnable: unusual name"))
		case manager == "uv":
			t.Scripts = append(t.Scripts, script(name, name, []string{"uv", "run", name}, names[name]))
		case manager == "poetry":
			t.Scripts = append(t.Scripts, script(name, name, []string{"poetry", "run", name}, names[name]))
		default:
			t.Scripts = append(t.Scripts, unrunnable(name, names[name], "needs an activated environment (pip)"))
		}
	}
	// plain scripts next to the manifest: the thing people actually run in small repos
	for _, f := range sortedKeys(d.files) {
		if len(t.Scripts) >= maxScripts {
			break
		}
		if strings.HasSuffix(f, ".py") && validName.MatchString(f) && isEntryScript(f) {
			switch manager {
			case "uv":
				t.Scripts = append(t.Scripts, script(f, "run "+f, []string{"uv", "run", f}, ""))
			case "poetry":
				t.Scripts = append(t.Scripts, script(f, "run "+f, []string{"poetry", "run", "python", f}, ""))
			}
		}
	}
	return t
}

// isEntryScript picks the .py files at the top of a project that look meant to be run
// (main, run, train, eval ...), not every module.
func isEntryScript(name string) bool {
	base := strings.TrimSuffix(name, ".py")
	for _, w := range []string{"main", "app", "run", "train", "eval", "serve", "manage", "cli", "start"} {
		if base == w || strings.HasPrefix(base, w+"_") {
			return true
		}
	}
	return false
}

func pythonManager(d dirInfo, poetry, uv bool, backend string) string {
	switch {
	case d.has("uv.lock") || uv:
		return "uv"
	case d.has("poetry.lock") || poetry || strings.Contains(backend, "poetry"):
		return "poetry"
	}
	return "pip"
}

/* --------------------------------- Flutter -------------------------------- */

// dartTool is Flutter when the pubspec depends on the Flutter SDK, plain Dart
// otherwise.
func dartTool(d dirInfo) Tool {
	b, err := readSmall(d.path("pubspec.yaml"))
	flutter := err == nil && flutterRe.Match(b)
	if !flutter {
		t := Tool{ID: "dart", Label: "Dart", File: "pubspec.yaml", Bin: "dart", Scripts: []Script{}}
		if err != nil {
			t.Problem = "pubspec.yaml could not be read: " + firstLine(err.Error())
			return t
		}
		t.Install, t.InstallArgv = "dart pub get", []string{"dart", "pub", "get"}
		for _, c := range [][]string{{"run"}, {"test"}, {"analyze"}} {
			t.Scripts = append(t.Scripts, script(c[0], c[0], append([]string{"dart"}, c...), ""))
		}
		return t
	}
	t := Tool{ID: "flutter", Label: "Flutter", File: "pubspec.yaml", Bin: "flutter", Scripts: []Script{}}
	t.Install, t.InstallArgv = "flutter pub get", []string{"flutter", "pub", "get"}
	for _, c := range []struct {
		name string
		argv []string
	}{
		{"run", []string{"flutter", "run"}},
		{"build apk", []string{"flutter", "build", "apk"}},
		{"build ios", []string{"flutter", "build", "ios", "--no-codesign"}},
		{"test", []string{"flutter", "test"}},
		{"analyze", []string{"flutter", "analyze"}},
		{"pub get", []string{"flutter", "pub", "get"}},
	} {
		t.Scripts = append(t.Scripts, script(c.name, c.name, c.argv, ""))
	}
	return t
}

// A pubspec of a Flutter app/package lists the SDK as a dependency.
var flutterRe = regexp.MustCompile(`(?m)^\s*sdk:\s*flutter\s*$`)

/* ---------------------------------- Rust ---------------------------------- */

func cargoTool(d dirInfo) Tool {
	t := Tool{ID: "cargo", Label: "Cargo", File: "Cargo.toml", Bin: "cargo", Scripts: []Script{}}
	var m struct {
		Bin []struct {
			Name string `toml:"name"`
		} `toml:"bin"`
		Workspace *struct{} `toml:"workspace"`
	}
	b, err := readSmall(d.path("Cargo.toml"))
	if err == nil {
		_, err = toml.Decode(string(b), &m)
	}
	if err != nil {
		t.Problem = "Cargo.toml could not be read: " + firstLine(err.Error())
		return t
	}
	t.Install, t.InstallArgv = "cargo fetch", []string{"cargo", "fetch"}
	for _, c := range []string{"run", "build", "test", "check", "clippy"} {
		t.Scripts = append(t.Scripts, script(c, c, []string{"cargo", c}, ""))
	}
	for _, bin := range m.Bin {
		if bin.Name != "" && validName.MatchString(bin.Name) && len(t.Scripts) < maxScripts {
			n := "run --bin " + bin.Name
			t.Scripts = append(t.Scripts, script(n, n, []string{"cargo", "run", "--bin", bin.Name}, ""))
		}
	}
	if m.Workspace != nil {
		t.Note = "Cargo workspace: commands run for the whole workspace"
	}
	return t
}

/* ----------------------------------- Go ----------------------------------- */

func goTool(d dirInfo) Tool {
	t := Tool{ID: "go", Label: "Go", File: "go.mod", Bin: "go", Scripts: []Script{}}
	t.Install, t.InstallArgv = "go mod download", []string{"go", "mod", "download"}
	if b, err := readSmall(d.path("go.mod")); err == nil {
		if m := goDirective.FindSubmatch(b); m != nil {
			t.Info = "Go " + string(m[1])
		}
	} else {
		t.Problem = "go.mod could not be read: " + firstLine(err.Error())
		return t
	}
	for _, c := range []struct {
		name string
		argv []string
	}{
		{"test", []string{"go", "test", "./..."}},
		{"build", []string{"go", "build", "./..."}},
		{"vet", []string{"go", "vet", "./..."}},
	} {
		t.Scripts = append(t.Scripts, script(c.name, c.name, c.argv, ""))
	}
	// `go run ./cmd/<name>` for every command directory that has a main package file
	if ents, err := os.ReadDir(d.path("cmd")); err == nil {
		for _, e := range ents {
			if e.IsDir() && validName.MatchString(e.Name()) && len(t.Scripts) < maxScripts {
				n := "run ./cmd/" + e.Name()
				t.Scripts = append(t.Scripts, script(n, n, []string{"go", "run", "./cmd/" + e.Name()}, ""))
			}
		}
	} else if d.has("main.go") {
		t.Scripts = append([]Script{script("run", "run", []string{"go", "run", "."}, "")}, t.Scripts...)
	}
	return t
}

var goDirective = regexp.MustCompile(`(?m)^go\s+(\d+(?:\.\d+)*)`)

/* ---------------------------------- Make ---------------------------------- */

// makeTool parses target names out of the Makefile text. It never runs `make -p` or
// `make -n`: those evaluate the file (including `$(shell …)`), which is running the
// repository's code.
func makeTool(d dirInfo, file string) Tool {
	t := Tool{ID: "make", Label: "Make", File: file, Bin: "make", Scripts: []Script{}}
	f, err := os.Open(d.path(file))
	if err != nil {
		t.Problem = file + " could not be read: " + firstLine(err.Error())
		return t
	}
	defer f.Close()

	var phony = map[string]bool{}
	var targets []string
	seen := map[string]bool{}
	docs := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), maxFile)
	lastComment := ""
	read := 0
	for sc.Scan() {
		line := sc.Text()
		read += len(line) + 1
		if read > maxFile {
			t.Note = "Makefile is large: only the first part was read"
			break
		}
		if strings.HasPrefix(line, "\t") {
			lastComment = ""
			continue
		}
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "#") {
			lastComment = strings.TrimSpace(strings.TrimLeft(trim, "#"))
			continue
		}
		if m := phonyRe.FindStringSubmatch(line); m != nil {
			for _, n := range strings.Fields(m[1]) {
				phony[n] = true
			}
			continue
		}
		m := targetRe.FindStringSubmatch(line)
		if m == nil {
			lastComment = ""
			continue
		}
		for _, name := range strings.Fields(m[1]) {
			if strings.ContainsAny(name, "%$()/") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "-") {
				continue // pattern rules, variables, special targets, file paths
			}
			if !seen[name] {
				seen[name] = true
				targets = append(targets, name)
				if lastComment != "" {
					docs[name] = lastComment
				}
			}
		}
		if after := strings.TrimSpace(m[2]); strings.HasPrefix(after, "##") && len(targets) > 0 {
			docs[targets[len(targets)-1]] = strings.TrimSpace(strings.TrimLeft(after, "#"))
		}
		lastComment = ""
	}
	for _, name := range targets {
		if len(t.Scripts) >= maxScripts {
			t.Note = fmt.Sprintf("only the first %d targets are listed", maxScripts)
			break
		}
		if !validName.MatchString(name) {
			continue
		}
		t.Scripts = append(t.Scripts, script(name, name, []string{"make", name}, docs[name]))
	}
	return t
}

var (
	// `name other: deps` (a rule), but not `VAR := value` or `VAR = value`
	targetRe = regexp.MustCompile(`^([A-Za-z0-9_][^:=#\s]*(?:\s+[A-Za-z0-9_][^:=#\s]*)*)\s*:(?:[^=]|$)(.*)$`)
	phonyRe  = regexp.MustCompile(`^\.PHONY\s*:\s*(.*)$`)
)
