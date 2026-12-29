package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Git for tasks. Commits are made next to the checkout with git's own building
// blocks and put in place at the very end, so an action that does not work out
// leaves the branch and the files as they were.

type Change struct {
	Path string `json:"path"`
	Kind string `json:"kind"` // new, changed, deleted
}

type Commit struct {
	Sha    string `json:"sha"`
	Msg    string `json:"msg"`
	Pushed bool   `json:"pushed"`
}

type RepoScan struct {
	Branch   string   `json:"branch"` // "" while there is none
	Files    []Change `json:"files"`  // not committed
	Touched  int      `json:"touched"`
	Commits  []Commit `json:"commits"` // oldest first
	Behind   int      `json:"behind"`
	Head     string   `json:"head"`
	Force    bool     `json:"force"`   // the branch on GitHub has commits you changed since
	Foreign  bool     `json:"foreign"` // GitHub has commits that are not on this computer
	Rebasing bool     `json:"rebasing"`
	Push     string   `json:"push"` // the command for your own terminal
	Err      string   `json:"err"`
	Sig      string   `json:"sig"`   // changes with the files
	Clash    []Clash  `json:"clash"` // conflicts that your commits have with the target branch
	clashAt  string
	stamp    string
}

const parked = "WorkLens: uncommitted changes, taken back after the rebase"

var remoteMu sync.Mutex

// scan looks at the folders of a task. It is cheap when nothing changed.
func (a *App) scan(name string) (map[string]*RepoScan, error) {
	l := a.named("scan/" + name)
	l.Lock()
	defer l.Unlock()
	rev, err := a.st.review(name)
	if err != nil || rev.Dev == nil {
		return nil, errors.New("that task is gone")
	}
	a.mu.Lock()
	old := a.scans[name]
	a.mu.Unlock()
	trees := a.trees(name)
	now := map[string]*RepoScan{}
	act := a.named("review/" + name)
	free := act.TryLock() // false while another action is busy with the folders
	if free {
		defer act.Unlock()
	}
	var mu sync.Mutex
	_ = each(trees, func(repo string) error {
		s := a.scanRepo(rev, repo, old[repo], free)
		mu.Lock()
		now[repo] = s
		mu.Unlock()
		return nil
	})
	diff := len(old) != len(now)
	for r, s := range now {
		diff = diff || old[r] == nil || old[r].stamp != s.stamp || old[r].Err != s.Err
		if len(rev.Dev.Conflict[r]) > 0 && !s.Rebasing {
			diff = true
			_ = a.st.editReview(name, func(x *Review) error { delete(x.Dev.Conflict, r); return nil })
		}
	}
	a.mu.Lock()
	a.scans[name] = now
	a.mu.Unlock()
	if diff {
		a.changed()
	}
	return now, nil
}

