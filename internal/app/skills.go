package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var githubRe = regexp.MustCompile(`github\.com[/:]([\w.-]+/[\w.-]+?)(?:\.git)?/?$`)

var headRe = regexp.MustCompile(`(?s)^---\s*\n.*?\bname:.*?\n---`)

var blockRe = regexp.MustCompile(`^[>|][-+]?$`)

type Skill struct {
	Name   string `json:"name"`
	Desc   string `json:"desc"`
	Path   string `json:"path"`  // the real folder, links resolved
	Where  string `json:"where"` // short form for people
	Repo   string `json:"repo"`  // checkout it belongs to: community, another folder with skills, or a cloned one
	Own    bool   `json:"own"`
	UI     bool   `json:"ui"`     // its name says it reviews the UI, so it needs running servers
	Copy   bool   `json:"copy"`   // an updated copy is used instead of the checkout's version
	Update bool   `json:"update"` // the repository has a newer version
	Linked bool   `json:"linked"` // Claude finds it by itself outside WorkLens too
	Delete string `json:"delete"` // see howToDelete

	Uses []string `json:"uses"` // other skills that it works with

	entry string // where Claude finds it: a folder or a link
}

func (a *App) copies() string { return filepath.Join(a.dir, "skills") }

// skillRepos are the checkouts in the Odoo folder that share skills: community,
// and every other git checkout with a skills folder.
func (a *App) skillRepos() []string {
	root, l := a.st.settings().Root, []string{"community"}
	es, _ := os.ReadDir(root)
	for _, e := range es {
		n := e.Name()
		if n != "community" && n != "enterprise" && n != "upgrade" && n[0] != '.' && exists(filepath.Join(root, n, ".git")) && exists(filepath.Join(root, n, "skills")) {
			l = append(l, n)
		}
	}
	return l
}

// skills lists what Claude Code would find, plus the skill folders of the
// known repositories. Links are followed, so each skill appears once.
func (a *App) skills() []Skill {
	root := a.st.settings().Root
	seen := map[string]bool{}
	out := []Skill{}
	dirs, repos := []string{filepath.Join(root, ".claude/skills"), filepath.Join(a.home, ".claude/skills")}, a.skillRepos()
	for _, r := range repos {
		dirs = append(dirs, filepath.Join(root, r, "skills"))
	}
	for i, dir := range dirs {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			n := e.Name()
			if strings.HasPrefix(n, ".") || n == "synced" {
				continue
			}
			real, err := filepath.EvalSymlinks(filepath.Join(dir, n))
			if err != nil || !exists(filepath.Join(real, "SKILL.md")) {
				continue
			}
			s := Skill{Path: real, Linked: i < 2, entry: filepath.Join(dir, n)}
			for _, repo := range repos {
				if strings.HasPrefix(real, filepath.Join(root, repo)+"/") {
					s.Repo = repo
				}
			}
			if strings.HasPrefix(real, filepath.Join(a.dir, "skill-repos")+"/") {
				s.Repo = "added"
			}
			s.Own = s.Repo == ""
			s.Name, s.UI = n, strings.HasSuffix(n, "review-ui")
			if c := filepath.Join(a.copies(), s.Repo, filepath.Base(real)); s.Repo != "" && s.Repo != "added" && exists(filepath.Join(c, "SKILL.md")) {
				s.Path, s.Copy = c, true
			}
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			s.Desc, s.Uses = frontmatter(s.Path, "description"), skillUses(s.Path, s.Name)
			s.Where, s.Delete = a.short(s.Path), a.howToDelete(s)
			a.mu.Lock()
			s.Update = a.updates[s.Name]
			a.mu.Unlock()
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Own && !out[j].Own })
	return out
}

func (a *App) skill(name string) (Skill, error) {
	for _, s := range a.skills() {
		if s.Name == name {
			return s, nil
		}
	}
	return Skill{}, fmt.Errorf("skill %s was not found", name)
}

func frontmatter(dir, key string) string {
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	val, on := []string{}, false
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		if on {
			if l != "" && (l[0] == ' ' || l[0] == '\t') {
				val = append(val, strings.TrimSpace(l))
				continue
			}
			break
		}
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			on = true
			if v = strings.Trim(strings.TrimSpace(v), `"'`); v != "" && !blockRe.MatchString(v) {
				val = append(val, v)
			}
		}
	}
	return strings.Join(val, " ")
}

func (a *App) saveSkill(name, text string) error {
	s, err := a.skill(name)
	if err != nil {
		return err
	}
	if frontmatterMissing(text) {
		return errors.New("keep the first lines between --- with name and description, or Claude will not find the skill")
	}
	f := filepath.Join(s.Path, "SKILL.md")
	old, err := os.ReadFile(f)
	if err != nil {
		return err
	}
	if string(old) == text {
		return nil
	}
	bak := filepath.Join(a.dir, "skill-backups")
	if err := os.MkdirAll(bak, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(bak, name+".md"), old, 0o600); err != nil {
		return err
	}
	return os.WriteFile(f, []byte(text), 0o644)
}

func frontmatterMissing(t string) bool {
	return !headRe.MatchString(t) || !strings.Contains(t, "description:")
}

