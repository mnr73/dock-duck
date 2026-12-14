// Package desktopbridge is the small HTTP surface the desktop window needs from the host
// and the script that wires the page to it. It has no GUI dependency, so it is built and
// tested everywhere; the Wails shell (internal/desktop) only supplies the two actions.
//
// The page is the normal DockDuck UI served by the normal server. WebKitGTK does not
// open target=_blank links or allow clipboard calls without a gesture, so the injected
// script sends those two things here instead.
package desktopbridge

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
)

// Prefix is where the handler is mounted.
const Prefix = "/__desktop/"

// maxBody bounds a clipboard write (a whole terminal scrollback is far below this).
const maxBody = 4 << 20

// Host is what the shell does on the page's behalf.
type Host interface {
	OpenURL(rawURL string) error
	SetClipboard(text string) bool
	Clipboard() (string, bool)
}

// CheckURL accepts only the schemes it is safe to hand to the desktop's URL opener.
func CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "http", "https":
		if u.Host == "" {
			return nil, errors.New("url has no host")
		}
	case "mailto":
	default:
		return nil, errors.New("only http, https and mailto links are opened")
	}
	return u, nil
}

// Handler serves /__desktop/open (POST url), /__desktop/clipboard (POST text, GET) and,
// with debug on, /__desktop/log (POST text) which writes to the log.
func Handler(h Host, debug bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+Prefix+"open", func(w http.ResponseWriter, r *http.Request) {
		raw, ok := body(w, r)
		if !ok {
			return
		}
		u, err := CheckURL(raw)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := h.OpenURL(u.String()); err != nil {
			slog.Warn("desktop: open url failed", "err", err)
			http.Error(w, "could not open the link", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+Prefix+"clipboard", func(w http.ResponseWriter, r *http.Request) {
		text, ok := body(w, r)
		if !ok {
			return
		}
		if !h.SetClipboard(text) {
			http.Error(w, "clipboard unavailable", http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+Prefix+"clipboard", func(w http.ResponseWriter, r *http.Request) {
		text, ok := h.Clipboard()
		if !ok {
			http.Error(w, "clipboard unavailable", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, text)
	})
	if debug {
		mux.HandleFunc("POST "+Prefix+"log", func(w http.ResponseWriter, r *http.Request) {
			if text, ok := body(w, r); ok {
				slog.Info("desktop page", "msg", text)
				w.WriteHeader(http.StatusNoContent)
			}
		})
	}
	return mux
}

func body(w http.ResponseWriter, r *http.Request) (string, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		http.Error(w, "body too large or unreadable", http.StatusRequestEntityTooLarge)
		return "", false
	}
	return string(b), true
}

// Wrap puts the bridge in front of the API handler and adds the bridge script to the
// UI's HTML pages. Only page loads are touched; the API, WebSockets and assets pass through.
func Wrap(h Host, debug bool) func(http.Handler) http.Handler {
	bridge := Handler(h, debug)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasPrefix(r.URL.Path, Prefix):
				if r.Method == http.MethodGet && r.URL.Path == Prefix+"script.js" {
					w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
					w.Header().Set("Cache-Control", "no-store")
					_, _ = io.WriteString(w, Script)
					return
				}
				bridge.ServeHTTP(w, r)
			case isPage(r):
				serveWithScript(next, w, r)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

// isPage: a GET for something that is neither the API, a WebSocket nor a built asset.
func isPage(r *http.Request) bool {
	if r.Method != http.MethodGet || r.Header.Get("Upgrade") != "" {
		return false
	}
	p := r.URL.Path
	return !strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/ws/") && !strings.HasPrefix(p, "/assets/")
}

const scriptTag = `<script src="` + Prefix + `script.js"></script>`

// serveWithScript runs next into a buffer; an HTML answer gets the script tag before </head>.
func serveWithScript(next http.Handler, w http.ResponseWriter, r *http.Request) {
	rec := httptest.NewRecorder()
	r2 := r.Clone(r.Context())
	r2.Header.Del("Accept-Encoding") // we edit the bytes: ask for them plain
	next.ServeHTTP(rec, r2)
	res := rec.Result()
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") && res.StatusCode == http.StatusOK {
		if i := bytes.Index(body, []byte("</head>")); i >= 0 {
			body = append(body[:i:i], append([]byte(scriptTag), body[i:]...)...)
		}
	}
	for k, v := range res.Header {
		if k != "Content-Length" {
			w.Header()[k] = v
		}
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(body)
}
