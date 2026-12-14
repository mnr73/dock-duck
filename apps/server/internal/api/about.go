package api

import (
	"encoding/json"
	"net/http"
	"runtime"

	"dockduck/internal/updater"
)

// Where DockDuck lives on the web. The repository is the updater's, so a fork changes one constant.
const (
	repoURL = "https://github.com/" + updater.Repo
	docsURL = "https://mnr73.github.io/dock-duck/"
	author  = "Milad Nazari"
	license = "MIT"
)

func (i Info) mode() string {
	if i.Mode == "" {
		return "server"
	}
	return i.Mode
}

type aboutView struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Mode     string `json:"mode"`
	Author   string `json:"author"`
	License  string `json:"license"`
	Repo     string `json:"repo"`
	Releases string `json:"releases"`
	Issues   string `json:"issues"`
	Docs     string `json:"docs"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Go       string `json:"go"`
	// Listen is the address the server answers on; ConfigPath is where roots and settings live.
	Listen     string `json:"listen"`
	ConfigPath string `json:"config_path"`
	// UpdateCommand installs and updates this kind of build (web server or desktop app).
	UpdateCommand string `json:"update_command"`
	// Runtime holds what only the host knows (desktop: gtk, webkit, compositor).
	Runtime map[string]string `json:"runtime"`
}

func registerAbout(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /api/v1/about", func(w http.ResponseWriter, r *http.Request) {
		v := aboutView{
			Name: "DockDuck", Version: d.Info.Version, Mode: d.Info.mode(),
			Author: author, License: license,
			Repo: repoURL, Releases: repoURL + "/releases", Issues: repoURL + "/issues", Docs: docsURL,
			OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version(),
			Listen: d.Info.Addr, Runtime: map[string]string{}, UpdateCommand: updater.InstallCommand,
		}
		if d.Updater != nil && d.Updater.Command != "" {
			v.UpdateCommand = d.Updater.Command
		}
		if d.Store != nil {
			v.ConfigPath = d.Store.Path()
		}
		if d.Info.Runtime != nil {
			for k, val := range d.Info.Runtime() {
				v.Runtime[k] = val
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		WriteJSON(w, http.StatusOK, v)
	})
}

// Desktop is what the desktop window offers to the Settings page.
type Desktop interface {
	// Autostart reports whether the desktop session starts DockDuck at login.
	Autostart() (bool, error)
	SetAutostart(on bool) error
}

type desktopView struct {
	Autostart bool `json:"autostart"`
}

func registerDesktop(mux *http.ServeMux, d Deps) {
	if d.Desktop == nil {
		return
	}
	view := func(w http.ResponseWriter) {
		on, err := d.Desktop.Autostart()
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "autostart_failed", "could not read the start-at-login entry")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		WriteJSON(w, http.StatusOK, desktopView{Autostart: on})
	}
	mux.HandleFunc("GET /api/v1/desktop", func(w http.ResponseWriter, r *http.Request) { view(w) })
	mux.HandleFunc("PUT /api/v1/desktop", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Autostart *bool `json:"autostart"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
			WriteError(w, http.StatusBadRequest, "bad_request", "the body must be JSON")
			return
		}
		if body.Autostart != nil {
			if err := d.Desktop.SetAutostart(*body.Autostart); err != nil {
				WriteError(w, http.StatusInternalServerError, "autostart_failed", "could not change the start-at-login entry: "+err.Error())
				return
			}
		}
		view(w)
	})
}
