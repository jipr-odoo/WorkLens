package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"worklens/internal/github"
)

// What WorkLens reads from GitHub. Every request goes through internal/github.

type prInfo struct {
	Branch, Owner, Base, Title string
	Closed, Merged             bool
}

var errNoAccess = errors.New("not found, or it is private and WorkLens has no token that can read it")

// prInfo reads a PR. Public repositories work without a token too.
func (a *App) prInfo(repo string, n int) (prInfo, error) {
	if (repo == "enterprise" || repo == "upgrade") && a.ghToken() == "" {
		return prInfo{}, errNoAccess
	}
	var d struct {
		Title  string
		State  string
		Merged bool
		Head   struct {
			Ref  string
			User struct{ Login string }
		}
		Base struct{ Ref string }
	}
	if err := a.ghGet(fmt.Sprintf("repos/%s/pulls/%d", slugOf(repo), n), &d); err != nil {
		if errors.Is(err, github.ErrNotFound) && repo != "community" {
			return prInfo{}, errNoAccess
		}
		return prInfo{}, err
	}
	return prInfo{d.Head.Ref, d.Head.User.Login, d.Base.Ref, d.Title, d.State == "closed", d.Merged}, nil
}

func (a *App) ghUser() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.gh.Name
}

// ghRefresh checks the saved token. Only GitHub itself can say that a token is
// no good. When there is no answer, the token stays and ghKeep asks again.
func (a *App) ghRefresh() {
	t := a.ghToken()
	g := github.User{State: "none"}
	if t != "" {
		if w, err := github.Who(t); err == nil {
			g = w
		} else if g.Error = err.Error(); !errors.Is(err, github.ErrToken) {
			g.State = "wait"
		}
	}
	a.mu.Lock()
	if t == a.ghToken() && (g.State != "wait" || a.gh.State != "ok") { // else you changed it meanwhile, or it already works
		if g.State == "ok" {
			g.Access = a.gh.Access
		}
		a.gh = g
	}
	a.mu.Unlock()
	a.changed()
}

// ghKeep asks again until GitHub has answered: soon at first, then each minute.
func (a *App) ghKeep() {
	for wait := ghFirst; ; wait = min(2*wait, time.Minute) {
		time.Sleep(wait)
		a.mu.Lock()
		s := a.gh.State
		a.mu.Unlock()
		if s != "wait" {
			return
		}
		a.ghRefresh()
	}
}

var ghFirst = 5 * time.Second

// needGitHub tells why something that needs your sign-in cannot be done now.
func (a *App) needGitHub() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch a.gh.State {
	case "ok":
		return nil
	case "wait":
		return errors.New("GitHub cannot be reached right now. Your token is saved and WorkLens keeps trying")
	}
	return errors.New("connect GitHub in Settings first")
}

func (a *App) ghTest() {
	acc := map[string]string{}
	for _, r := range repoNames() {
		var l []struct{ Number int }
		if err := a.ghGet("repos/"+slugOf(r)+"/pulls?per_page=1", &l); err == nil {
			acc[r] = "ok"
		} else if errors.Is(err, github.ErrNotFound) {
			acc[r] = "No access"
		} else {
			acc[r] = err.Error()
		}
	}
	a.mu.Lock()
	a.gh.Access = acc
	a.mu.Unlock()
	a.changed()
}

type threadPage struct {
	Errors []struct{ Message string }
	Data   struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
					Nodes []struct {
						ID                     string
						IsResolved, IsOutdated bool
						Path                   string
						Line, OriginalLine     int
						Comments               struct {
							Nodes []struct {
								Author              struct{ Login string }
								Body, URL, DiffHunk string
							}
						}
					}
				}
			}
		}
	}
}

// threads reads the review comments on the code of a PR. head is the commit
// that the lines are compared with.
func (a *App) threads(repo string, num int, head, me string) ([]*Comment, error) {
	l := []*Comment{}
	owner, rname, _ := strings.Cut(slugOf(repo), "/")
	for cursor := any(nil); ; {
		var pg threadPage
		if err := github.Threads(a.ghToken(), owner, rname, num, cursor, &pg); err != nil {
			return nil, fmt.Errorf("%s: %w", repo, err)
		}
		if len(pg.Errors) > 0 {
			return nil, fmt.Errorf("%s: %s", repo, pg.Errors[0].Message)
		}
		for _, t := range pg.Data.Repository.PullRequest.ReviewThreads.Nodes {
			if len(t.Comments.Nodes) == 0 {
				continue
			}
			f := t.Comments.Nodes[0]
			c := &Comment{ID: t.ID, Repo: repo, Path: t.Path, Line: t.Line, By: f.Author.Login, Mine: f.Author.Login == me, Body: f.Body, URL: f.URL, Resolved: t.IsResolved, Outdated: t.IsOutdated, Replies: []Note{}}
			for _, n := range t.Comments.Nodes[1:] {
				c.Replies = append(c.Replies, Note{n.Author.Login, n.Body})
			}
			if h := strings.Split(strings.TrimRight(f.DiffHunk, "\n"), "\n"); len(h) > 1 {
				if l := h[len(h)-1]; l != "" {
					c.Was = l[1:]
				}
			}
			if t.Line == 0 {
				c.Line = t.OriginalLine
			} else if head != "" {
				for _, l := range a.around(repo, head, t.Path, t.Line) {
					if l.N == t.Line {
						c.Now = l.T
					}
				}
			}
			l = append(l, c)
		}
		next := pg.Data.Repository.PullRequest.ReviewThreads.PageInfo
		if !next.HasNextPage || next.EndCursor == "" {
			return l, nil
		}
		cursor = next.EndCursor
	}
}

