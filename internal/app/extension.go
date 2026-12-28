package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The Chrome extension: its files, and the comments that wait for it.

// extVersion is the version of the extension that belongs to this app.
func (a *App) extVersion() string {
	var m struct{ Version string }
	b, _ := fs.ReadFile(a.files.Extension, "manifest.json")
	_ = json.Unmarshal(b, &m)
	return m.Version
}

func (a *App) writeExtension() error {
	dst := filepath.Join(a.dir, "chrome-extension")
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	es, err := fs.ReadDir(a.files.Extension, ".")
	if err != nil {
		return err
	}
	for _, e := range es {
		b, err := fs.ReadFile(a.files.Extension, e.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, e.Name()), b, 0o600); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dst, "config.js"), []byte(fmt.Sprintf("self.WORKLENS = {port: %d, key: %q};\n", Port, a.st.s.ExtToken)), 0o600)
}

// ext hands the waiting comment to the extension, once.
func (a *App) ext(w http.ResponseWriter, r *http.Request) {
	a.st.mu.Lock()
	key := a.st.s.ExtToken
	a.st.mu.Unlock()
	if r.URL.Path == "/ext/show" && same(r.Header.Get("X-WorkLens"), key) {
		a.Show()
		fmt.Fprint(w, "worklens")
		return
	}
	if (r.URL.Path != "/ext/fill" && r.URL.Path != "/ext/hello") || !same(r.Header.Get("X-WorkLens"), key) {
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	a.mu.Lock()
	first := !a.extSeen
	a.extSeen = true
	a.mu.Unlock()
	if first {
		a.changed()
	}
	have := r.URL.Query().Get("v")
	if r.URL.Path == "/ext/hello" {
		reply(w, map[string]string{"version": a.extVersion()}, nil)
		return
	}
	if have != a.extVersion() { // an older one does not understand what we send
		if a.takeFill(r.URL.Query().Get("url")) != nil {
			a.send("oldext", "")
		}
		reply(w, map[string]any{"fill": nil}, nil)
		return
	}
	reply(w, map[string]any{"fill": a.takeFill(r.URL.Query().Get("url"))}, nil)
}

// Fill is what the Chrome extension should type on one PR page. The extension
// never posts anything; you submit each comment on GitHub.
type Fill struct {
	URL   string     `json:"url"`
	Items []FillItem `json:"items"`
	at    time.Time
}

type FillItem struct {
	Anchor  string `json:"anchor"`
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Start   int    `json:"start"`
	Hash    string `json:"hash"`
	Comment string `json:"comment"`
	Reply   string `json:"reply,omitempty"` // the comment on the page to reply to, instead of a line
}

func fillItem(f *Finding) FillItem {
	h := sha256.Sum256([]byte(f.Path))
	it := FillItem{Anchor: "diff-" + hex.EncodeToString(h[:]), Path: f.Path, Line: f.Line, Comment: f.Comment}
	it.Hash = fmt.Sprintf("%sR%d", it.Anchor, f.Line)
	if f.StartLine > 0 && f.StartLine < f.Line {
		it.Start = f.StartLine
		it.Hash = fmt.Sprintf("%sR%d-R%d", it.Anchor, f.StartLine, f.Line)
	}
	return it
}

// openFill opens each PR once and leaves its comments ready for the extension.
func (a *App) openFill(rev *Review, ids []string) (int, error) {
	total := 0
	for _, repo := range rev.repos() {
		job := &Fill{URL: prLink(repo, rev.PRs[repo].Num) + "/files", at: time.Now()}
		for _, f := range rev.Findings {
			if f.Repo == repo && slices.Contains(ids, f.ID) {
				job.Items = append(job.Items, fillItem(f))
			}
		}
		if len(job.Items) == 0 {
			continue
		}
		// from top to bottom, as you will read them
		slices.SortStableFunc(job.Items, func(x, y FillItem) int {
			if c := strings.Compare(x.Path, y.Path); c != 0 {
				return c
			}
			return x.Line - y.Line
		})
		total += len(job.Items)
		if err := a.openJob(job, job.URL+"#"+job.Items[0].Hash, len(ids) == 1); err != nil {
			return 0, err
		}
	}
	if total == 0 {
		return 0, errors.New("choose at least one finding")
	}
	return total, nil
}

// openJob opens a page in Chrome and leaves the text for it ready for the
// extension. It tells you when the extension did not take it.
func (a *App) openJob(job *Fill, page string, one bool) error {
	a.mu.Lock()
	a.fills[job.URL] = job
	a.mu.Unlock()
	if err := openChrome(page); err != nil {
		return err
	}
	time.AfterFunc(12*time.Second, func() {
		a.mu.Lock()
		waiting := a.fills[job.URL] == job
		a.mu.Unlock()
		if waiting {
			a.send("noext", map[bool]string{true: "one"}[one])
		}
	})
	return nil
}

// fits tells whether a page is the one for this text. A reply belongs on the
// PR's first page, where its comment is, and other comments on its changed files.
func (f *Fill) fits(page string) bool {
	if f.Items[0].Reply != "" {
		at, _, _ := strings.Cut(page, "#")
		return strings.TrimSuffix(at, "/") == f.URL
	}
	return strings.HasPrefix(page, strings.TrimSuffix(f.URL, "files"))
}

// takeFill hands the waiting comments for a PR page to the extension, once.
func (a *App) takeFill(page string) *Fill {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, f := range a.fills {
		if time.Since(f.at) > 10*time.Minute {
			delete(a.fills, k)
		} else if f.fits(page) {
			delete(a.fills, k)
			return f
		}
	}
	return nil
}

// notFillable says why a finding has no place on the PR page, or "" when it is fine.
// GitHub shows only the changed lines with three lines around them, so there is
// no place for a comment on other lines.
func notFillable(f *Finding, files []File) string {
	if strings.TrimSpace(f.Comment) == "" {
		return "the comment is empty"
	}
	for _, file := range files {
		if file.Path != f.Path {
			continue
		}
		for _, h := range file.Hunks {
			has := func(n int) bool {
				return slices.ContainsFunc(h.Lines, func(l Line) bool { return l.K != "d" && l.N == n })
			}
			if !has(f.Line) {
				continue
			}
			if f.StartLine > 0 && f.StartLine < f.Line && !has(f.StartLine) {
				return fmt.Sprintf("line %d is not in the same part of the PR's diff as line %d", f.StartLine, f.Line)
			}
			return ""
		}
		return fmt.Sprintf("line %d is not part of the PR's diff", f.Line)
	}
	return "the file is not changed in the PR"
}

// fillCheck returns the open findings that cannot be filled in, with the reason.
func (a *App) fillCheck(rev *Review) (map[string]string, error) {
	bad, diffs := map[string]string{}, map[string][]File{}
	for _, f := range rev.Findings {
		if f.Status != "open" {
			continue
		}
		if rev.PRs[f.Repo] == nil {
			bad[f.ID] = "there is no PR for " + f.Repo
			continue
		}
		key := f.Repo + "/" + f.Path
		if _, ok := diffs[key]; !ok {
			d, err := a.diffWith(rev, f.Repo, f.Path, 3)
			if err != nil {
				return nil, err
			}
			diffs[key] = d
		}
		if why := notFillable(f, diffs[key]); why != "" {
			bad[f.ID] = why
		}
	}
	return bad, nil
}
