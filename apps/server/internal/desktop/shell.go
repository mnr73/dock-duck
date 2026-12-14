//go:build desktop

// Package desktop is the native window around DockDuck: the same server as the command-line
// binary, run inside this process on a free loopback port, shown in a Wails (WebKitGTK) window.
// It needs GTK 4 and WebKitGTK 6 at build time, so it is behind the `desktop` build tag.
package desktop

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"dockduck/internal/app"
	"dockduck/internal/autostart"
	"dockduck/internal/desktopbridge"
	"dockduck/internal/updater"
)

//go:embed assets/icon.png
var icon []byte

// appID is the GTK application id, the Wayland app_id and the single-instance lock name. The
// launcher file (packaging/dockduck.desktop) is named after it so the session groups the
// window, the taskbar entry and the icon as one app.
const appID = "io.github.mnr73.dockduck"

// Options configures the shell.
type Options struct {
	Version    string
	ConfigPath string
	// StartHidden starts in the tray without showing the window (autostart at login).
	StartHidden bool
	// QuitOnClose makes closing the window quit; by default it hides to the tray.
	QuitOnClose bool
	// Debug lets the page write to the log (/__desktop/log).
	Debug bool
}

// autostartArgs are what the login entry passes: start in the tray, not with a window in your face.
var autostartArgs = []string{"--hidden"}

// session is the desktop settings the UI can change (api.Desktop).
type session struct{ exe string }

func (s session) Autostart() (bool, error) { return autostart.Enabled() }

func (s session) SetAutostart(on bool) error {
	if on {
		return autostart.Enable(s.exe, autostartArgs...)
	}
	return autostart.Disable()
}

// Run starts the server and the window and returns when the application quits.
func Run(o Options) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("no free local port: %w", err)
	}
	url := "http://" + ln.Addr().String() + "/"

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find this program: %w", err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return fmt.Errorf("cannot resolve this program: %w", err)
	}
	// a login entry that points at an old place (the program was reinstalled elsewhere) is repaired,
	// but one that is off stays off and none is ever created here
	if changed, err := autostart.Refresh(exe, autostartArgs...); err != nil {
		slog.Warn("could not refresh the start-at-login entry", "err", err)
	} else if changed {
		slog.Info("start-at-login entry updated", "exe", exe)
	}

	host := &hostActions{}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- app.Run(ctx, app.Options{
			Listener:       ln,
			ConfigPath:     o.ConfigPath,
			Version:        o.Version,
			Wrap:           desktopbridge.Wrap(host, o.Debug),
			UpdaterOff:     "The desktop app is updated by running the installer in a terminal (below), not from here.",
			UpdaterCommand: updater.DesktopInstallCommand,
			Mode:           "desktop",
			Desktop:        session{exe: exe},
			Runtime:        func() map[string]string { return host.runtime() },
		})
	}()
	if err := waitReady(url+"api/v1/health", serverErr); err != nil {
		return err
	}

	a := application.New(application.Options{
		Name:        "DockDuck",
		Description: "Docker Compose projects, scripts and git, in one window",
		Icon:        icon,
		Linux:       application.LinuxOptions{ApplicationID: appID, ProgramName: appID},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID,
			// a second launch (menu, terminal) brings the running window forward
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { host.show() },
		},
		OnShutdown: stop,
	})
	host.mu.Lock()
	host.app = a
	host.mu.Unlock()

	win := a.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "DockDuck",
		Width:     1280,
		Height:    800,
		MinWidth:  900,
		MinHeight: 600,
		URL:       url,
		Hidden:    o.StartHidden,
		Linux:     application.LinuxWindow{Icon: icon},
	})
	host.mu.Lock()
	host.win = win
	host.mu.Unlock()

	if !o.QuitOnClose {
		// closing only hides the window: terminals and running scripts keep going, the tray brings it back
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			win.Hide()
		})
	}
	addTray(a, host, o)

	if !o.StartHidden {
		// the GTK window exists only once the loop runs: asking before that does nothing
		a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { host.show() })
	}
	runErr := a.Run()
	stop()
	select {
	case err := <-serverErr:
		if runErr == nil {
			runErr = err
		}
	case <-time.After(6 * time.Second):
		slog.Warn("the server did not stop in time")
	}
	return runErr
}

func addTray(a *application.App, host *hostActions, o Options) {
	tray := a.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("DockDuck")
	menu := a.NewMenu()
	menu.Add("Show DockDuck").OnClick(func(*application.Context) { host.show() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { a.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(host.show)
}

// waitReady polls the health endpoint until the in-process server answers.
func waitReady(healthURL string, serverErr <-chan error) error {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-serverErr:
			if err == nil {
				err = fmt.Errorf("the server stopped before it was ready")
			}
			return err
		default:
		}
		if r, err := http.Get(healthURL); err == nil {
			_ = r.Body.Close()
			return nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	return fmt.Errorf("the server did not answer in time")
}

// hostActions implements desktopbridge.Host and the window actions on the Wails objects.
type hostActions struct {
	mu  sync.Mutex
	app *application.App
	win *application.WebviewWindow
}

func (h *hostActions) show() {
	h.mu.Lock()
	w := h.win
	h.mu.Unlock()
	if w == nil {
		return
	}
	// a window the compositor created minimised or a tray-hidden one both need all three
	w.Show()
	w.UnMinimise()
	w.Focus()
}

// runtime is what only the window knows: the GTK and WebKit it really runs on.
func (h *hostActions) runtime() map[string]string {
	out := map[string]string{}
	h.mu.Lock()
	a := h.app
	h.mu.Unlock()
	if a == nil {
		return out
	}
	info := a.Env.Info()
	for k, v := range info.PlatformInfo {
		switch k {
		case "gtk4-runtime":
			out["gtk"] = fmt.Sprint(v)
		case "webkitgtk6-runtime":
			out["webkit"] = fmt.Sprint(v)
		case "compositor":
			// "unknown" says nothing: leave the row out instead of printing it
			if c := fmt.Sprint(v); c != "unknown" && c != "" {
				out["desktop"] = c
			}
		case "wayland":
			if w, _ := v.(bool); w {
				out["display"] = "Wayland"
			} else {
				out["display"] = "X11"
			}
		}
	}
	return out
}

func (h *hostActions) application() *application.App {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.app
}

func (h *hostActions) OpenURL(u string) error { return h.application().Browser.OpenURL(u) }

// GTK is only safe on the main thread; the bridge calls these from HTTP goroutines.
func (h *hostActions) SetClipboard(t string) bool {
	return application.InvokeSyncWithResult(func() bool { return h.application().Clipboard.SetText(t) })
}

func (h *hostActions) Clipboard() (string, bool) {
	type res struct {
		text string
		ok   bool
	}
	r := application.InvokeSyncWithResult(func() res {
		t, ok := h.application().Clipboard.Text()
		return res{t, ok}
	})
	return r.text, r.ok
}

// ConfigPathFromEnv lets a launcher point the window at another config without a flag.
func ConfigPathFromEnv() string { return os.Getenv("DOCKDUCK_CONFIG") }
