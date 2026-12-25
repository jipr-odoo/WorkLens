package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The repositories a review can have a PR in. Community, enterprise and upgrade
// are always there, and every review checks them out. Repositories you add in
// Settings are checked out only in reviews that have a PR in them.

type Repo struct {
	Name string `json:"name"` // folder in the Odoo folder
	Slug string `json:"slug"` // owner/name on GitHub
}

var (
	coreRepos = []Repo{{"community", "odoo/odoo"}, {"enterprise", "odoo/enterprise"}, {"upgrade", "odoo/upgrade"}}
	repoMu    sync.RWMutex
	added     []Repo
)

func repoList() []Repo {
	repoMu.RLock()
	defer repoMu.RUnlock()
	return slices.Concat(coreRepos, added)
}

func setRepos(l []Repo) {
	repoMu.Lock()
	added = slices.Clone(l)
	repoMu.Unlock()
}

func repoNames() []string {
	l := []string{}
	for _, r := range repoList() {
		l = append(l, r.Name)
	}
	return l
}

func slugOf(repo string) string {
	for _, r := range repoList() {
		if r.Name == repo {
			return r.Slug
		}
	}
	return ""
}

func isCore(repo string) bool {
	return slices.ContainsFunc(coreRepos, func(r Repo) bool { return r.Name == repo })
}

// extras are the added repositories this review has a PR in.
func (r *Review) extras() []string {
	return slices.DeleteFunc(r.repos(), isCore)
}

var (
	slugRe     = regexp.MustCompile(`^(?:https?://|git@)?(?:github\.com[/:])?([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_][\w.-]*?)(?:\.git)?(?:/.*)?$`)
	folderRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)
	odooBranch = regexp.MustCompile(`^(master|(saas-)?\d+\.\d+)$`)
	reserved   = []string{"worktrees", "base", "claude", "skills", outName}
)

// checkRepo reads what was typed in the Add repository popup.
func (a *App) checkRepo(link, folder string) (Repo, error) {
	m := slugRe.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil {
		return Repo{}, errors.New("enter a GitHub link, or a name such as odoo/documentation")
	}
	r := Repo{Name: strings.TrimSpace(folder), Slug: m[1]}
	if r.Name == "" {
		_, n, _ := strings.Cut(r.Slug, "/")
		r.Name = strings.ReplaceAll(n, ".", "-")
	}
	if !folderRe.MatchString(r.Name) || slices.Contains(reserved, strings.ToLower(r.Name)) {
		return r, errors.New("choose another folder name. Use letters, numbers, - and _")
	}
	for _, x := range repoList() {
		if strings.EqualFold(x.Slug, r.Slug) {
			return r, fmt.Errorf("%s is already in the list, as %s", r.Slug, x.Name)
		}
		if strings.EqualFold(x.Name, r.Name) {
			return r, fmt.Errorf("the folder name %s is already used by %s", r.Name, x.Slug)
		}
	}
	dir := a.mainRepo(r.Name)
	if !exists(dir) {
		return r, nil
	}
	urls, err := git(dir, "config", "--get-regexp", `^remote\..*\.url$`)
	if top, e := git(dir, "rev-parse", "--show-toplevel"); err != nil || e != nil || filepath.Base(top) != r.Name {
		return r, fmt.Errorf("%s exists, but it is not a git checkout from GitHub. Choose another folder name", a.short(dir))
	}
	_, n, _ := strings.Cut(r.Slug, "/") // a fork of it is fine too
	if !regexp.MustCompile(`(?im)[/:][\w.-]+/` + regexp.QuoteMeta(n) + `(\.git)?/?$`).MatchString(urls) {
		return r, fmt.Errorf("%s is a checkout of another repository. Choose another folder name", a.short(dir))
	}
	return r, nil
}

// addRepo adds a repository, and downloads it when you do not have it yet.
func (a *App) addRepo(r Repo, step func(string)) error {
	dir := a.mainRepo(r.Name)
	if !exists(dir) {
		step("Downloading " + r.Slug + ". A big repository takes a while")
		tmp, err := os.MkdirTemp(filepath.Dir(dir), ".worklens-clone-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		to := filepath.Join(tmp, r.Name)
		if _, err := gitFor(60*time.Minute, "", "clone", "--quiet", cloneURL(r.Slug), to); err != nil {
			return fmt.Errorf("could not download %s: %w", r.Slug, err)
		}
		if err := os.Rename(to, dir); err != nil {
			return err
		}
	}
	return a.st.edit(func(s *State) error {
		s.Settings.Repos = append(s.Settings.Repos, r)
		setRepos(s.Settings.Repos)
		return nil
	})
}

// removeRepo only takes it off the list; the folder stays.
func (a *App) removeRepo(name string) error {
	return a.st.edit(func(s *State) error {
		for _, r := range s.Reviews {
			if r.PRs[name] != nil {
				return fmt.Errorf("the review %s uses it. Remove that review first", r.Name)
			}
			if r.Dev != nil && r.Dev.Bases[name] != "" {
				return fmt.Errorf("the task %q uses it. Delete that task first", r.Dev.Title)
			}
		}
		n := len(s.Settings.Repos)
		s.Settings.Repos = slices.DeleteFunc(s.Settings.Repos, func(r Repo) bool { return r.Name == name })
		if len(s.Settings.Repos) == n {
			return errors.New("that repository cannot be removed")
		}
		setRepos(s.Settings.Repos)
		return nil
	})
}

// addonDirs are the folders with modules in a checkout of an added repository.
func addonDirs(wt string) []string {
	out := []string{}
	for _, d := range []string{wt, filepath.Join(wt, "addons")} {
		if l, _ := filepath.Glob(filepath.Join(d, "*", "__manifest__.py")); len(l) > 0 {
			out = append(out, d)
		}
	}
	return out
}
