package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var notDBRe = regexp.MustCompile(`[^a-z0-9]+`)

// A task of the Development page. It is stored as a review without PRs, so the
// server, terminal, database and cleaning code is the same for both pages.
type Dev struct {
	Title     string              `json:"title"`
	Branch    string              `json:"branch"`
	Mine      bool                `json:"mine"`  // you had this branch before the task
	Bases     map[string]string   `json:"bases"` // target branch in each repository
	Spec      string              `json:"spec"`
	Files     []Attach            `json:"files"`
	Skills    []string            `json:"skills"` // for coding
	Checks    []string            `json:"checks"` // for the self review
	Checked   []string            `json:"checked"`
	Questions []*Question         `json:"questions"`
	Sent      bool                `json:"sent"` // the answers went to Claude
	Plan      []string            `json:"plan"`
	Approved  bool                `json:"approved"`
	Session   string              `json:"session"`
	Conflict  map[string][]string `json:"conflict"`
	Remote    map[string]string   `json:"remote"` // the branch as it is on GitHub
	Tests     *TestRun            `json:"tests"`
	Bot       BotOpt              `json:"bot"`
	PRs       map[string]int      `json:"prs"`  // the open PRs of the branch
	PRAt      time.Time           `json:"prAt"` // when their comments were read
}

type Attach struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type Question struct {
	Q       string   `json:"question"`
	Why     string   `json:"why"`
	Options []string `json:"options"`
	Answer  string   `json:"answer"`
}

func (d *Dev) fill() {
	for _, m := range []*map[string]string{&d.Bases, &d.Remote} {
		if *m == nil {
			*m = map[string]string{}
		}
	}
	if d.PRs == nil {
		d.PRs = map[string]int{}
	}
	if d.Conflict == nil {
		d.Conflict = map[string][]string{}
	}
	for _, l := range []*[]string{&d.Skills, &d.Checks, &d.Checked, &d.Plan} {
		if *l == nil {
			*l = []string{}
		}
	}
	if d.Files == nil {
		d.Files = []Attach{}
	}
	if d.Questions == nil {
		d.Questions = []*Question{}
	}
}

// trees are the repositories a review or task has a folder for.
func (a *App) trees(name string) []string {
	return slices.DeleteFunc(repoNames(), func(r string) bool { return !exists(filepath.Join(a.wt(name, r), ".git")) })
}

func (a *App) extraTrees(rev *Review) []string {
	if rev.Dev == nil {
		return rev.extras()
	}
	return slices.DeleteFunc(a.trees(rev.Name), isCore)
}

type NewTask struct {
	Title, Branch, Base, Spec, Extra string
	Mine                             bool
	Files                            []string // uploads waiting in run/up
}

// checkBranch tells whether a name can be used for a new branch.
func checkBranch(b string) error {
	if !branchRe.MatchString(b) || odooBranch.MatchString(b) {
		return errors.New("that is not a usable branch name. Use letters, numbers, dots, dashes and underscores, and not the name of an Odoo version")
	}
	if _, err := git("", "check-ref-format", "--branch", b); err != nil {
		return errors.New("git does not accept that branch name")
	}
	return nil
}

func (a *App) checkTask(in *NewTask) error {
	in.Title, in.Branch, in.Base, in.Spec = strings.TrimSpace(in.Title), strings.TrimSpace(in.Branch), strings.TrimSpace(in.Base), strings.TrimSpace(in.Spec)
	switch {
	case in.Title == "" || len(in.Title) > 100:
		return errors.New("give the task a short name")
	case slugify(in.Title) == "":
		return errors.New("use some letters or numbers in the short name")
	case in.Branch == "":
		return errors.New("write the branch name")
	case !in.Mine && in.Spec == "" && len(in.Files) == 0:
		return errors.New("paste what should be built or fixed, or add a screenshot")
	case !branchRe.MatchString(in.Base):
		return errors.New("the target branch is not a valid branch name")
	}
	if err := checkBranch(in.Branch); err != nil {
		return err
	}
	for _, r := range a.st.reviews() {
		if r.Dev != nil && r.Dev.Branch == in.Branch {
			return fmt.Errorf("the task %q already uses this branch", r.Dev.Title)
		}
	}
	if !in.Mine {
		for _, repo := range repoNames() {
			if exists(a.mainRepo(repo)) && hasRef(a.mainRepo(repo), "refs/heads/"+in.Branch) {
				return fmt.Errorf("the branch %s already exists in %s. Choose another name, or choose \"A branch I already have\"", in.Branch, repo)
			}
		}
	}
	return nil
}