func (a *App) scanRepo(rev *Review, repo string, old *RepoScan, free bool) *RepoScan {
	wt, base, s := a.wt(rev.Name, repo), baseRef(rev.baseOf(repo)), &RepoScan{Files: []Change{}, Commits: []Commit{}}
	s.Rebasing = rebasing(wt)
	if free && !s.Rebasing {
		if err := unpark(wt); err != nil {
			s.Err = err.Error()
		}
	}
	files, sig, err := changes(wt)
	if err != nil {
		s.Err = err.Error()
		return s
	}
	s.Files, s.Sig = files, fmt.Sprintf("%x", sha256.Sum256([]byte(sig)))
	s.Branch = branchOf(wt)
	refs, _ := git(wt, "rev-parse", "HEAD", base)
	s.Head, _, _ = strings.Cut(refs, "\n")
	remote, slug := "", ""
	if s.Branch != "" {
		remote, slug = a.devRemote(repo)
		a.sawPush(rev, repo, "refs/remotes/"+remote+"/"+rev.Dev.Branch)
	}
	at := rev.Dev.Remote[repo]
	s.stamp = strings.Join([]string{sig, refs, s.Branch, at, fmt.Sprint(s.Rebasing), slug}, "\x00")
	if old != nil && old.stamp == s.stamp && old.Err == "" && s.Err == "" {
		return old
	}
	n, _ := git(wt, "rev-list", "--count", "HEAD.."+base)
	s.Behind, _ = strconv.Atoi(n)
	if s.Rebasing {
		return s
	}
	if s.Commits, err = commits(wt, base); err != nil {
		s.Err = err.Error()
		return s
	}
	if len(s.Commits) > 0 && s.Behind > 0 {
		if old != nil && old.clashAt == refs {
			s.Clash, s.clashAt = old.Clash, refs
		} else if l, err := clashes(wt, base, s.Head); err == nil {
			s.Clash, s.clashAt = l, refs
		}
	}
	touched := map[string]bool{}
	for _, f := range files {
		touched[f.Path] = true
	}
	if len(s.Commits) > 0 {
		out, _ := git(wt, "diff", "--name-only", "--no-renames", "-z", base+"...HEAD")
		for _, f := range strings.Split(strings.Trim(out, "\x00"), "\x00") {
			if f != "" {
				touched[f] = true
			}
		}
	}
	s.Touched = len(touched)
	if at != "" {
		if !hasRef(wt, at) {
			s.Foreign = true
		} else {
			up, _ := git(wt, "rev-list", at, "^"+base)
			for i := range s.Commits {
				s.Commits[i].Pushed = strings.Contains(up, s.Commits[i].Sha)
			}
			s.Force = !isAncestor(wt, at, "HEAD")
		}
	}
	if s.Branch != "" {
		how := " push -u "
		if s.Force { // stops when GitHub has something else than what WorkLens last saw
			how = " push -u --force-with-lease=" + s.Branch + ":" + at + " "
		}
		s.Push = "git -C " + quote(wt) + how + remote + " " + s.Branch
	}
	return s
}

