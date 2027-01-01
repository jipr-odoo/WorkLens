package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"worklens/internal/github"
)

// A review: its worktrees, new code, rebase and removal.

var prURL = regexp.MustCompile(`^(?:https?://)?github\.com/([\w.-]+/[\w.-]+)/pull/(\d+)`)

func parsePR(repo, in string) (int, error) {
	in = strings.TrimSpace(in)
	if in == "" {
		return 0, nil
	}
	if m := prURL.FindStringSubmatch(in); m != nil {
		if !strings.EqualFold(m[1], slugOf(repo)) {
			for _, r := range repoList() {
				if strings.EqualFold(m[1], r.Slug) {
					return 0, fmt.Errorf("that link is a %s PR, but it is in the %s field", r.Name, repo)
				}
			}
			return 0, fmt.Errorf("the %s PR must be from github.com/%s. You can add other repositories in Settings", repo, slugOf(repo))
		}
		return strconv.Atoi(m[2])
	}
	n, err := strconv.Atoi(strings.TrimPrefix(in, "#"))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%q is not a PR link or number", in)
	}
	return n, nil
}

type NewReview struct {
	PRs    map[string]string `json:"prs"`
	Name   string            `json:"name"`
	Base   string            `json:"base"` // empty: take it from the PR
	Runbot string            `json:"runbot"`
	Skills []string          `json:"skills"`
}

// readPR fills in the branch, title and base of a PR. base is used when GitHub
// does not tell the real one.
func (a *App) readPR(repo string, p *PR, base string) error {
	why := ""
	if info, err := a.prInfo(repo, p.Num); err == nil {
		p.Branch, p.Base, p.Title = info.Branch, info.Base, info.Title
		p.setState(info)
	} else if errors.Is(err, github.ErrNotFound) {
		return fmt.Errorf("%s #%d was not found on GitHub", repo, p.Num)
	} else {
		why = " (" + err.Error() + ")"
	}
	if p.Branch == "" {
		p.Branch = fmt.Sprintf("pr-%d", p.Num)
	}
	if p.Base == "" || !branchRe.MatchString(p.Base) {
		p.Base = base
		if repo == "upgrade" {
			p.Base = "master"
		}
	}
	if p.Base == "" {
		return fmt.Errorf("could not read the base branch of %s #%d%s. Connect GitHub in Settings, or choose the target branch yourself", repo, p.Num, why)
	}
	return nil
}

