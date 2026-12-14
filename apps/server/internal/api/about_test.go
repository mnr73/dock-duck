package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"dockduck/internal/updater"
)

type fakeDesktop struct {
	on  bool
	err error
}

func (f *fakeDesktop) Autostart() (bool, error) { return f.on, f.err }
func (f *fakeDesktop) SetAutostart(on bool) error {
	if f.err != nil {
		return f.err
	}
	f.on = on
	return nil
}

func callJSON(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localReq(method, path, strings.NewReader(body)))
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec.Code, m
}

func TestAboutAndHealthSayWhichBuildThisIs(t *testing.T) {
	h := New(Deps{UI: http.NotFoundHandler(), Info: Info{Version: "v1.2.3", Addr: "127.0.0.1:9473"}})
	code, m := callJSON(t, h, "GET", "/api/v1/about", "")
	if code != 200 || m["version"] != "v1.2.3" || m["mode"] != "server" || m["listen"] != "127.0.0.1:9473" {
		t.Fatalf("%d %v", code, m)
	}
	if m["repo"] != "https://github.com/"+updater.Repo || !strings.HasSuffix(m["releases"].(string), "/releases") || m["license"] != "MIT" {
		t.Errorf("links: %v", m)
	}
	if _, ok := m["runtime"].(map[string]any); !ok {
		t.Errorf("runtime must be an object, never null: %v", m["runtime"])
	}
	if _, m := callJSON(t, h, "GET", "/api/v1/health", ""); m["mode"] != "server" {
		t.Errorf("health mode: %v", m["mode"])
	}

	if m["update_command"] != updater.InstallCommand {
		t.Errorf("server update command: %v", m["update_command"])
	}

	h = New(Deps{UI: http.NotFoundHandler(), Updater: &updater.Updater{Command: updater.DesktopInstallCommand}, Info: Info{Version: "v1", Mode: "desktop", Runtime: func() map[string]string { return map[string]string{"webkit": "2.52.6"} }}})
	_, m = callJSON(t, h, "GET", "/api/v1/about", "")
	if m["update_command"] != updater.DesktopInstallCommand || !strings.HasSuffix(m["update_command"].(string), "--desktop") {
		t.Errorf("desktop update command: %v", m["update_command"])
	}
	if m["mode"] != "desktop" || m["runtime"].(map[string]any)["webkit"] != "2.52.6" {
		t.Errorf("desktop: %v", m)
	}
}

func TestDesktopSettingsExistOnlyInTheDesktopApp(t *testing.T) {
	if code, _ := callJSON(t, New(Deps{UI: http.NotFoundHandler()}), "GET", "/api/v1/desktop", ""); code != http.StatusNotFound {
		t.Fatalf("the server build has no /desktop: %d", code)
	}
	f := &fakeDesktop{}
	h := New(Deps{UI: http.NotFoundHandler(), Desktop: f})
	if code, m := callJSON(t, h, "GET", "/api/v1/desktop", ""); code != 200 || m["autostart"] != false {
		t.Fatalf("off by default: %d %v", code, m)
	}
	if code, m := callJSON(t, h, "PUT", "/api/v1/desktop", `{"autostart":true}`); code != 200 || m["autostart"] != true || !f.on {
		t.Fatalf("turn on: %d %v", code, m)
	}
	if _, m := callJSON(t, h, "PUT", "/api/v1/desktop", `{}`); m["autostart"] != true {
		t.Errorf("an empty body changes nothing: %v", m)
	}
	if _, m := callJSON(t, h, "PUT", "/api/v1/desktop", `{"autostart":false}`); m["autostart"] != false || f.on {
		t.Errorf("turn off: %v", m)
	}
	if code, _ := callJSON(t, h, "PUT", "/api/v1/desktop", `nope`); code != http.StatusBadRequest {
		t.Errorf("bad body: %d", code)
	}
	f.err = errors.New("read-only home")
	if code, m := callJSON(t, h, "PUT", "/api/v1/desktop", `{"autostart":true}`); code != 500 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "read-only home") {
		t.Errorf("a failure must say why: %d %v", code, m)
	}
}

func TestUpdateStatusCarriesTheCommandToRun(t *testing.T) {
	gh := fakeGitHub(t, "v0.2.0", []byte("NEW"))
	h, _ := updateEnv(t, gh, "v0.1.0", new(atomic.Int32))
	_, m := callJSON(t, h, "GET", "/api/v1/update", "")
	if m["command"] != updater.InstallCommand {
		t.Errorf("server command: %v", m["command"])
	}
}
