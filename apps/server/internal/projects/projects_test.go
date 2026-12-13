package projects

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"dockduck/internal/config"
	"dockduck/internal/dockercli"
)

func TestParseStatus(t *testing.T) {
	cases := []struct {
		in     string
		r, t   int
		status string
	}{
		{"running(4)", 4, 4, "running"},
		{"running(2), exited(1)", 2, 3, "partial"},
		{"exited(6)", 0, 6, "stopped"},
		{"", 0, 0, "stopped"},
	}
	for _, c := range cases {
		r, tot, st := parseStatus(c.in)
		if r != c.r || tot != c.t || st != c.status {
			t.Errorf("%q -> %d %d %s", c.in, r, tot, st)
		}
	}
}

func TestDefaultName(t *testing.T) {
	if got := DefaultName("/x/My App.v2"); got != "myappv2" {
		t.Errorf("got %q", got)
	}
}

func TestListMerge(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string) string {
		d := filepath.Join(root, rel)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "compose.yaml"), []byte("services: {}"), 0o644)
		return d
	}
	up, down := mk("up"), mk("down")
	outside := "/elsewhere/proj"

	st, _ := config.Open(filepath.Join(t.TempDir(), "c.json"))
	_ = st.Update(func(c *config.Config) error { c.Roots = []config.Root{{ID: "r", Path: root}}; return nil })

	ls := `[{"Name":"custom-name","Status":"running(2), exited(1)","ConfigFiles":"` + filepath.Join(up, "compose.yaml") + `"},` +
		`{"Name":"ext","Status":"exited(1)","ConfigFiles":"` + outside + `/compose.yml"}]`
	r := dockercli.RunnerFunc(func(_ context.Context, a ...string) ([]byte, error) { return []byte(ls), nil })
	svc := &Service{Docker: r, Store: st}

	got, err := svc.List(context.Background(), "default")
	if err != nil || len(got) != 3 {
		t.Fatalf("%v %+v", err, got)
	}
	by := map[string]Project{}
	for _, p := range got {
		by[p.Dir] = p
	}
	if p := by[up]; p.Name != "custom-name" || p.Status != "partial" || p.Running != 2 || p.Root == "" {
		t.Errorf("up: %+v", p)
	}
	if p := by[down]; p.Status != "stopped" || p.Name != "down" {
		t.Errorf("down: %+v", p)
	}
	if p := by[outside]; p.Name != "ext" || p.Root != "" || p.Status != "stopped" {
		t.Errorf("ext: %+v", p)
	}
}

// Containers created from docker-compose.yml, file since renamed to compose.yml:
// Docker still reports the old path; the project must use the file that exists.
func TestListPrefersScannedFilesWhenDockersAreGone(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services: {}"), 0o644)
	st, _ := config.Open(filepath.Join(t.TempDir(), "c.json"))
	_ = st.Update(func(c *config.Config) error { c.Roots = []config.Root{{ID: "r", Path: root}}; return nil })

	ls := `[{"Name":"app","Status":"exited(4)","ConfigFiles":"` + filepath.Join(dir, "docker-compose.yml") + `"}]`
	r := dockercli.RunnerFunc(func(_ context.Context, a ...string) ([]byte, error) { return []byte(ls), nil })
	got, err := (&Service{Docker: r, Store: st}).List(context.Background(), "default")
	if err != nil || len(got) != 1 {
		t.Fatalf("%v %+v", err, got)
	}
	if p := got[0]; len(p.Files) != 1 || p.Files[0] != filepath.Join(dir, "compose.yml") || p.Total != 4 || !p.DockerName {
		t.Errorf("stale docker path won: %+v", p)
	}

	// docker's files still there (e.g. a -f set): they win
	_ = os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services: {}"), 0o644)
	got, _ = (&Service{Docker: r, Store: st}).List(context.Background(), "default")
	if p := got[0]; p.Files[0] != filepath.Join(dir, "docker-compose.yml") {
		t.Errorf("existing docker files must be kept: %+v", p.Files)
	}
}

// COMPOSE_FILE in .env decides, even when Docker remembers another (existing) set,
// and an .env edited after the scan is seen without a rescan.
func TestListComposeFileFromEnvWins(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	_ = os.MkdirAll(dir, 0o755)
	for _, n := range []string{"compose.yml", "compose.dev.yml"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("services: {}"), 0o644)
	}
	st, _ := config.Open(filepath.Join(t.TempDir(), "c.json"))
	_ = st.Update(func(c *config.Config) error { c.Roots = []config.Root{{ID: "r", Path: root}}; return nil })
	ls := `[{"Name":"app","Status":"created(1)","ConfigFiles":"` + filepath.Join(dir, "compose.yml") + `"}]`
	r := dockercli.RunnerFunc(func(_ context.Context, a ...string) ([]byte, error) { return []byte(ls), nil })
	svc := &Service{Docker: r, Store: st}
	got, _ := svc.List(context.Background(), "default")
	if len(got[0].Files) != 1 {
		t.Fatalf("no .env yet: docker's files: %+v", got[0].Files)
	}
	// .env written after the scan
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("COMPOSE_FILE=compose.yml:compose.dev.yml\n"), 0o644)
	got, _ = svc.List(context.Background(), "default")
	want := []string{filepath.Join(dir, "compose.yml"), filepath.Join(dir, "compose.dev.yml")}
	if p := got[0]; len(p.Files) != 2 || p.Files[0] != want[0] || p.Files[1] != want[1] || p.Root == "" {
		t.Errorf("COMPOSE_FILE must win: %+v", p)
	}
}