func (a *App) create(in NewReview, step func(string)) (name string, err error) {
	rev := &Review{Skills: in.Skills, Runbot: in.Runbot, DBSource: "demo", Created: time.Now()}
	rev.fill()
	for _, repo := range repoNames() {
		n, err := parsePR(repo, in.PRs[repo])
		if err != nil {
			return "", err
		}
		if n > 0 {
			rev.PRs[repo] = &PR{Num: n}
		}
	}
	if len(rev.PRs) == 0 {
		return "", errors.New("enter at least one PR link or number")
	}
	if in.Base != "" && !branchRe.MatchString(in.Base) {
		return "", errors.New("the target branch is not a valid branch name")
	}
	step("Reading the PRs from GitHub")
	for repo, p := range rev.PRs {
		if err := a.readPR(repo, p, in.Base); err != nil {
			return "", err
		}
	}
	for _, repo := range []string{"community", "enterprise"} {
		if p := rev.PRs[repo]; p != nil && rev.Base == "" {
			rev.Base = p.Base
		}
	}
	for _, repo := range rev.extras() { // the same Odoo version, when the branch is one
		if b := rev.PRs[repo].Base; rev.Base == "" && odooBranch.MatchString(b) {
			rev.Base = b
		}
	}
	if rev.Base == "" {
		if rev.Base = in.Base; rev.Base == "" || len(rev.extras()) == len(rev.PRs) && !odooBranch.MatchString(rev.Base) {
			rev.Base = "master"
		}
	}
	rev.Name = slugify(in.Name)
	if rev.Name == "" {
		rev.Name = slugify(rev.PRs[rev.repos()[0]].Branch)
	}
	if !nameRe.MatchString(rev.Name) {
		return "", errors.New("the worktree name may only use letters, numbers, dots, dashes and underscores")
	}
	if _, err := a.st.review(rev.Name); err == nil || exists(a.reviewDir(rev.Name)) {
		return "", fmt.Errorf("a worktree named %s already exists; choose another name", rev.Name)
	}
	unlock := a.lock(rev.Name)
	defer unlock()

	step("Downloading the PR code")
	if err := each(repoNames(), func(repo string) error { return a.fetchRefs(rev, repo) }); err != nil {
		return "", err
	}
	step("Creating the worktrees")
	defer func() {
		if err != nil { // only undo what this call made
			for _, repo := range repoNames() {
				_, _ = git(a.mainRepo(repo), "worktree", "remove", "--force", a.wt(rev.Name, repo))
				_, _ = git(a.mainRepo(repo), "branch", "-D", "worklens/"+rev.Name)
			}
			_ = os.Remove(a.reviewDir(rev.Name))
		}
	}()
	if err := os.MkdirAll(a.reviewDir(rev.Name), 0o755); err != nil {
		return "", err
	}
	err = each(repoNames(), func(repo string) error {
		if !isCore(repo) && rev.PRs[repo] == nil {
			return nil
		}
		if !exists(a.mainRepo(repo)) {
			if rev.PRs[repo] == nil {
				return nil
			}
			return fmt.Errorf("there is no %s checkout in %s", repo, a.st.settings().Root)
		}
		args := []string{"worktree", "add", "--quiet"}
		if p := rev.PRs[repo]; p != nil {
			args = append(args, "-b", "worklens/"+rev.Name, a.wt(rev.Name, repo), p.Head)
		} else {
			args = append(args, "--detach", a.wt(rev.Name, repo), baseRef(rev.baseOf(repo)))
		}
		if _, err := git(a.mainRepo(repo), args...); err != nil {
			return fmt.Errorf("%s: %w", repo, err)
		}
		if p := rev.PRs[repo]; p != nil {
			p.Local = p.Head
			a.countBehind(rev, repo)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	rev.Modules = strings.Join(a.changedModules(rev), ",")
	rev.DB = "review_" + notDBRe.ReplaceAllString(strings.ToLower(rev.Name), "_")
	if len(rev.DB) > 60 {
		rev.DB = rev.DB[:60]
	}
	rev.Port = a.freePort()
	err = a.st.edit(func(s *State) error { s.Reviews = append([]*Review{rev}, s.Reviews...); return nil })
	if err == nil {
		a.checkClash(rev.Name)
	}
	return rev.Name, err
}

// addPR adds the PR of one more repository to an existing review.
func (a *App) addPR(name, repo string, num int, step func(string)) error {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	if p := rev.PRs[repo]; p != nil {
		return fmt.Errorf("this review already has %s #%d", repo, p.Num)
	}
	if a.openTerm(name) != nil {
		return errors.New("Claude is still open for this review. Stop it first, because its code cannot change while it runs")
	}
	for _, k := range []string{"pr", "base"} {
		if a.server(name, k).on() {
			return errors.New("the server of this review is running. Stop it first")
		}
	}
	dir, wt := a.mainRepo(repo), a.wt(name, repo)
	if !exists(dir) {
		return fmt.Errorf("there is no %s checkout in %s", repo, a.st.settings().Root)
	}
	step("Reading the PR from GitHub")
	p, plain := &PR{Num: num}, baseRef(rev.baseOf(repo))
	if err := a.readPR(repo, p, rev.baseOf(repo)); err != nil {
		return err
	}
	if exists(wt) { // so far it only showed the base branch
		ok, err := clean(wt)
		if err != nil {
			return err
		}
		if !ok || !isAncestor(wt, "HEAD", plain) {
			return fmt.Errorf("%s has changes you made in this worktree. Save or remove them in the terminal first", repo)
		}
	}
	step("Downloading the PR code")
	rev.PRs[repo] = p
	if err := a.fetchRefs(rev, repo); err != nil {
		return err
	}
	if exists(wt) {
		_, err = git(wt, "checkout", "--quiet", "-b", "worklens/"+name, p.Head)
	} else {
		_, err = git(dir, "worktree", "add", "--quiet", "-b", "worklens/"+name, wt, p.Head)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", repo, err)
	}
	// the base side of the servers is made again for this PR
	if b := filepath.Join(a.reviewDir(name), "base", repo); exists(b) {
		_, _ = git(dir, "worktree", "remove", "--force", b)
		a.terms.closeIf(func(k string) bool { return k == name+"/"+termOf("base") })
	}
	p.Local = p.Head
	a.countBehind(rev, repo)
	mods := a.changedModules(rev)
	defer a.checkClash(name)
	return a.st.editReview(name, func(r *Review) error {
		r.PRs[repo] = p
		have := strings.FieldsFunc(r.Modules, func(c rune) bool { return c == ',' || c == ' ' })
		for _, m := range mods {
			if !slices.Contains(have, m) {
				have = append(have, m)
			}
		}
		r.Modules = strings.Join(have, ",")
		return nil
	})
}

// fetchRefs downloads the PR head and its base into private refs. Your own
// branches, remotes and checkouts are never touched.
func (a *App) fetchRefs(rev *Review, repo string) error {
	dir := a.mainRepo(repo)
	if !exists(dir) || !isCore(repo) && rev.PRs[repo] == nil {
		return nil
	}
	base := rev.baseOf(repo)
	specs := []string{"+refs/heads/" + base + ":" + baseRef(base)}
	p := rev.PRs[repo]
	if p != nil {
		specs = append(specs, fmt.Sprintf("+refs/pull/%d/head:%s", p.Num, prRef(p.Num)))
	}
	if err := a.fetch(repo, sshURL(repo), specs...); err != nil {
		return fmt.Errorf("could not download %s: %w", repo, err)
	}
	if p != nil {
		h, err := git(dir, "rev-parse", prRef(p.Num))
		if err != nil {
			return err
		}
		p.Head = h
	}
	return nil
}

func (a *App) countBehind(rev *Review, repo string) {
	p := rev.PRs[repo]
	if out, err := git(a.wt(rev.Name, repo), "rev-list", "--count", "HEAD.."+baseRef(p.Base)); err == nil {
		p.Behind, _ = strconv.Atoi(out)
	}
}

// update brings the PR worktrees to the newest PR commit. A worktree with work
// of your own in it is left alone and reported.
func (a *App) update(name, only string) (int, error) {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return 0, err
	}
	total := 0
	var mu sync.Mutex
	err = each(rev.repos(), func(repo string) error {
		if only != "" && only != repo {
			return nil
		}
		p, wt := rev.PRs[repo], a.wt(name, repo)
		if rebasing(wt) {
			return fmt.Errorf("%s has an unfinished rebase; finish or cancel it first", repo)
		}
		old, just := p.Head, false
		if info, err := a.prInfo(repo, p.Num); err == nil && branchRe.MatchString(info.Base) {
			p.Base, p.Title, p.Branch = info.Base, info.Title, info.Branch
			just = p.setState(info)
		}
		if err := a.fetchRefs(rev, repo); err != nil {
			return err
		}
		if p.Head != old {
			head, err := git(wt, "rev-parse", "HEAD")
			if err != nil {
				return err
			}
			ok, err := clean(wt)
			if err != nil {
				return err
			}
			if !ok || head != p.Local {
				return fmt.Errorf("%s has changes you made in this worktree, so it was not updated. Commit or remove them in the terminal first", repo)
			}
			_, n, _ := a.compare(repo, old, p.Head, p.Base)
			mu.Lock()
			total += n
			mu.Unlock()
			if _, err := git(wt, "reset", "--hard", "--quiet", p.Head); err != nil {
				return err
			}
			p.Local = p.Head
		}
		p.Incoming, p.NewKind, p.NewCount, p.NewLog = "", "", 0, nil
		a.countBehind(rev, repo)
		cp := *p
		err := a.st.editReview(name, func(r *Review) error {
			r.PRs[repo] = &cp
			if just {
				r.ClosedSeen, r.ClosedTold = false, false
			}
			return nil
		})
		if just && err == nil {
			a.tellClosed(name, repo, p.Num)
		}
		return err
	})
	a.checkClash(name)
	return total, err
}

// compare describes what happened between two heads of the same PR.
func (a *App) compare(repo, old, now, base string) (kind string, n int, log []string) {
	dir := a.mainRepo(repo)
	if isAncestor(dir, old, now) {
		kind = "commits"
	} else {
		kind = "rewritten"
		if x, y := a.patchID(dir, old, base), a.patchID(dir, now, base); x != "" && x == y {
			return "rebased", 0, nil
		}
	}
	from := old
	if kind == "rewritten" {
		from = baseRef(base)
	}
	out, _ := git(dir, "log", "--format=%s", "--max-count=30", now, "^"+from)
	if out != "" {
		log = strings.Split(out, "\n")
	}
	return kind, len(log), log
}

func (a *App) patchID(dir, head, base string) string {
	mb, err := git(dir, "merge-base", baseRef(base), head)
	if err != nil {
		return ""
	}
	d, err := git(dir, "diff", "--no-ext-diff", "--no-color", mb, head)
	if err != nil {
		return ""
	}
	id, err := gitIn(dir, d+"\n", nil, "patch-id", "--stable")
	if err != nil {
		return ""
	}
	return strings.Fields(id + " -")[0]
}

func (a *App) rebase(name, only string) error {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	err = each(rev.repos(), func(repo string) error {
		if only != "" && only != repo {
			return nil
		}
		p, wt := rev.PRs[repo], a.wt(name, repo)
		if rebasing(wt) {
			return fmt.Errorf("%s already has an unfinished rebase", repo)
		}
		if ok, err := clean(wt); err != nil || !ok {
			return fmt.Errorf("%s has uncommitted changes, so it was not rebased", repo)
		}
		if err := a.fetchBase(repo, p.Base); err != nil {
			return err
		}
		if _, err := git(wt, "rebase", "--quiet", baseRef(p.Base)); err != nil {
			if !rebasing(wt) {
				return fmt.Errorf("%s: %w", repo, err)
			}
			p.Conflict, p.ConflictIn = true, conflicts(wt)
		} else {
			p.Local, _ = git(wt, "rev-parse", "HEAD")
			p.Conflict, p.ConflictIn = false, nil
			a.countBehind(rev, repo)
		}
		cp := *p
		if err := a.st.editReview(name, func(r *Review) error { r.PRs[repo] = &cp; return nil }); err != nil {
			return err
		}
		if cp.Conflict {
			return fmt.Errorf("%s has conflicts with %s", repo, cp.Base)
		}
		return nil
	})
	a.checkClash(name)
	return err
}

// settleRebase refreshes the conflict state, or cancels the rebase when asked.
func (a *App) settleRebase(name, repo string, abort bool) error {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	p, wt := rev.PRs[repo], a.wt(name, repo)
	if p == nil {
		return errors.New("no PR for that repository")
	}
	if err := endRebase(wt, repo, abort); err != nil {
		return err
	}
	p.Conflict, p.ConflictIn = false, nil
	if p.Local, err = git(wt, "rev-parse", "HEAD"); err != nil {
		return err
	}
	a.countBehind(rev, repo)
	err = a.st.editReview(name, func(r *Review) error { r.PRs[repo] = p; return nil })
	a.changed()
	return err
}

// dirtyRepos lists worktrees holding work that removing them would lose.
func (a *App) dirtyRepos(rev *Review) []string {
	out := []string{}
	for _, repo := range repoNames() {
		wt := a.wt(rev.Name, repo)
		if !exists(wt) {
			continue
		}
		s, err := git(wt, "status", "--porcelain")
		head, _ := git(wt, "rev-parse", "HEAD")
		p := rev.PRs[repo]
		if err != nil || s != "" || (p != nil && head != p.Local) {
			out = append(out, repo)
		}
	}
	return out
}

func (a *App) remove(name string, force, dropDB bool) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	if d := a.dirtyRepos(rev); len(d) > 0 && !force {
		return fmt.Errorf("unsaved:%s", strings.Join(d, ", "))
	}
	a.stopServers(name)
	a.terms.closeReview(name)
	if dropDB && len(a.ownDBs(rev)) > 0 { // first, so that the review stays when this fails
		if err := a.dropReviewDBs(name); err != nil {
			return fmt.Errorf("the review was not removed, because its database could not be deleted: %w", err)
		}
	}
	defer a.lock(name)()
	if rev.Dev != nil {
		if err := a.leaveBranches(rev); err != nil {
			return err
		}
	}
	for _, sub := range []string{"", "base"} {
		for _, repo := range repoNames() {
			wt := filepath.Join(a.reviewDir(name), sub, repo)
			if exists(wt) {
				if _, err := git(a.mainRepo(repo), "worktree", "remove", "--force", wt); err != nil {
					return fmt.Errorf("%s: %w", repo, err)
				}
			}
		}
	}
	a.dropRefs(rev)
	_ = os.Remove(filepath.Join(a.reviewDir(name), "base"))
	_ = os.Remove(a.reviewDir(name)) // only succeeds when empty
	if exists(a.reviewDir(name)) {
		a.toast("The folder " + a.short(a.reviewDir(name)) + " has other files in it, so it was kept")
	}
	a.dropTalks(name)
	for _, d := range []string{a.outDir(name), a.talks(name)} {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	a.dropRun(name)
	return a.st.edit(func(s *State) error {
		s.Reviews = slices.DeleteFunc(s.Reviews, func(r *Review) bool { return r.Name == name })
		return nil
	})
}

// poll asks GitHub for the current commit of every PR. It downloads new commits
// in the background to describe them, and never changes a worktree.
func (a *App) poll() (found int, err error) {
	byRepo, bases := map[string]map[int]bool{}, map[string]map[string]bool{}
	for _, r := range a.st.reviews() {
		for repo, p := range r.PRs {
			if byRepo[repo] == nil {
				byRepo[repo], bases[repo] = map[int]bool{}, map[string]bool{}
			}
			byRepo[repo][p.Num] = true
			if !p.Closed {
				bases[repo][p.Base] = true
			}
		}
	}
	heads := map[string]string{}
	var mu sync.Mutex
	repos := []string{}
	for r := range byRepo {
		repos = append(repos, r)
	}
	err = each(repos, func(repo string) error {
		refs := []string{}
		for n := range byRepo[repo] {
			refs = append(refs, fmt.Sprintf("refs/pull/%d/head", n))
		}
		for b := range bases[repo] {
			refs = append(refs, "refs/heads/"+b)
		}
		at, err := lsRemote(sshURL(repo), refs)
		if err != nil {
			return fmt.Errorf("could not check %s on GitHub: %w", repo, err)
		}
		mu.Lock()
		defer mu.Unlock()
		for ref, sha := range at {
			heads[repo+" "+ref] = sha
		}
		return nil
	})
	// the target branches too, to see new conflicts
	if berr := each(repos, func(repo string) error {
		for b := range bases[repo] {
			now := heads[repo+" refs/heads/"+b]
			if at, _ := git(a.mainRepo(repo), "rev-parse", "--verify", "--quiet", baseRef(b)); now == "" || now == at {
				continue
			}
			if err := a.fetchBase(repo, b); err != nil {
				return fmt.Errorf("could not get the latest %s of %s: %w", b, repo, err)
			}
		}
		return nil
	}); err == nil {
		err = berr
	}
	for _, r := range a.st.reviews() {
		for repo, p := range r.PRs {
			now := heads[fmt.Sprintf("%s refs/pull/%d/head", repo, p.Num)]
			if now == "" || now == p.Head || now == p.Incoming {
				continue
			}
			if ferr := a.fetch(repo, sshURL(repo), fmt.Sprintf("+refs/pull/%d/head:%s", p.Num, incomingRef(p.Num))); ferr != nil {
				err = ferr
				continue
			}
			kind, n, log := a.compare(repo, p.Head, now, p.Base)
			head := p.Head
			_ = a.st.editReview(r.Name, func(x *Review) error {
				if q := x.PRs[repo]; q != nil && q.Head == head {
					q.Incoming, q.NewKind, q.NewCount, q.NewLog, q.SeenAt = now, kind, n, log, time.Now()
				}
				return nil
			})
			found++
			if kind != "rebased" {
				a.notify("Code updated: "+r.Name, fmt.Sprintf("%s #%d has new code. Please check again.", repo, p.Num), r.Name, "")
			}
		}
	}
	for _, r := range a.st.reviews() {
		if r.Dev == nil {
			a.checkClash(r.Name)
		}
	}
	a.changed()
	return found, err
}