var gitURL = regexp.MustCompile(`^(https://[\w.-]+/[\w./~-]+|git@[\w.-]+:[\w./~-]+)$`)

// addSkill makes a skill available to Claude the way you do it by hand: a
// folder or a link in ~/.claude/skills.
func (a *App) addSkill(from, name, src string) error {
	if from == "new" {
		if src == "" {
			return errors.New("say what the skill should do")
		}
		return a.saveNewSkill(name, plainSkill(name, src))
	}
	if !nameRe.MatchString(name) {
		return errors.New("use letters, numbers and dashes for the skill name")
	}
	dst := filepath.Join(a.home, ".claude/skills", name)
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("you already have a skill named %s", name)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	switch from {
	case "git":
		if !gitURL.MatchString(src) {
			return errors.New("enter a repository link that starts with https:// or git@")
		}
		to := filepath.Join(a.dir, "skill-repos", name)
		if exists(to) {
			return fmt.Errorf("%s already exists; choose another name", to)
		}
		if _, err := git("", "clone", "--depth", "1", "--quiet", "--", src, to); err != nil {
			return err
		}
		src = to
		if !exists(filepath.Join(src, "SKILL.md")) {
			for _, try := range []string{name, filepath.Join("skills", name), filepath.Join(".claude/skills", name)} {
				if exists(filepath.Join(to, try, "SKILL.md")) {
					src = filepath.Join(to, try)
				}
			}
		}
		if !exists(filepath.Join(src, "SKILL.md")) {
			_ = os.RemoveAll(to)
			return fmt.Errorf("that repository has no skill named %s", name)
		}
	case "folder":
		if strings.HasPrefix(src, "~/") {
			src = filepath.Join(a.home, src[2:])
		}
		if !filepath.IsAbs(src) || !exists(filepath.Join(src, "SKILL.md")) {
			return errors.New("that folder has no SKILL.md file")
		}
	default:
		return errors.New("choose where the skill comes from")
	}
	return os.Symlink(src, dst)
}

// skillSources: where the shared skills are published.
func (a *App) skillSource(repo string) (dir, url string, err error) {
	dir = filepath.Join(a.st.settings().Root, repo)
	if repo == "community" {
		return dir, sshURL("community"), nil
	}
	u, err := git(dir, "remote", "get-url", "origin")
	if m := githubRe.FindStringSubmatch(u); m != nil {
		return dir, "git@github.com:" + m[1] + ".git", err
	}
	return dir, u, err
}

// checkSkills compares each shared skill with master of its repository.
func (a *App) checkSkills() error {
	var last error
	list := a.skills()
	for _, repo := range a.skillRepos() {
		dir, url, err := a.skillSource(repo)
		if err != nil || !exists(dir) {
			continue
		}
		l := a.repoLock(repo)
		l.Lock()
		_, err = git(dir, "fetch", "--no-tags", "--quiet", "--no-write-fetch-head", url, "+refs/heads/master:refs/worklens/skills")
		l.Unlock()
		if err != nil {
			last = fmt.Errorf("could not check the %s skills: %w", repo, err)
			continue
		}
		for _, s := range list {
			if s.Repo != repo {
				continue
			}
			want, err := git(dir, "rev-parse", "refs/worklens/skills:skills/"+filepath.Base(s.Path))
			have := ""
			if s.Copy {
				b, _ := os.ReadFile(filepath.Join(a.copies(), repo, "."+filepath.Base(s.Path)))
				have = string(b)
			} else {
				have, _ = git(dir, "rev-parse", "HEAD:skills/"+filepath.Base(s.Path))
			}
			a.mu.Lock()
			a.updates[s.Name] = err == nil && want != have
			a.mu.Unlock()
		}
	}
	a.changed()
	return last
}

// updateSkills writes the newest shared skills into WorkLens' own folder, so
// neither your checked out branch nor your files change.
func (a *App) updateSkills(only string) error {
	for _, s := range a.skills() {
		if !s.Update || (only != "" && s.Name != only) {
			continue
		}
		dir, _, err := a.skillSource(s.Repo)
		if err != nil {
			return err
		}
		base := filepath.Base(s.Path)
		tree, err := git(dir, "rev-parse", "refs/worklens/skills:skills/"+base)
		if err != nil {
			return err
		}
		parent := filepath.Join(a.copies(), s.Repo)
		tmp := filepath.Join(parent, ".new-"+base)
		_ = os.RemoveAll(tmp)
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return err
		}
		tar := tmp + ".tar"
		if _, err := git(dir, "archive", "--format=tar", "-o", tar, tree); err != nil {
			return err
		}
		if _, err := run(waitShort, "", "tar", "-xf", tar, "-C", tmp); err != nil {
			return err
		}
		_ = os.Remove(tar)
		old := filepath.Join(parent, ".old-"+base) // keep the replaced copy, in case you edited it
		_ = os.RemoveAll(old)
		if exists(filepath.Join(parent, base)) {
			if err := os.Rename(filepath.Join(parent, base), old); err != nil {
				return err
			}
		}
		if err := os.Rename(tmp, filepath.Join(parent, base)); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(parent, "."+base), []byte(tree), 0o644); err != nil {
			return err
		}
		a.mu.Lock()
		a.updates[s.Name] = false
		a.mu.Unlock()
	}
	a.changed()
	return nil
}
