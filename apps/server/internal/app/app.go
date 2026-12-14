// Package app is the DockDuck server (API + embedded web UI) as a library, so the
// command-line binary and the desktop shell run exactly the same thing.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"

	"dockduck/internal/api"
	"dockduck/internal/auth"
	"dockduck/internal/config"
	"dockduck/internal/contexts"
	"dockduck/internal/dockercli"
	"dockduck/internal/events"
	"dockduck/internal/gitrepo"
	"dockduck/internal/jobs"
	"dockduck/internal/packages"
	"dockduck/internal/ports"
	"dockduck/internal/projects"
	"dockduck/internal/registries"
	"dockduck/internal/terminal"
	"dockduck/internal/updater"
	"dockduck/internal/webui"
)

// Options configures Run.
type Options struct {
	// Addr is the listen address. Ignored when Listener is set.
	Addr string
	// Listener is an already-open listener (the desktop shell picks its port first).
	Listener net.Listener
	// ConfigPath is the config file; empty = <user config dir>/dockduck/config.json.
	ConfigPath string
	Version    string
	// Wrap lets the caller put a handler in front of the API (the desktop shell's bridge).
	Wrap func(http.Handler) http.Handler
	// UpdaterOff, when set, keeps update CHECKS but refuses to install, with this reason
	// (the desktop app is updated by running the installer, not by replacing its own file).
	UpdaterOff string
	// UpdaterCommand is what the UI shows as "run this to update" (default: the server's installer line).
	UpdaterCommand string
	// Mode is "server" (default) or "desktop".
	Mode string
	// Desktop serves the desktop-only settings (start at login); nil = none.
	Desktop api.Desktop
	// Runtime adds host facts to the About page.
	Runtime func() map[string]string
}

// Run serves DockDuck until ctx ends or an in-app update asks for a restart.
func Run(ctx context.Context, o Options) error {
	addr, cfgPath, version := o.Addr, o.ConfigPath, o.Version
	if o.Listener != nil {
		addr = o.Listener.Addr().String()
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid --addr: %w", err)
	}
	// reachable from the network = root on this machine for whoever logs in: never without a password
	networked := !IsLoopbackHost(host)

	if cfgPath == "" {
		if cfgPath, err = config.DefaultPath(); err != nil {
			return err
		}
	}
	store, err := config.Open(cfgPath)
	if err != nil {
		return fmt.Errorf("config %s: %w", cfgPath, err)
	}
	if networked && store.Get().Auth.PasswordHash == "" {
		return fmt.Errorf("refusing to listen on %s without a password: run `dockduck passwd` first (the Docker socket is root-equivalent)", addr)
	}
	authSvc := auth.NewService(store, networked)
	docker := dockercli.New()
	home, _ := os.UserHomeDir()

	terminals := terminal.NewManager(terminal.SpawnPTY)
	restart := make(chan struct{}, 1)
	// scripts run with the PATH of the user's own terminal; asked once, in the background,
	// and only when the feature is on (it runs the user's shell start-up files)
	userPath := &packages.UserPath{Base: os.Getenv("PATH")}
	pkgs := &packages.Service{Store: store, Path: userPath}
	if store.Get().Settings.PackagesEnabled {
		userPath.Warm()
	}

	handler := api.New(api.Deps{
		Info:     api.Info{Version: version, Home: home, Mode: o.Mode, Addr: addr, Runtime: o.Runtime},
		UI:       webui.Handler(),
		Store:    store,
		Contexts: &contexts.Service{Docker: docker, Store: store},
		Projects: &projects.Service{Docker: docker, Store: store},
		Jobs:     jobs.New(docker),
		Events:   events.New(docker),
		Ports:    &ports.Service{Docker: docker},
		Packages: pkgs,
		Git: &gitrepo.Service{Store: store, Path: func(ctx context.Context) string {
			// hooks (husky, lint-staged) need the same node/php as the user's terminal
			p, _ := userPath.Get(ctx)
			return p
		}},
		Streamer:   docker,
		Stdin:      docker,
		Runner:     docker,
		Terminals:  terminals,
		Auth:       authSvc,
		Registries: &registries.Service{Docker: docker},
		Updater:    &updater.Updater{Version: version, Disabled: o.UpdaterOff, Command: o.UpdaterCommand},
		Desktop:    o.Desktop,
		Restart: func() {
			select {
			case restart <- struct{}{}:
			default:
			}
		},
	})
	if o.Wrap != nil {
		handler = o.Wrap(handler)
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 1)
	go func() {
		switch {
		case store.Get().Auth.PasswordHash != "":
			slog.Info("login is required")
		case networked:
			// unreachable: refused above
		default:
			slog.Warn("no password is set: anyone on this machine can use DockDuck. Set one in the UI or with `dockduck passwd`")
		}
		slog.Info("listening", "addr", "http://"+addr, "version", version)
		if o.Listener != nil {
			errc <- srv.Serve(o.Listener)
			return
		}
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-restart:
		terminals.Shutdown()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return reexec()
	case <-ctx.Done():
		terminals.Shutdown() // kill shells and what they left running in containers
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// reexec starts the freshly installed binary in place of this process. Under a
// service manager (systemd sets INVOCATION_ID) it just exits: the manager's
// Restart= brings the new binary up, and exec-ing behind its back would confuse it.
func reexec() error {
	if updater.Managed() {
		slog.Info("update installed; exiting so the service manager starts the new version")
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("update installed, restart manually: %w", err)
	}
	slog.Info("update installed; restarting", "exe", exe)
	// the old file was replaced by rename; the path now points at the new binary
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		return fmt.Errorf("update installed but restart failed, start dockduck again: %w", err)
	}
	return nil
}

// IsLoopbackHost: localhost or a loopback IP literal. An empty host (":9473") and
// 0.0.0.0 listen on every interface, so they are NOT loopback.
func IsLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
