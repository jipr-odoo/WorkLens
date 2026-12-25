package app

import (
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Line struct {
	K string `json:"k"` // a added, d deleted, "" unchanged
	O int    `json:"o"`
	N int    `json:"n"`
	T string `json:"t"`
}

type Hunk struct {
	Title string `json:"title"`
	Lines []Line `json:"lines"`
}

type File struct {
	Repo  string `json:"repo"`
	Path  string `json:"path"`
	Old   string `json:"old"`
	Kind  string `json:"kind"` // "", new, deleted, renamed, binary
	Add   int    `json:"add"`
	Del   int    `json:"del"`
	Cut   bool   `json:"cut"` // too long to show at once
	Hunks []Hunk `json:"hunks"`
}

const maxFileLines = 1200

func (a *App) mergeBase(rev *Review, repo string) (string, error) {
	return git(a.mainRepo(repo), "merge-base", baseRef(rev.baseOf(repo)), rev.PRs[repo].Head)
}

// diff is the PR as GitHub shows it: from where it left its base to its head.
func (a *App) diff(rev *Review, repo, only string) ([]File, error) {
	return a.diffWith(rev, repo, only, 4)
}

func (a *App) diffWith(rev *Review, repo, only string, around int) ([]File, error) {
	mb, err := a.mergeBase(rev, repo)
	if err != nil {
		return nil, err
	}
	args := []string{"-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M", "-U" + strconv.Itoa(around), mb, rev.PRs[repo].Head}
	if only != "" {
		args = append(args, "--", ":(literal)"+only)
	}
	out, err := git(a.mainRepo(repo), args...)
	if err != nil {
		return nil, err
	}
	limit := maxFileLines
	if only != "" {
		limit = 1 << 30
	}
	return parseDiff(repo, out, limit), nil
}

var hunkRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?(.*)$`)

func parseDiff(repo, text string, limit int) []File {
	files := []File{}
	var f *File
	var o, n, oLeft, nLeft, shown int
	num := func(s string, d int) int {
		if s == "" {
			return d
		}
		v, _ := strconv.Atoi(s)
		return v
	}
	unq := func(s string) string {
		s = strings.TrimSuffix(s, "\t")
		if strings.HasPrefix(s, `"`) {
			if u, err := strconv.Unquote(s); err == nil {
				return u
			}
		}
		return s
	}
	for _, l := range strings.Split(text, "\n") {
		if oLeft > 0 || nLeft > 0 { // inside a hunk, whatever the text looks like
			k, t := "", ""
			if l != "" {
				t = l[1:]
				switch l[0] {
				case '+':
					k = "a"
				case '-':
					k = "d"
				case '\\':
					continue
				}
			}
			ln := Line{K: k, T: strings.TrimSuffix(t, "\r")}
			if k != "a" {
				ln.O = o
				o++
				oLeft--
			}
			if k != "d" {
				ln.N = n
				n++
				nLeft--
			}
			switch k {
			case "a":
				f.Add++
			case "d":
				f.Del++
			}
			if shown++; shown > limit {
				f.Cut = true
				continue
			}
			h := &f.Hunks[len(f.Hunks)-1]
			h.Lines = append(h.Lines, ln)
			continue
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			files = append(files, File{Repo: repo, Hunks: []Hunk{}})
			f = &files[len(files)-1]
			shown = 0
			// used only when there is no ---/+++ pair (mode change, binary, pure rename)
			if i := strings.LastIndex(l, " b/"); i > 0 {
				f.Path = l[i+3:]
			}
		case f == nil:
		case strings.HasPrefix(l, "new file"):
			f.Kind = "new"
		case strings.HasPrefix(l, "deleted file"):
			f.Kind = "deleted"
		case strings.HasPrefix(l, "rename from "):
			f.Kind, f.Old = "renamed", unq(l[12:])
		case strings.HasPrefix(l, "rename to "):
			f.Path = unq(l[10:])
		case strings.HasPrefix(l, "Binary files "):
			f.Kind = "binary"
		case strings.HasPrefix(l, "--- "):
			if p := unq(l[4:]); p != "/dev/null" {
				f.Path = strings.TrimPrefix(p, "a/")
			}
		case strings.HasPrefix(l, "+++ "):
			if p := unq(l[4:]); p != "/dev/null" {
				f.Path = strings.TrimPrefix(p, "b/")
			}
		default:
			if m := hunkRe.FindStringSubmatch(l); m != nil {
				o, oLeft, n, nLeft = num(m[1], 0), num(m[2], 1), num(m[3], 0), num(m[4], 1)
				f.Hunks = append(f.Hunks, Hunk{Title: strings.TrimSpace(m[5]), Lines: []Line{}})
			}
		}
	}
	return files
}

// around returns the lines of a file at a commit near the given line.
func (a *App) around(repo, commit, file string, line int) []Line {
	out, err := git(a.mainRepo(repo), "show", commit+":"+file)
	if err != nil || line < 1 {
		return []Line{}
	}
	all := strings.Split(out, "\n")
	res := []Line{}
	for i := max(1, line-3); i <= min(len(all), line+2); i++ {
		k := ""
		if i == line {
			k = "d"
		}
		res = append(res, Line{K: k, N: i, T: all[i-1]})
	}
	return res
}

// changedModules names the addons the PR touches, for the server's install list.
func (a *App) changedModules(rev *Review) []string {
	set := map[string]bool{}
	for _, repo := range rev.repos() {
		if repo == "upgrade" {
			continue
		}
		mb, err := a.mergeBase(rev, repo)
		if err != nil {
			continue
		}
		out, _ := git(a.mainRepo(repo), "diff", "--name-only", mb, rev.PRs[repo].Head)
		for _, p := range strings.Split(out, "\n") {
			parts := strings.Split(p, "/")
			dir := ""
			switch {
			case repo == "enterprise" && len(parts) > 1:
				dir = parts[0]
			case len(parts) > 2 && parts[0] == "addons":
				dir = path.Join(parts[0], parts[1])
			case !isCore(repo) && len(parts) > 1:
				dir = parts[0]
			}
			if dir != "" && exists(filepath.Join(a.wt(rev.Name, repo), dir, "__manifest__.py")) {
				set[path.Base(dir)] = true
			}
		}
	}
	out := []string{}
	for m := range set {
		out = append(out, m)
	}
	sort.Strings(out)
	if len(out) > 15 {
		out = out[:15]
	}
	return out
}
