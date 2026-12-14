// Package api wires HTTP routes.
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"dockduck/internal/auth"
	"dockduck/internal/config"
	"dockduck/internal/contexts"
	"dockduck/internal/dockercli"
	"dockduck/internal/events"
	"dockduck/internal/files"
	"dockduck/internal/gitrepo"
	"dockduck/internal/jobs"
	"dockduck/internal/packages"
	"dockduck/internal/ports"
	"dockduck/internal/projects"
	"dockduck/internal/registries"
	"dockduck/internal/terminal"
	"dockduck/internal/updater"
)

// Info is static build/runtime metadata exposed by /api/v1/health and /api/v1/about.
type Info struct {
	Version string
	Home    string // user's home dir, lets the UI shorten paths to ~/…
	// Mode is "server" (the dockduck binary, a browser is the window) or "desktop" (its own window).
	Mode string
	Addr string // where the server listens
	// Runtime adds facts only the host knows (the desktop window's GTK and WebKit versions).
	Runtime func() map[string]string
}

// Deps are the services the API exposes. Nil services leave their routes unregistered.
type Deps struct {
	Info       Info
	UI         http.Handler
	Store      *config.Store
	Contexts   *contexts.Service
	Projects   *projects.Service
	Jobs       *jobs.Manager
	Events     *events.Hub
	Ports      *ports.Service
	Streamer   dockercli.Streamer  // long-running docker commands (logs)
	Stdin      files.StdinRunner   // compose validation of unsaved content
	Runner     dockercli.Runner    // one-shot docker commands (terminal cleanup)
	Terminals  *terminal.Manager   // interactive exec sessions
	DockerBin  string              // docker binary for exec sessions (default "docker")
	Auth       *auth.Service       // nil = no login at all (tests, embedding)
	Registries *registries.Service // docker login/logout and the signed-in list
	Updater    *updater.Updater    // GitHub release check and in-place update; nil = off
	Packages   *packages.Service   // repositories and their scripts; nil = no /packages routes
	Git        *gitrepo.Service    // git repositories under the roots; nil = no /git routes
	Restart    func()              // asks the process to restart after an update
	Desktop    Desktop             // settings of the desktop window (start at login); nil = not the desktop app
	// SystemTerminal overrides native-terminal detection (tests).
	SystemTerminal func() *terminal.SystemTerminal
}

// New returns the root handler: /api/v1/* is the API, everything else goes to UI.
func New(d Deps) http.Handler {
	info, ui := d.Info, d.UI
	mux := http.NewServeMux()
	registerDocker(mux, d)
	if d.Auth != nil {
		registerAuth(mux, d.Auth)
	}
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "version": info.Version, "home": info.Home, "mode": info.mode()})
	})
	registerAbout(mux, d)
	registerDesktop(mux, d)
	// Unknown API/WebSocket paths must be a real 404, never the SPA's index.html:
	// a WebSocket handshake answered with HTML just hangs in "connecting" (this is
	// what an outdated dev backend looked like to the log viewer).
	notFound := func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "unknown API endpoint")
	}
	mux.HandleFunc("/api/", notFound)
	mux.HandleFunc("/ws/", notFound)
	mux.Handle("/", ui)
	var h http.Handler = mux
	if d.Auth != nil {
		h = requireAuth(d.Auth, h)
	}
	var passwordSet func() bool
	if d.Auth != nil {
		passwordSet = d.Auth.Configured
	}
	return logRequests(guardBrowser(passwordSet, h))
}

// WriteJSON writes v as JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the standard error envelope.
func WriteError(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Debug("request", "method", r.Method, "path", r.URL.Path, "dur", time.Since(start))
	})
}
