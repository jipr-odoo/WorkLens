package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Conflicts with the target branch, found with git on this computer before
// anybody rebases. GitHub only says whether there are any.

// Clash is a file that both sides changed at the same place.
type Clash struct {
	Path   string   `json:"path"`
	Theirs []string `json:"theirs"` // in the target branch
	Ours   []string `json:"ours"`   // in the PR or your branch
}

const maxClashLines = 40

// clashes merges two commits in memory. No folder or branch changes, and what git
// writes for it goes to a temporary folder instead of the repository.
func clashes(dir, base, head string) ([]Clash, error) {
	objects, err := git(dir, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "worklens-merge-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	env := []string{"GIT_OBJECT_DIRECTORY=" + tmp, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + objects}
	out, err := runEnv(2*time.Minute, dir, "", env, append(append([]string{}, noHooks...), "-c", "merge.conflictStyle=merge",
		"merge-tree", "--write-tree", "--name-only", "-z", "--no-messages", base, head)...)
	l := strings.Split(strings.TrimRight(out, "\x00\n"), "\x00")
	if err == nil {
		return []Clash{}, nil
	}
	if !shaRe.MatchString(l[0]) { // with conflicts git also fails, but it names the merged tree first
		return nil, err
	}
	res := []Clash{}
	for _, p := range l[1:] {
		c := Clash{Path: p, Theirs: []string{}, Ours: []string{}}
		if text, err := gitIn(dir, "", env, "show", l[0]+":"+p); err == nil {
			c.Theirs, c.Ours = clashLines(text)
		}
		res = append(res, c)
	}
	if len(res) == 0 {
		return nil, errors.New("git found conflicts but did not name a file")
	}
	return res, nil
}

// clashLines takes both sides out of a file with conflict marks. There are none
// when one side deleted the file, or when it is not text.
func clashLines(text string) (theirs, ours []string) {
	theirs, ours = []string{}, []string{}
	side, places := 0, 0
	add := func(l *[]string, s string) {
		if len(*l) < maxClashLines {
			*l = append(*l, strings.ToValidUTF8(cut(s, 400), "?"))
		}
	}
	for _, s := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(s, "<<<<<<< ") && side == 0:
			if side, places = 1, places+1; places > 1 {
				add(&theirs, "...")
				add(&ours, "...")
			}
		case s == "=======" && side == 1:
			side = 2
		case strings.HasPrefix(s, ">>>>>>> ") && side == 2:
			side = 0
		case side == 1:
			add(&theirs, s)
		case side == 2:
			add(&ours, s)
		}
	}
	return theirs, ours
}

// checkClash looks how the PRs of a review fit on their target branch, as far as
// it is downloaded: conflicts, and how many commits they are behind.
func (a *App) checkClash(name string) {
	rev, err := a.st.review(name)
	if err != nil {
		return
	}
	_ = each(rev.repos(), func(repo string) error {
		p, dir := rev.PRs[repo], a.mainRepo(repo)
		if p.Closed {
			return nil
		}
		head := p.Head
		if p.Incoming != "" {
			head = p.Incoming
		}
		base, err := git(dir, "rev-parse", "--verify", "--quiet", baseRef(p.Base))
		if err != nil {
			return nil
		}
		at := base + " " + head
		if exists(filepath.Join(a.wt(name, repo), ".git")) {
			a.countBehind(rev, repo)
		}
		l := p.Clash
		if p.ClashAt != at {
			if l, err = clashes(dir, base, head); err != nil {
				return nil // looked at again next time
			}
		}
		return a.st.editReview(name, func(r *Review) error {
			if q := r.PRs[repo]; q != nil && q.Num == p.Num && q.Head == p.Head && q.Incoming == p.Incoming {
				q.Clash, q.ClashAt, q.Behind = l, at, p.Behind
			}
			return nil
		})
	})
	a.changed()
}
