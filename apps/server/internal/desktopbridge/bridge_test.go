package desktopbridge

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeHost struct {
	opened []string
	clip   string
	fail   bool
}

func (f *fakeHost) OpenURL(u string) error {
	f.opened = append(f.opened, u)
	return nil
}
func (f *fakeHost) SetClipboard(t string) bool { f.clip = t; return !f.fail }
func (f *fakeHost) Clipboard() (string, bool)  { return f.clip, !f.fail }

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestOpenAcceptsOnlyWebAndMailLinks(t *testing.T) {
	f := &fakeHost{}
	h := Handler(f, false)
	for _, ok := range []string{"https://example.com/a?b=1", "http://localhost:3000", "mailto:a@b.c"} {
		if rec := do(h, "POST", Prefix+"open", ok); rec.Code != http.StatusNoContent {
			t.Errorf("%s: %d", ok, rec.Code)
		}
	}
	for _, bad := range []string{"file:///etc/passwd", "javascript:alert(1)", "x-scheme://a", "/relative", "http://", ""} {
		if rec := do(h, "POST", Prefix+"open", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%q must be refused, got %d", bad, rec.Code)
		}
	}
	if len(f.opened) != 3 {
		t.Fatalf("opened %v", f.opened)
	}
}

func TestClipboardRoundTripAndFailure(t *testing.T) {
	f := &fakeHost{}
	h := Handler(f, false)
	if rec := do(h, "POST", Prefix+"clipboard", "docker compose up -d"); rec.Code != http.StatusNoContent {
		t.Fatalf("write %d", rec.Code)
	}
	if rec := do(h, "GET", Prefix+"clipboard", ""); rec.Body.String() != "docker compose up -d" {
		t.Fatalf("read %q", rec.Body.String())
	}
	f.fail = true
	if rec := do(h, "POST", Prefix+"clipboard", "x"); rec.Code != http.StatusBadGateway {
		t.Errorf("a failed write must say so, got %d", rec.Code)
	}
}

func TestClipboardWriteIsBounded(t *testing.T) {
	h := Handler(&fakeHost{}, false)
	if rec := do(h, "POST", Prefix+"clipboard", strings.Repeat("a", maxBody+1)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized write: %d", rec.Code)
	}
}

func TestLogRouteExistsOnlyInDebug(t *testing.T) {
	if rec := do(Handler(&fakeHost{}, false), "POST", Prefix+"log", "x"); rec.Code == http.StatusNoContent {
		t.Error("log route must not exist without debug")
	}
	if rec := do(Handler(&fakeHost{}, true), "POST", Prefix+"log", "x"); rec.Code != http.StatusNoContent {
		t.Errorf("debug log: %d", rec.Code)
	}
}

func TestWrapOnlyTakesItsOwnPrefix(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Next", "1") })
	h := Wrap(&fakeHost{}, false)(next)
	if rec := do(h, "GET", "/api/v1/health", ""); rec.Header().Get("X-Next") != "1" {
		t.Error("API traffic must pass through")
	}
	if rec := do(h, "GET", "/__desktopx", ""); rec.Header().Get("X-Next") != "1" {
		t.Error("a path that only starts like the prefix must pass through")
	}
	if rec := do(h, "GET", Prefix+"clipboard", ""); rec.Header().Get("X-Next") == "1" {
		t.Error("the bridge must answer its own paths")
	}
}

func TestPagesGetTheScriptAndNothingElseIsTouched(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{\"head\":\"</head>\"}"))
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html><head><title>x</title></head><body></body></html>"))
		}
	})
	h := Wrap(&fakeHost{}, false)(next)
	for _, p := range []string{"/", "/git/some/deep/route"} {
		rec := do(h, "GET", p, "")
		if !strings.Contains(rec.Body.String(), scriptTag+"</head>") {
			t.Errorf("%s: script missing: %s", p, rec.Body.String())
		}
		if rec.Header().Get("Content-Length") == "" {
			t.Errorf("%s: length must be set after editing", p)
		}
	}
	if rec := do(h, "GET", "/api/v1/x", ""); strings.Contains(rec.Body.String(), "script") {
		t.Error("JSON must not be edited")
	}
	if rec := do(h, "GET", Prefix+"script.js", ""); !strings.Contains(rec.Body.String(), "__ddDesktop") {
		t.Error("script is served")
	}
}

func TestScriptCoversTheThreeJobs(t *testing.T) {
	for _, want := range []string{"window.open", "clipboard", "a[href]", "__desktop/", "nativeWrite", "catch"} {
		if !strings.Contains(Script, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}