// createTask makes a folder with every repository on the target branch. It
// does not create a branch: that happens at the first commit, after you agree.
func (a *App) createTask(in NewTask, step func(string)) (name string, err error) {
	name = strings.ToLower(slugify(in.Title))
	for i, n := 2, name; ; i++ {
		if _, e := a.st.review(name); e != nil && !exists(a.reviewDir(name)) {
			break
		}
		name = fmt.Sprintf("%s-%d", n, i)
	}
	set := a.st.settings()
	rev := &Review{Name: name, Base: in.Base, Extra: in.Extra, DBSource: "demo", Created: time.Now(),
		Dev: &Dev{Title: in.Title, Branch: in.Branch, Mine: in.Mine, Spec: in.Spec, Skills: a.known(set.Coding, codingSkills), Checks: a.known(set.Checks, nil)}}
	if len(rev.Dev.Checks) == 0 {
		rev.Dev.Checks = a.reviewSkill()
	}
	rev.fill()
	defer a.lock(name)()
	step("Getting the latest " + in.Base)
	repos := slices.DeleteFunc(repoNames(), func(r string) bool { return !exists(a.mainRepo(r)) })
	if !slices.Contains(repos, "community") {
		return "", fmt.Errorf("there is no community checkout in %s", set.Root)
	}
	bases := make([]string, len(repos))
	have := make([]string, len(repos)) // where your existing branch is
	err = each(repos, func(repo string) error {
		i := slices.Index(repos, repo)
		try := []string{in.Base}
		if repo == "upgrade" {
			try = []string{"master"}
		} else if !isCore(repo) {
			try = append(try, "master", "main")
		}
		var e error
		for _, b := range slices.Compact(try) {
			if e = a.fetchBase(repo, b); e == nil {
				bases[i] = b
				break
			}
		}
		if e != nil && repo == "community" {
			return fmt.Errorf("could not download %s of %s: %w", in.Base, repo, e)
		}
		if bases[i] == "" || !in.Mine {
			return nil
		}
		dir := a.mainRepo(repo)
		_, slug := a.devRemote(repo)
		e = a.fetch(repo, cloneURL(slug), "+refs/heads/"+in.Branch+":"+devRef(in.Branch))
		if hasRef(dir, "refs/heads/"+in.Branch) {
			have[i] = "local"
		} else if e == nil {
			have[i] = "github"
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if in.Mine && !slices.ContainsFunc(have, func(s string) bool { return s != "" }) {
		return "", fmt.Errorf("the branch %s was not found on this computer or on GitHub", in.Branch)
	}
	step("Creating the folders")
	defer func() {
		if err != nil { // only undo what this call made
			for i, repo := range repos {
				_, _ = git(a.mainRepo(repo), "worktree", "remove", "--force", a.wt(name, repo))
				if have[i] == "made" {
					_, _ = git(a.mainRepo(repo), "branch", "-D", in.Branch)
				}
			}
			_ = os.Remove(a.reviewDir(name))
			_ = os.RemoveAll(a.outDir(name))
		}
	}()
	if err := os.MkdirAll(a.reviewDir(name), 0o755); err != nil {
		return "", err
	}
	err = each(repos, func(repo string) error {
		i := slices.Index(repos, repo)
		if bases[i] == "" {
			return nil
		}
		dir, wt, b := a.mainRepo(repo), a.wt(name, repo), "refs/heads/"+in.Branch
		if have[i] == "" {
			_, err := git(dir, "worktree", "add", "--quiet", "--detach", wt, baseRef(bases[i]))
			if err != nil {
				return fmt.Errorf("%s: %w", repo, err)
			}
			return nil
		}
		at := b
		if have[i] == "github" {
			at = devRef(in.Branch)
		}
		if n, _ := git(dir, "rev-list", "--count", baseRef(bases[i])+".."+at); len(n) > 2 {
			return fmt.Errorf("the branch has %s commits in %s that are not in %s. Choose the target branch it was made from", n, repo, bases[i])
		}
		if have[i] == "github" {
			if _, err := git(dir, "branch", "--no-track", in.Branch, at); err != nil {
				return err
			}
			have[i] = "made"
		}
		if _, err := git(dir, "worktree", "add", "--quiet", wt, in.Branch); err != nil {
			if strings.Contains(err.Error(), "already") {
				return fmt.Errorf("%s is checked out in another folder of %s, and git allows that only once. Switch that folder to another branch first. Git says: %w", in.Branch, repo, err)
			}
			return fmt.Errorf("%s: %w", repo, err)
		}
		if hasRef(dir, devRef(in.Branch)) { // newer commits on GitHub, when nothing is lost by taking them
			_, _ = git(wt, "merge", "--ff-only", "--quiet", devRef(in.Branch))
			rev.Dev.setRemote(a, repo, devRef(in.Branch))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	for i, repo := range repos {
		if bases[i] != "" {
			rev.Dev.Bases[repo] = bases[i]
		} else {
			a.toast(repo + " has no branch " + in.Base + ", so it is not in this task")
		}
	}
	rev.DB = "dev_" + notDBRe.ReplaceAllString(name, "_")
	rev.DB = rev.DB[:min(len(rev.DB), 50)]
	rev.Port = a.freePort()
	rev.Dev.Approved = in.Mine && in.Spec == "" && len(in.Files) == 0 // nothing to plan
	if rev.Dev.Files, err = a.takeUploads(name, nil, in.Files); err != nil {
		return "", err
	}
	err = a.st.edit(func(s *State) error { s.Reviews = append([]*Review{rev}, s.Reviews...); return nil })
	return name, err
}

func (d *Dev) setRemote(a *App, repo, ref string) {
	sha, err := git(a.mainRepo(repo), "rev-parse", "--verify", "--quiet", ref)
	remoteMu.Lock()
	defer remoteMu.Unlock()
	if err == nil {
		d.Remote[repo] = sha
	}
}

func devRef(b string) string { return "refs/worklens/dev/" + b }

var remoteLine = regexp.MustCompile(`^(\S+)\s+(?:.*[/:])?([\w.-]+/[\w.-]+?)(?:\.git)?/?\s+\(push\)$`)

// devRemote is where you push your branches: your remote of a fork such as
// odoo-dev when there is one, otherwise the remote you have.
func (a *App) devRemote(repo string) (remote, slug string) {
	out, _ := git(a.mainRepo(repo), "remote", "-v")
	for _, l := range strings.Split(out, "\n") {
		m := remoteLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		owner, _, _ := strings.Cut(m[2], "/")
		if remote == "" || strings.HasSuffix(owner, "-dev") || strings.EqualFold(slug, slugOf(repo)) && !strings.EqualFold(m[2], slugOf(repo)) {
			remote, slug = m[1], m[2]
		}
		if strings.HasSuffix(owner, "-dev") {
			return remote, slug
		}
	}
	if remote == "" {
		return "origin", slugOf(repo)
	}
	return remote, slug
}

// leaveBranches brings the branches of a task in order before its folders go:
// an unfinished rebase is cancelled and a temporary commit is taken back.
func (a *App) leaveBranches(rev *Review) error {
	for _, repo := range a.trees(rev.Name) {
		wt := a.wt(rev.Name, repo)
		if err := endRebase(wt, repo, true); err != nil {
			return err
		}
		if err := unpark(wt); err != nil {
			return err
		}
	}
	return nil
}

// ---- screenshots and files ----

const maxUpload = 40 << 20

func (a *App) putUpload(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUpload))
	if err != nil {
		reply(w, nil, errors.New("files can be 40 MB at most"))
		return
	}
	id, err := a.saveUpload(r.URL.Query().Get("name"), b)
	reply(w, id, err)
}

var fileSafe = regexp.MustCompile(`[^\p{L}\p{N}_. ()-]+`)

func (a *App) saveUpload(name string, b []byte) (map[string]string, error) {
	name = strings.Trim(fileSafe.ReplaceAllString(filepath.Base(name), "-"), ". ")
	if name == "" {
		name = "file"
	}
	if len(name) > 100 {
		name = name[len(name)-100:]
	}
	id := randHex(8)
	dir := filepath.Join(a.dir, "run", "up")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return map[string]string{"id": id + "/" + name, "name": name}, func() error {
		if err := os.Mkdir(filepath.Join(dir, id), 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, id, name), b, 0o600)
	}()
}

var uploadRe = regexp.MustCompile(`^[0-9a-f]{16}/[^/]+$`)

// takeUploads moves waiting uploads into the files folder of a task.
func (a *App) takeUploads(name string, have []Attach, ids []string) ([]Attach, error) {
	dir := filepath.Join(a.outDir(name), "files")
	if len(ids) == 0 {
		return append([]Attach{}, have...), nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(a.outDir(name)) // Claude can write here, so links must not lead outside
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, id := range ids {
		if !uploadRe.MatchString(id) {
			return nil, errors.New("that file is gone; add it again")
		}
		from := filepath.Join(a.dir, "run", "up", id)
		b, err := os.ReadFile(from)
		if err != nil {
			return nil, errors.New("that file is gone; add it again")
		}
		n, ext := filepath.Base(id), filepath.Ext(id)
		for i := 2; slices.ContainsFunc(have, func(x Attach) bool { return x.Name == n }); i++ {
			n = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(filepath.Base(id), ext), i, ext)
		}
		_ = root.Remove(filepath.Join("files", n))
		f, err := root.OpenFile(filepath.Join("files", n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, err
		}
		_, err = f.Write(b)
		f.Close()
		if err != nil {
			return nil, err
		}
		kind, _, _ := strings.Cut(outType(n), "/")
		have = append(have, Attach{n, kind})
		_ = os.RemoveAll(filepath.Dir(from))
	}
	return have, nil
}

// pastePicture takes a picture from the clipboard, for when the window does not
// hand it over.
func (a *App) pastePicture() (map[string]string, error) {
	args := []string{"xclip", "-selection", "clipboard", "-t", "image/png", "-o"}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			args = []string{"wl-paste", "--type", "image/png"}
		}
	}
	out, err := run(8*time.Second, "", args...)
	if err != nil || !strings.HasPrefix(out, "\x89PNG") {
		return nil, errors.New("there is no picture on the clipboard")
	}
	return a.saveUpload("Screenshot "+time.Now().Format("15.04.05")+".png", []byte(out))
}