// loadComments reads the review comments already on the PRs of a review.
func (a *App) loadComments(name string) error {
	if err := a.needGitHub(); err != nil {
		return err
	}
	me := a.ghUser()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	old := map[string]*Comment{}
	for _, c := range rev.Comments {
		old[c.ID] = c
	}
	all := []*Comment{}
	for _, repo := range rev.repos() {
		p := rev.PRs[repo]
		l, err := a.threads(repo, p.Num, p.Head, me)
		if err != nil {
			return err
		}
		for _, c := range l {
			switch o := old[c.ID]; {
			case c.Resolved:
				c.Status = "resolved"
			case o != nil && o.Checked == p.Head && (o.Status == "fixed" || o.Status == "left"):
				c.Status, c.Why, c.Checked = o.Status, o.Why, o.Checked
			case c.Outdated || (c.Now != c.Was && c.Now != ""):
				c.Status = "changed"
			default:
				c.Status, c.Why = "left", "This part has not changed since the comment."
			}
		}
		all = append(all, l...)
	}
	err = a.st.editReview(name, func(r *Review) error { r.setComments(all); r.Loaded = true; return nil })
	a.tellNumbers(name)
	a.changed()
	return err
}

// prOf is the newest PR of a branch, or 0.
func (a *App) prOf(repo, state, owner, branch string) (int, error) {
	var l []struct{ Number int }
	err := a.ghGet("repos/"+slugOf(repo)+"/pulls?state="+state+"&per_page=1&head="+url.QueryEscape(owner+":"+branch), &l)
	if err != nil || len(l) == 0 {
		return 0, err
	}
	return l[0].Number, nil
}

// match finds PRs with the same branch name in the other repositories.
func (a *App) match(repo string, n int) (any, error) {
	if err := a.needGitHub(); err != nil {
		return nil, err
	}
	if slugOf(repo) == "" || n <= 0 {
		return nil, errors.New("enter one PR first")
	}
	info, err := a.prInfo(repo, n)
	if err != nil {
		return nil, fmt.Errorf("%s #%d could not be read: %w", repo, n, err)
	}
	found := map[string]int{}
	for _, r := range repoNames() {
		if r == repo {
			continue
		}
		num, err := a.prOf(r, "all", info.Owner, info.Branch)
		if errors.Is(err, github.ErrNotFound) {
			continue // the token cannot read this repository
		}
		if err != nil {
			return nil, err
		}
		if num > 0 {
			found[r] = num
		}
	}
	return found, nil
}

func prLink(repo string, n int) string {
	return fmt.Sprintf("https://github.com/%s/pull/%d", slugOf(repo), n)
}

func (a *App) ghGet(path string, into any) error {
	return github.Get(a.ghToken(), path, into)
}

func (a *App) tokenFile() string { return filepath.Join(a.dir, "github-token") }

func (a *App) ghToken() string {
	b, _ := os.ReadFile(a.tokenFile())
	return strings.TrimSpace(string(b))
}

// ghConnect checks a pasted token and keeps it in a file only you can read.
// Any kind of token is fine: readOnly above never uses its write access.
func (a *App) ghConnect(t string) error {
	t = strings.TrimSpace(t)
	if !tokenRe.MatchString(t) {
		return errors.New("this does not look like a GitHub token. Copy the whole token and paste it again")
	}
	g, err := github.Who(t)
	if err != nil {
		if errors.Is(err, github.ErrToken) {
			return errors.New("GitHub does not accept this token. Copy it again, or make a new one")
		}
		return err
	}
	tmp := a.tokenFile() + ".new"
	_ = os.Remove(tmp)
	if err := os.WriteFile(tmp, []byte(t+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, a.tokenFile()); err != nil {
		return err
	}
	a.mu.Lock()
	a.gh = g
	a.mu.Unlock()
	a.changed()
	go a.ghTest()
	return nil
}

func (a *App) ghDisconnect() error {
	if err := os.Remove(a.tokenFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	a.mu.Lock()
	a.gh = github.User{State: "none"}
	a.mu.Unlock()
	a.changed()
	return nil
}

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{20,1000}$`)
