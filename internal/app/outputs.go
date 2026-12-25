package app

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Files that skills make for a review, and the background picture.

// outputs is the folder for what skills make besides findings: pictures,
// videos, notes. It was called screenshots before.
func (a *App) outputs(name string) string {
	dir := filepath.Join(a.outDir(name), "outputs")
	if old := filepath.Join(a.outDir(name), "screenshots"); !exists(dir) && exists(old) {
		_ = os.Rename(old, dir)
	}
	return dir
}

// outTypes are the files the app shows itself. Others open from the folder. It
// has no web pages or SVG, because those could run a program inside the app.
var outTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",

	".mp4": "video/mp4", ".webm": "video/webm", ".txt": "text/plain; charset=utf-8", ".md": "text/plain; charset=utf-8", ".log": "text/plain; charset=utf-8",
	".csv": "text/plain; charset=utf-8", ".json": "text/plain; charset=utf-8"}

func outType(file string) string { return outTypes[strings.ToLower(filepath.Ext(file))] }

type OutFile struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // image, video, text, or "" when the app cannot show it
}

func (a *App) outFiles(name string) []OutFile {
	out := []OutFile{}
	_ = a.outputs(name)
	r, err := os.OpenRoot(a.outDir(name))
	if err != nil {
		return out
	}
	defer r.Close()
	d, err := r.Open("outputs")
	if err != nil {
		return out
	}
	defer d.Close()
	es, _ := d.ReadDir(500)
	for _, e := range es {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			kind, _, _ := strings.Cut(outType(e.Name()), "/")
			out = append(out, OutFile{e.Name(), kind})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (a *App) getOutput(sub string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { a.serveOutput(sub, w, r) }
}

func (a *App) serveOutput(sub string, w http.ResponseWriter, r *http.Request) {
	name, file := r.PathValue("review"), r.PathValue("file")
	if _, err := a.st.review(name); err != nil || outType(file) == "" {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(a.outDir(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, err := root.Open(filepath.Join(sub, filepath.Base(file)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", outType(file))
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (a *App) putPhoto(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 12<<20))
	if err == nil && http.DetectContentType(b) != "image/jpeg" {
		err = errors.New("that is not a usable picture")
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(a.dir, "photo.jpg"), b, 0o600)
	}
	if err == nil {
		err = a.st.edit(func(s *State) error { s.Settings.HasPhoto, s.Settings.Bg = true, "photo"; return nil })
	}
	reply(w, "ok", err)
}
