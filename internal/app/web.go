package app

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// The web layer. Only our own window may use it.

func (a *App) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", a.port) }

func (a *App) StartURL() string { return a.origin() + "/?t=" + a.token }

func same(x, y string) bool { return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

func (a *App) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/state", a.getState)
	m.HandleFunc("GET /api/events", a.events)
	m.HandleFunc("GET /api/diff", a.getDiff)
	m.HandleFunc("GET /api/lines", a.getLines)
	m.HandleFunc("GET /api/log", a.getLog)
	m.HandleFunc("PUT /upload", a.putUpload)
	m.HandleFunc("GET /api/skill", a.getSkill)
	m.HandleFunc("GET /api/databases", func(w http.ResponseWriter, r *http.Request) { l, err := databases(); reply(w, l, err) })
	m.HandleFunc("GET /outputs/{review}/{file}", a.getOutput("outputs"))
	m.HandleFunc("GET /files/{review}/{file}", a.getOutput("files"))
	m.HandleFunc("GET /photo", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, filepath.Join(a.dir, "photo.jpg")) })
	m.HandleFunc("PUT /photo", a.putPhoto)
	m.HandleFunc("GET /ws/term", a.wsTerm)
	m.HandleFunc("POST /api/{action}", a.action)
	m.Handle("GET /", http.FileServerFS(a.files.Frontend))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) { // stops other web sites that point a name at us
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ext/") {
			a.ext(w, r)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if t := r.URL.Query().Get("t"); r.URL.Path == "/" && t != "" && same(t, a.token) {
			http.SetCookie(w, &http.Cookie{Name: "jl", Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie("jl")
		if err != nil || !same(c.Value, a.token) {
			http.Error(w, "Open WorkLens from its own window.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("Origin") != a.origin() {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		m.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	}
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	c := make(chan string, 64)
	a.mu.Lock()
	a.subs[c] = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.subs, c); a.mu.Unlock() }()
	rc := http.NewResponseController(w)
	fmt.Fprint(w, ": hello\n\n")
	_ = rc.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case s := <-c:
			fmt.Fprintf(w, "data: %s\n\n", s)
		case <-time.After(25 * time.Second):
			fmt.Fprint(w, ": still here\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}
