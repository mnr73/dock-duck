package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func home(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "cfg"))
}

func TestEnableDisableRoundTrip(t *testing.T) {
	home(t)
	if on, err := Enabled(); on || err != nil {
		t.Fatalf("off by default: %v %v", on, err)
	}
	if err := Enable("/home/me/.local/bin/dockduck-desktop", "--hidden"); err != nil {
		t.Fatal(err)
	}
	if on, _ := Enabled(); !on {
		t.Fatal("must be on after Enable")
	}
	p, _ := Path()
	raw, _ := os.ReadFile(p)
	for _, want := range []string{"Exec=/home/me/.local/bin/dockduck-desktop --hidden\n", "Type=Application", "Icon=dockduck", "Terminal=false"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("entry lacks %q:\n%s", want, raw)
		}
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if err := Disable(); err != nil {
		t.Fatal(err)
	}
	if on, _ := Enabled(); on {
		t.Fatal("must be off after Disable")
	}
	if err := Disable(); err != nil {
		t.Errorf("disabling twice is fine: %v", err)
	}
}

func TestAnEntryTheDesktopSwitchedOffCountsAsOff(t *testing.T) {
	home(t)
	p, _ := Path()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	for _, off := range []string{"Hidden=true", "X-GNOME-Autostart-enabled=false"} {
		_ = os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nExec=x\n"+off+"\n"), 0o644)
		if on, _ := Enabled(); on {
			t.Errorf("%s must read as off", off)
		}
	}
}

func TestEnableNeedsAnAbsolutePath(t *testing.T) {
	home(t)
	if err := Enable("dockduck-desktop"); err == nil {
		t.Fatal("a relative path would depend on the session's PATH")
	}
	if on, _ := Enabled(); on {
		t.Fatal("a refused Enable must leave nothing behind")
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/usr/bin/x":  "/usr/bin/x",
		"--hidden":    "--hidden",
		"/home/a b/x": `"/home/a b/x"`,
		`/p/$x`:       `"/p/\\$x"`,
		"/p/`x`":      "\"/p/\\\\`x\\\\`\"",
		`/p/a"b`:      `"/p/a\\"b"`,
		`/p/a\b`:      `"/p/a\\\\b"`,
		"":            `""`,
	} {
		if got := quote(in); got != want {
			t.Errorf("quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestRefreshHealsAMovedProgramButNeverSwitchesAnythingOn(t *testing.T) {
	home(t)
	if ch, err := Refresh("/new/dockduck-desktop", "--hidden"); ch || err != nil {
		t.Fatalf("no entry: nothing to refresh, got %v %v", ch, err)
	}
	if on, _ := Enabled(); on {
		t.Fatal("Refresh must not create an entry")
	}
	_ = Enable("/old/dockduck-desktop", "--hidden")
	if ch, err := Refresh("/new/dockduck-desktop", "--hidden"); !ch || err != nil {
		t.Fatalf("moved program must be rewritten: %v %v", ch, err)
	}
	p, _ := Path()
	if raw, _ := os.ReadFile(p); !strings.Contains(string(raw), "Exec=/new/dockduck-desktop --hidden") {
		t.Errorf("not rewritten:\n%s", raw)
	}
	if ch, _ := Refresh("/new/dockduck-desktop", "--hidden"); ch {
		t.Error("an up to date entry is left alone")
	}
	// the user switched it off in the desktop's own settings: Refresh respects that
	_ = os.WriteFile(p, []byte("[Desktop Entry]\nType=Application\nExec=/old/x\nHidden=true\n"), 0o644)
	if ch, _ := Refresh("/new/dockduck-desktop"); ch {
		t.Error("a switched-off entry stays off")
	}
}