func quote(s string) string {
	if strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._=,-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sawPush notices your own push without asking GitHub: git then updates the
// remote's branch on this computer.
func (a *App) sawPush(rev *Review, repo, ref string) {
	sha, err := git(a.mainRepo(repo), "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		sha = ""
	}
	key := rev.Name + "/" + repo
	a.mu.Lock()
	was, known := a.tracks[key]
	a.tracks[key] = sha
	a.mu.Unlock()
	if sha == "" || sha == rev.Dev.Remote[repo] || known && was == sha || !known && rev.Dev.Remote[repo] != "" {
		return
	}
	rev.Dev.Remote[repo] = sha
	_ = a.st.editReview(rev.Name, func(r *Review) error { r.Dev.Remote[repo] = sha; return nil })
}

// changes lists what is not committed, with a text that changes when a file does.
func changes(wt string) ([]Change, string, error) {
	out, err := git(wt, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=all")
	if err != nil {
		return nil, "", err
	}
	l := []Change{}
	var sig strings.Builder
	sig.WriteString(out)
	for _, e := range strings.Split(out, "\x00") {
		if len(e) < 4 {
			continue
		}
		c := Change{Path: e[3:], Kind: "changed"}
		if st, err := os.Lstat(filepath.Join(wt, c.Path)); err != nil {
			c.Kind = "deleted"
		} else {
			fmt.Fprint(&sig, st.ModTime().UnixNano(), st.Size(), ";")
			if e[0] == '?' || e[0] == 'A' {
				c.Kind = "new"
			}
		}
		l = append(l, c)
	}
	return l, sig.String(), nil
}

func commits(wt, base string) ([]Commit, error) {
	out, err := git(wt, "log", "--reverse", "--topo-order", "--max-count=100", "--format=%H%x1f%B%x1e", base+"..HEAD")
	if err != nil {
		return nil, err
	}
	l := []Commit{}
	for _, c := range strings.Split(out, "\x1e") {
		if sha, msg, ok := strings.Cut(strings.TrimSpace(c), "\x1f"); ok {
			l = append(l, Commit{Sha: sha, Msg: strings.TrimSpace(msg)})
		}
	}
	return l, nil
}

// snapshot writes everything in the folder as a tree, without touching what you
// may have staged yourself.
func (a *App) snapshot(wt string) (string, error) {
	files, _, err := changes(wt)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		if strings.HasSuffix(f.Path, "/") {
			return "", fmt.Errorf("%s is a git repository of its own. Remove its .git folder, or the folder itself, first", f.Path)
		}
	}
	ix, err := git(wt, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(ix)
	if err != nil {
		return "", err
	}
	tmp := filepath.Join(a.dir, "run", "index-"+randHex(6))
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	defer os.Remove(tmp + ".lock")
	// git compares the index's own time with that of the files to see which ones it
	// has to read again, so the copy must keep it
	st, err := os.Stat(ix)
	if err != nil {
		return "", err
	}
	if err := os.Chtimes(tmp, st.ModTime(), st.ModTime()); err != nil {
		return "", err
	}
	env := []string{"GIT_INDEX_FILE=" + tmp}
	if _, err := gitIn(wt, "", env, "add", "-A"); err != nil {
		return "", err
	}
	return gitIn(wt, "", env, "write-tree")
}

// commitTree makes a commit. With from it keeps the author of that commit.
func commitTree(wt, tree, parent, msg, from string) (string, error) {
	env := []string{}
	if from != "" {
		out, err := git(wt, "log", "-1", "--date=raw", "--format=%an%n%ae%n%ad", from)
		l := strings.Split(out, "\n")
		if err != nil || len(l) != 3 {
			return "", errors.New("the author of a commit could not be read")
		}
		env = append(env, "GIT_AUTHOR_NAME="+l[0], "GIT_AUTHOR_EMAIL="+l[1], "GIT_AUTHOR_DATE=@"+l[2])
	}
	args := []string{"commit-tree", tree, "-p", parent, "-F", "-"}
	if s, _ := git(wt, "config", "--type=bool", "commit.gpgsign"); s == "true" {
		args = append(args, "-S")
	}
	return gitIn(wt, strings.TrimSpace(msg)+"\n", env, args...)
}

// place moves the branch to a commit with the same files as the folder has now.
func place(wt, from, to string) error {
	if _, err := git(wt, "update-ref", "-m", "WorkLens", "HEAD", to, from); err != nil {
		return err
	}
	_, err := git(wt, "reset", "--mixed", "--quiet")
	return err
}

var errFit = errors.New("the changes do not fit into that commit, because a later commit changed the same lines. Nothing was changed. Choose the last commit or a new one")

// pick puts the change between two commits on top of another one.
func pick(wt, base, onto, with string) (string, error) {
	out, err := git(wt, "merge-tree", "--write-tree", "--no-messages", "--merge-base="+base, onto, with)
	if err != nil {
		return "", errFit
	}
	return strings.TrimSpace(out), nil
}

// ready checks that git actions are possible now, and gives the task's commits.
func (a *App) ready(rev *Review, repo string) (wt, head string, l []Commit, err error) {
	wt = a.wt(rev.Name, repo)
	if a.claudeState(rev) == "running" {
		return "", "", nil, errWorking
	}
	if !slices.Contains(a.trees(rev.Name), repo) {
		return "", "", nil, errors.New("this task has no folder for " + repo)
	}
	if rebasing(wt) {
		return "", "", nil, fmt.Errorf("%s has an unfinished rebase. Finish or cancel it first", repo)
	}
	if err := unpark(wt); err != nil {
		return "", "", nil, err
	}
	if head, err = git(wt, "rev-parse", "HEAD"); err != nil {
		return "", "", nil, err
	}
	if b := branchOf(wt); b != "" && b != rev.Dev.Branch {
		return "", "", nil, fmt.Errorf("%s is on the branch %s, not on %s. Switch it back in the terminal first", repo, b, rev.Dev.Branch)
	}
	l, err = commits(wt, baseRef(rev.baseOf(repo)))
	return wt, head, l, err
}

func rewritable(wt, base string) error {
	if m, _ := git(wt, "rev-list", "--merges", "-1", base+"..HEAD"); m != "" {
		return errors.New("this branch has a merge commit, so WorkLens does not change its older commits. Use the terminal")
	}
	return nil
}

type Commiting struct {
	Repo string `json:"repo"`
	To   string `json:"to"` // new, or the commit the changes go into
	Text string `json:"text"`
}

// noBranch lists which of these repositories do not have the task's branch yet.
func (a *App) noBranch(rev *Review, l []Commiting) []string {
	out := []string{}
	for _, c := range l {
		if branchOf(a.wt(rev.Name, c.Repo)) == "" {
			out = append(out, c.Repo)
		}
	}
	return out
}

// commit commits in one or more repositories. branch is the name you agreed to
// for repositories that have no branch yet; without it nothing is created.
func (a *App) commit(name string, l []Commiting, branch string) (any, error) {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil || rev.Dev == nil {
		return nil, errors.New("that task is gone")
	}
	for _, c := range l {
		if strings.TrimSpace(c.Text) == "" {
			return nil, fmt.Errorf("write a commit message for %s first", c.Repo)
		}
		if _, _, _, err := a.ready(rev, c.Repo); err != nil {
			return nil, err
		}
	}
	if need := a.noBranch(rev, l); len(need) > 0 {
		if branch == "" {
			return map[string]any{"ask": need, "branch": rev.Dev.Branch, "fixed": a.hasBranch(rev)}, nil
		}
		if branch != rev.Dev.Branch && a.hasBranch(rev) {
			return nil, fmt.Errorf("this task already has the branch %s in another repository, and all repositories use the same name", rev.Dev.Branch)
		}
		if err := checkBranch(branch); err != nil {
			return nil, err
		}
		for _, repo := range need {
			if hasRef(a.mainRepo(repo), "refs/heads/"+branch) {
				return nil, fmt.Errorf("the branch %s already exists in %s. Choose another name", branch, repo)
			}
		}
		rev.Dev.Branch = branch
		if err := a.st.editReview(name, func(r *Review) error { r.Dev.Branch = branch; return nil }); err != nil {
			return nil, err
		}
	}
	for i, c := range l {
		if err := a.commitOne(rev, c); err != nil {
			if i > 0 {
				err = fmt.Errorf("%s was committed, but not %s: %w", l[0].Repo, c.Repo, err)
			}
			return nil, err
		}
	}
	return nil, nil
}

func (a *App) hasBranch(rev *Review) bool {
	return slices.ContainsFunc(a.trees(rev.Name), func(r string) bool { return branchOf(a.wt(rev.Name, r)) != "" })
}

func (a *App) commitOne(rev *Review, c Commiting) error {
	wt, head, own, err := a.ready(rev, c.Repo)
	if err != nil {
		return err
	}
	tree, err := a.snapshot(wt)
	if err != nil {
		return err
	}
	if t, _ := git(wt, "rev-parse", "HEAD^{tree}"); t == tree {
		return fmt.Errorf("there is nothing to commit in %s", c.Repo)
	}
	next := ""
	if c.To == "new" {
		next, err = commitTree(wt, tree, head, c.Text, "")
	} else {
		i := slices.IndexFunc(own, func(x Commit) bool { return x.Sha == c.To })
		if i < 0 {
			return errors.New("that commit is not on this branch any more. Choose again")
		}
		if err := rewritable(wt, baseRef(rev.baseOf(c.Repo))); err != nil {
			return err
		}
		t := tree
		if i < len(own)-1 {
			all, err := commitTree(wt, tree, head, "changes", "")
			if err != nil {
				return err
			}
			if t, err = pick(wt, head, c.To, all); err != nil {
				return err
			}
		}
		if next, err = a.chain(wt, own, i, t, c.Text, true); err != nil {
			return err
		}
		if t, _ := git(wt, "rev-parse", next+"^{tree}"); t != tree {
			return errFit
		}
	}
	if err != nil {
		return err
	}
	if branchOf(wt) == "" { // you agreed to the name
		if _, err := git(wt, "switch", "--quiet", "--no-track", "-c", rev.Dev.Branch); err != nil {
			return err
		}
	}
	return place(wt, head, next)
}

// chain replaces commit i, and makes the ones after it again on top.
func (a *App) chain(wt string, own []Commit, i int, tree, msg string, files bool) (string, error) {
	next, err := commitTree(wt, tree, own[i].Sha+"^", msg, own[i].Sha)
	if err != nil {
		return "", err
	}
	for _, c := range own[i+1:] {
		t := c.Sha + "^{tree}"
		if files {
			if t, err = pick(wt, c.Sha+"^", next, c.Sha); err != nil {
				return "", err
			}
		}
		if next, err = commitTree(wt, t, next, c.Msg, c.Sha); err != nil {
			return "", err
		}
	}
	return next, nil
}

// reword changes a message. With merge, the commit also goes into the one before it.
func (a *App) reword(name, repo, sha, msg string, merge bool) error {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	if strings.TrimSpace(msg) == "" {
		return errors.New("the message cannot be empty")
	}
	wt, head, own, err := a.ready(rev, repo)
	if err != nil {
		return err
	}
	if err := rewritable(wt, baseRef(rev.baseOf(repo))); err != nil {
		return err
	}
	i := slices.IndexFunc(own, func(x Commit) bool { return x.Sha == sha })
	if i < 0 || merge && i == 0 {
		return errors.New("that commit is not on this branch any more")
	}
	if merge {
		own = slices.Delete(slices.Clone(own), i, i+1)
		i--
	}
	next, err := a.chain(wt, own, i, sha+"^{tree}", msg, false)
	if err != nil {
		return err
	}
	if _, err := git(wt, "diff", "--quiet", head, next); err != nil {
		return errors.New("the commits could not be changed. Nothing was changed")
	}
	_, err = git(wt, "update-ref", "-m", "WorkLens", "HEAD", next, head) // same files, so the folder stays as it is
	return err
}

// discard takes back everything in one file since the last commit.
func (a *App) discard(name, repo, file string) error {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	wt, _, _, err := a.ready(rev, repo)
	if err != nil {
		return err
	}
	l, _, err := changes(wt)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(l, func(c Change) bool { return c.Path == file }) {
		return errors.New("that file has no changes any more")
	}
	if _, err := git(wt, "cat-file", "-e", "HEAD:"+file); err == nil {
		_, err := git(wt, "checkout", "--quiet", "HEAD", "--", ":(literal)"+file)
		return err
	}
	_, _ = git(wt, "rm", "--cached", "--quiet", "--ignore-unmatch", "--", ":(literal)"+file)
	root, err := os.OpenRoot(wt)
	if err != nil {
		return err
	}
	defer root.Close()
	if strings.HasSuffix(file, "/") {
		return errors.New("that is a git repository of its own. Remove it in the terminal")
	}
	if err := root.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for d := path.Dir(file); d != "."; d = path.Dir(d) { // folders that are empty now
		if root.Remove(d) != nil {
			break
		}
	}
	return nil
}

// ---- fetch and rebase ----

// park puts uncommitted changes in a commit for the time of a rebase, so that
// they can never get lost. unpark takes that commit back.
func (a *App) park(wt string) error {
	if l, _, err := changes(wt); err != nil || len(l) == 0 {
		return err
	}
	head, err := git(wt, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tree, err := a.snapshot(wt)
	if err != nil {
		return err
	}
	c, err := commitTree(wt, tree, head, parked, "")
	if err != nil {
		return err
	}
	return place(wt, head, c)
}

func unpark(wt string) error {
	if s, err := git(wt, "log", "-1", "--format=%s"); err != nil || s != parked {
		return err
	}
	_, err := git(wt, "reset", "--mixed", "--quiet", "HEAD^")
	return err
}

func (a *App) devRebase(name string, step func(string)) (string, error) {
	defer a.lock(name)()
	rev, err := a.st.review(name)
	if err != nil {
		return "", err
	}
	trees := a.trees(name)
	for _, repo := range trees {
		if _, _, _, err := a.ready(rev, repo); err != nil {
			return "", err
		}
	}
	step("Getting the latest " + rev.Base)
	if err := each(trees, func(repo string) error {
		if err := a.fetchBase(repo, rev.baseOf(repo)); err != nil {
			return fmt.Errorf("could not download %s: %w", repo, err)
		}
		return nil
	}); err != nil {
		return "", err
	}
	step("Putting your work on top of it")
	moved, stuck := 0, []string{}
	for _, repo := range trees {
		wt, base := a.wt(name, repo), baseRef(rev.baseOf(repo))
		if n, err := git(wt, "rev-list", "--count", "HEAD.."+base); err != nil || n == "0" {
			if err != nil {
				return "", err
			}
			continue
		}
		moved++
		if err := a.park(wt); err != nil {
			return "", fmt.Errorf("%s: %w", repo, err)
		}
		if n, _ := git(wt, "rev-list", "--count", base+"..HEAD"); n == "0" { // nothing of its own
			if _, err := git(wt, "merge", "--ff-only", "--quiet", base); err != nil {
				return "", fmt.Errorf("%s: %w", repo, err)
			}
			continue
		}
		_, err := git(wt, "-c", "rebase.updateRefs=false", "-c", "rebase.autoSquash=false", "rebase", "--quiet", "--no-autostash", base)
		if err != nil && !rebasing(wt) {
			_ = unpark(wt)
			return "", fmt.Errorf("%s: %w", repo, err)
		}
		if err != nil {
			files := conflicts(wt)
			if err := a.st.editReview(name, func(r *Review) error { r.Dev.Conflict[repo] = files; return nil }); err != nil {
				return "", err
			}
			stuck = append(stuck, repo)
			continue
		}
		if err := unpark(wt); err != nil {
			return "", err
		}
	}
	if len(stuck) > 0 {
		return "", fmt.Errorf("%s has conflicts with %s", strings.Join(stuck, " and "), rev.Base)
	}
	if moved == 0 {
		return "Your branch already has the latest " + rev.Base, nil
	}
	return "Your work is on the latest " + rev.Base + ". Changes you had not committed were kept", nil
}

func (a *App) devSettle(name, repo string, abort bool) error {
	defer a.lock(name)()
	if _, err := a.st.review(name); err != nil || !slices.Contains(a.trees(name), repo) {
		return errors.New("that task is gone")
	}
	wt := a.wt(name, repo)
	if err := endRebase(wt, repo, abort); err != nil {
		return err
	}
	if err := unpark(wt); err != nil {
		return err
	}
	return a.st.editReview(name, func(r *Review) error { delete(r.Dev.Conflict, repo); return nil })
}

// pollDev gets the newest target branches, and where your branches are on
// GitHub. It never changes a folder.
func (a *App) pollDev() error {
	bases, branches, by := map[string]map[string]bool{}, map[string][]string{}, map[string][]string{}
	for _, r := range a.st.reviews() {
		if r.Dev == nil {
			continue
		}
		for _, repo := range a.trees(r.Name) {
			if bases[repo] == nil {
				bases[repo] = map[string]bool{}
			}
			bases[repo][r.baseOf(repo)] = true
			if b := branchOf(a.wt(r.Name, repo)); b == r.Dev.Branch {
				branches[repo] = append(branches[repo], b)
				by[repo+" "+b] = append(by[repo+" "+b], r.Name)
			}
		}
	}
	repos := []string{}
	for r := range bases {
		repos = append(repos, r)
	}
	err := each(repos, func(repo string) error {
		for b := range bases[repo] {
			if err := a.fetchBase(repo, b); err != nil {
				return fmt.Errorf("could not check %s on GitHub: %w", repo, err)
			}
		}
		if len(branches[repo]) == 0 {
			return nil
		}
		_, slug := a.devRemote(repo)
		refs := []string{}
		for _, b := range branches[repo] {
			refs = append(refs, "refs/heads/"+b)
		}
		at, err := lsRemote(cloneURL(slug), refs)
		if err != nil {
			return fmt.Errorf("could not check your branches in %s: %w", slug, err)
		}
		for _, b := range branches[repo] {
			for _, name := range by[repo+" "+b] {
				_ = a.st.editReview(name, func(r *Review) error {
					if at["refs/heads/"+b] == "" {
						delete(r.Dev.Remote, repo)
					} else {
						r.Dev.Remote[repo] = at["refs/heads/"+b]
					}
					return nil
				})
			}
		}
		return nil
	})
	for _, r := range a.st.reviews() {
		if r.Dev != nil {
			_, _ = a.scan(r.Name)
		}
	}
	return err
}

// ---- what changed ----

// devDiff gives the changes that are not committed, new files too.
func (a *App) devDiff(rev *Review, repo, only string) ([]File, error) {
	wt := a.wt(rev.Name, repo)
	if !slices.Contains(a.trees(rev.Name), repo) {
		return nil, errors.New("this task has no folder for " + repo)
	}
	if l, _, err := changes(wt); err != nil || len(l) == 0 {
		return []File{}, err
	}
	tree, err := a.snapshot(wt)
	if err != nil {
		return nil, err
	}
	args := []string{"-c", "core.quotePath=false", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "-U4", "HEAD", tree}
	limit := maxFileLines
	if only != "" {
		args, limit = append(args, "--", ":(literal)"+only), 1<<30
	}
	out, err := git(wt, args...)
	if err != nil {
		return nil, err
	}
	return parseDiff(repo, out, limit), nil
}

// devFiles are all files the task changed in a repository, committed or not.
func (a *App) devFiles(rev *Review, repo string) []string {
	wt, out := a.wt(rev.Name, repo), []string{}
	l, _, _ := changes(wt)
	for _, c := range l {
		out = append(out, c.Path)
	}
	names, _ := git(wt, "diff", "--name-only", "--no-renames", "-z", baseRef(rev.baseOf(repo))+"...HEAD")
	for _, f := range strings.Split(names, "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func moduleOf(repo, file string) string {
	parts := strings.Split(file, "/")
	switch {
	case repo == "upgrade":
	case repo == "community" && len(parts) > 2 && parts[0] == "addons":
		return "addons/" + parts[1]
	case repo == "community" && len(parts) > 3 && parts[0] == "odoo" && parts[1] == "addons":
		return "odoo/addons/" + parts[2]
	case repo != "community" && len(parts) > 1:
		return parts[0]
	}
	return ""
}

// devModules names the modules a task changes.
func (a *App) devModules(rev *Review) []string {
	out := []string{}
	for _, repo := range a.trees(rev.Name) {
		for _, f := range a.devFiles(rev, repo) {
			if m := moduleOf(repo, f); m != "" && exists(filepath.Join(a.wt(rev.Name, repo), m, "__manifest__.py")) {
				out = append(out, path.Base(m))
			}
		}
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// codeStamp changes when the code does, so a server knows to update its modules.
func (a *App) codeStamp(rev *Review) string {
	if rev.Dev == nil {
		return heads(rev)
	}
	s := ""
	for _, repo := range a.trees(rev.Name) {
		t, err := a.snapshot(a.wt(rev.Name, repo))
		if err != nil {
			t = randHex(4)
		}
		s += t
	}
	return s
}
