// Package autostart writes and removes the freedesktop "start at login" entry of the
// desktop app (~/.config/autostart/<id>.desktop). The file IS the setting: nothing about it
// is kept in DockDuck's own config, so it cannot disagree with what the desktop session does.
package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileName is the entry's name. It is also the desktop id of the app's launcher, so the
// session shows one DockDuck, not two.
const FileName = "io.github.mnr73.dockduck.desktop"

// Dir is the user's autostart folder ($XDG_CONFIG_HOME/autostart, else ~/.config/autostart).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "autostart"), nil
}

// Path is the full path of the entry.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, FileName), nil
}

// Enabled reports whether the session will start DockDuck at login: the entry exists and
// is not switched off the way desktops switch an entry off (Hidden=true or
// X-GNOME-Autostart-enabled=false).
func Enabled() (bool, error) {
	p, err := Path()
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.EqualFold(line, "Hidden=true") || strings.EqualFold(line, "X-GNOME-Autostart-enabled=false") {
			return false, nil
		}
	}
	return true, nil
}

// Enable writes the entry so that `exe args...` runs at login.
func Enable(exe string, args ...string) error {
	if !filepath.IsAbs(exe) {
		return fmt.Errorf("autostart needs an absolute path, got %q", exe)
	}
	p, err := Path()
	if err != nil {
		return err
	}
	return write(p, render(exe, args))
}

// Disable removes the entry. A missing entry is already disabled.
func Disable() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Refresh rewrites an entry that is on but points somewhere else (the program was moved or
// reinstalled elsewhere), so "start at login" keeps working without the user touching it.
// It never creates an entry that is not there and never turns a disabled one on.
func Refresh(exe string, args ...string) (changed bool, err error) {
	on, err := Enabled()
	if err != nil || !on {
		return false, err
	}
	p, err := Path()
	if err != nil {
		return false, err
	}
	have, err := os.ReadFile(p)
	if err != nil {
		return false, err
	}
	want := render(exe, args)
	if string(have) == want {
		return false, nil
	}
	return true, write(p, want)
}

func write(p, content string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".dockduck-autostart-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, p); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func render(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quote(exe))
	for _, a := range args {
		parts = append(parts, quote(a))
	}
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=DockDuck\n" +
		"Comment=Docker Compose projects, scripts and git, in one window\n" +
		"Exec=" + strings.Join(parts, " ") + "\n" +
		"Icon=dockduck\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

// quote follows the Desktop Entry spec for Exec: an argument with a reserved character is
// wrapped in double quotes, and inside them `"`, "`", `$` and `\` take a backslash; then the
// file's own string escaping doubles every backslash.
func quote(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`") {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return `"` + strings.ReplaceAll(b.String(), `\`, `\\`) + `"`
}
