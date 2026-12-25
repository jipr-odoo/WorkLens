package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Git as reviews and tasks use it. Downloads go to private refs, so your own
// branches, remotes and checkouts are never touched.

func (a *App) mainRepo(repo string) string { return filepath.Join(a.st.settings().Root, repo) }

func (a *App) reviewDir(name string) string {
	return filepath.Join(a.st.settings().Root, "worktrees", name)
}

func (a *App) wt(name, repo string) string { return filepath.Join(a.reviewDir(name), repo) }

// Only a test build changes this, when it is compiled.
var gitHost = "git@github.com:"

func sshURL(repo string) string { return cloneURL(slugOf(repo)) }

func cloneURL(slug string) string { return gitHost + slug + ".git" }

func baseRef(b string) string { return "refs/worklens/base/" + b }

func incomingRef(n int) string { return fmt.Sprintf("refs/worklens/incoming/%d", n) }

func prRef(n int) string { return fmt.Sprintf("refs/worklens/pr/%d", n) }

// fetch downloads refs into the private refs of a repository, one download at a
// time. Your own branches, remotes and checkouts are never touched.
func (a *App) fetch(repo, url string, refs ...string) error {
	mu := a.repoLock(repo)
	mu.Lock()
	defer mu.Unlock()
	_, err := git(a.mainRepo(repo), append([]string{"fetch", "--no-tags", "--quiet", "--no-write-fetch-head", url}, refs...)...)
	return err
}

func (a *App) fetchBase(repo, b string) error {
	return a.fetch(repo, sshURL(repo), "+refs/heads/"+b+":"+baseRef(b))
}

// lsRemote asks a repository on GitHub which commits these refs are at.
func lsRemote(url string, refs []string) (map[string]string, error) {
	out, err := gitFor(time.Minute, "", append([]string{"ls-remote", url}, refs...)...)
	at := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 && shaRe.MatchString(f[0]) {
			at[f[1]] = f[0]
		}
	}
	return at, err
}

// branchOf is the branch a folder is on, or "" when it is on none.
func branchOf(wt string) string {
	b, _ := git(wt, "symbolic-ref", "--short", "--quiet", "HEAD")
	return b
}

func isAncestor(dir, old, now string) bool {
	_, err := git(dir, "merge-base", "--is-ancestor", old, now)
	return err == nil
}

func hasRef(dir, ref string) bool {
	_, err := git(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

// conflicts are the files that a stopped rebase could not merge.
func conflicts(wt string) []string {
	out, _ := git(wt, "diff", "--name-only", "--diff-filter=U", "-z")
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}

// endRebase makes sure no rebase is open, and cancels one when asked.
func endRebase(wt, repo string, abort bool) error {
	if !rebasing(wt) {
		return nil
	}
	if !abort {
		return fmt.Errorf("%s still has an unfinished rebase", repo)
	}
	if _, err := git(wt, "rebase", "--abort"); err != nil {
		return fmt.Errorf("the rebase of %s could not be cancelled: %w", repo, err)
	}
	return nil
}

func clean(wt string) (bool, error) {
	out, err := git(wt, "status", "--porcelain", "--untracked-files=no")
	return out == "", err
}

func rebasing(wt string) bool {
	for _, n := range []string{"rebase-merge", "rebase-apply"} {
		if p, err := git(wt, "rev-parse", "--path-format=absolute", "--git-path", n); err == nil && exists(p) {
			return true
		}
	}
	return false
}

// each runs f for every repository at the same time and returns the first error.
func each(repos []string, f func(string) error) error {
	errs := make([]error, len(repos))
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = safely(func() error { return f(r) }) }()
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}
