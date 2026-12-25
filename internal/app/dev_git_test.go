package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// Everything here runs on small repositories in a temporary folder.
type lab struct {
	*testing.T
	a    *App
	root string
	name string
}

func (l lab) git(dir string, args ...string) string {
	l.Helper()
	out, err := git(dir, args...)
	if err != nil {
		l.Fatalf("git %v: %v", args, err)
	}
	return out
}
func (l lab) write(file, text string) {
	l.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		l.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		l.Fatal(err)
	}
}
func (l lab) read(file string) string { b, _ := os.ReadFile(file); return string(b) }
func (l lab) ok(err error) {
	l.Helper()
	if err != nil {
		l.Fatal(err)
	}
}
func (l lab) wt(repo string) string { return l.a.wt(l.name, repo) }
func (l lab) subjects(repo string) string {
	return strings.ReplaceAll(l.git(l.wt(repo), "log", "--reverse", "--format=%s", "refs/worklens/base/master..HEAD"), "\n", "|")
}

const lines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\n"

func newLab(t *testing.T) lab {
	tmp := t.TempDir()
	l := lab{T: t, root: filepath.Join(tmp, "odoo")}
	l.write(tmp+"/gitconfig", "[user]\nname=T\nemail=t@example.com\n[init]\ndefaultBranch=master\n[core]\nhooksPath=hooks\n")
	t.Setenv("GIT_CONFIG_GLOBAL", tmp+"/gitconfig")
	t.Setenv("HOME", tmp)
	old := gitHost
	gitHost = tmp + "/remote/"
	t.Cleanup(func() { gitHost = old })
	for repo, slug := range map[string]string{"community": "odoo", "enterprise": "enterprise", "upgrade": "upgrade"} {
		up, dir := gitHost+"odoo/"+slug+".git", filepath.Join(l.root, repo)
		l.git(tmp, "init", "--quiet", "--bare", up)
		l.git(tmp, "init", "--quiet", "--bare", gitHost+"odoo-dev/"+slug+".git")
		l.git(tmp, "clone", "--quiet", up, dir)
		l.write(dir+"/addons/pos/__manifest__.py", "{}")
		l.write(dir+"/addons/pos/a.txt", lines)
		l.write(dir+"/hooks/post-checkout", "#!/bin/sh\ntouch "+tmp+"/hook-ran\n")
		l.ok(os.Chmod(dir+"/hooks/post-checkout", 0o755))
		l.git(dir, "add", "-A")
		l.git(dir, "commit", "--quiet", "-m", "start")
		l.up(repo)
		l.git(dir, "remote", "add", "odoo-dev", gitHost+"odoo-dev/"+slug+".git")
	}
	a, err := New(tmp, filepath.Join(tmp, "data"), Port, Files{Extension: fstest.MapFS{}})
	l.ok(err)
	l.ok(a.st.edit(func(s *State) error { s.Settings.Root = l.root; return nil }))
	l.a = a
	t.Cleanup(func() {
		if exists(tmp + "/hook-ran") {
			t.Error("a git hook from the repository ran")
		}
	})
	return l
}

// up puts a checkout's commit on "GitHub"; the app itself refuses to push.
func (l lab) up(repo string) {
	l.Helper()
	dir := filepath.Join(l.root, repo)
	l.git(gitHost+"odoo/"+strings.Replace(repo, "community", "odoo", 1)+".git", "fetch", "--quiet", dir, "+HEAD:refs/heads/master")
}

func (l lab) task(in NewTask) lab {
	l.Helper()
	l.ok(l.a.checkTask(&in))
	n, err := l.a.createTask(in, func(string) {})
	l.ok(err)
	l.name = n
	return l
}

func TestTaskGit(t *testing.T) {
	l := newLab(t).task(NewTask{Title: "Split bill", Branch: "master-split", Base: "master", Spec: "x"})
	a, wt := l.a, l.wt("community")
	if hasRef(wt, "refs/heads/master-split") {
		t.Fatal("a branch was made without asking")
	}
	l.write(wt+"/addons/pos/a.txt", strings.Replace(lines, "one", "ONE", 1))
	l.write(wt+"/addons/pos/new.txt", "new\n")
	c := []Commiting{{"community", "new", "[IMP] pos: first\n\nwhy"}}
	v, err := a.commit(l.name, c, "")
	l.ok(err)
	if m, _ := v.(map[string]any); m == nil || hasRef(wt, "refs/heads/master-split") || l.subjects("community") != "" {
		t.Fatal("commit did not ask before making the branch:", v)
	}
	if _, err = a.commit(l.name, c, "master"); err == nil {
		t.Fatal("accepted the name of an Odoo version")
	}
	_, err = a.commit(l.name, c, "master-split-bill")
	l.ok(err)
	if b := l.git(wt, "branch", "--show-current"); b != "master-split-bill" || l.git(wt, "status", "--porcelain") != "" {
		t.Fatal("branch", b, l.git(wt, "status", "--porcelain"))
	}
	if b := l.git(l.wt("enterprise"), "branch", "--show-current"); b != "" {
		t.Fatal("made a branch in a repository without changes")
	}

	// second commit, then a change that belongs in the first one
	l.write(wt+"/addons/pos/a.txt", strings.Replace(l.read(wt+"/addons/pos/a.txt"), "nine", "NINE", 1))
	_, err = a.commit(l.name, []Commiting{{"community", "new", "second"}}, "")
	l.ok(err)
	l.write(wt+"/addons/pos/new.txt", "new\nmore\n")
	s, err := a.scan(l.name)
	l.ok(err)
	first := s["community"].Commits[0].Sha
	_, err = a.commit(l.name, []Commiting{{"community", first, "[IMP] pos: better\n\nwhy"}}, "")
	l.ok(err)
	if got := l.subjects("community"); got != "[IMP] pos: better|second" {
		t.Fatal(got)
	}
	if got := l.git(wt, "show", "HEAD^:addons/pos/new.txt"); got != "new\nmore" || l.git(wt, "status", "--porcelain") != "" {
		t.Fatal("not in the first commit:", got)
	}

	// a change that does not fit: nothing may move
	l.write(wt+"/addons/pos/a.txt", strings.Replace(l.read(wt+"/addons/pos/a.txt"), "NINE", "ninety", 1))
	head := l.git(wt, "rev-parse", "HEAD")
	s, _ = a.scan(l.name)
	if _, err = a.commit(l.name, []Commiting{{"community", s["community"].Commits[0].Sha, "x"}}, ""); err != errFit {
		t.Fatal("expected no fit, got", err)
	}
	if l.git(wt, "rev-parse", "HEAD") != head || !strings.Contains(l.read(wt+"/addons/pos/a.txt"), "ninety") {
		t.Fatal("something moved")
	}
	// amend the last commit, change a message, merge two commits; open changes stay
	_, err = a.commit(l.name, []Commiting{{"community", s["community"].Commits[1].Sha, "second"}}, "")
	l.ok(err)
	l.write(wt+"/addons/pos/open.txt", "still open\n")
	s, _ = a.scan(l.name)
	l.ok(a.reword(l.name, "community", s["community"].Commits[0].Sha, "first again", false))
	s, _ = a.scan(l.name)
	l.ok(a.reword(l.name, "community", s["community"].Commits[1].Sha, "both", true))
	if got := l.subjects("community"); got != "both" || l.git(wt, "status", "--porcelain") != "?? addons/pos/open.txt" {
		t.Fatal(got, l.git(wt, "status", "--porcelain"))
	}

	// a push from outside is noticed, and an amend after it needs a lease
	s, _ = a.scan(l.name)
	pushed := s["community"].Commits[0].Sha
	l.git(gitHost+"odoo-dev/odoo.git", "fetch", "--quiet", wt, "+HEAD:refs/heads/master-split-bill")
	l.ok(a.pollDev())
	if s, _ = a.scan(l.name); !s["community"].Commits[0].Pushed || s["community"].Force {
		t.Fatalf("%+v", s["community"])
	}
	_, err = a.commit(l.name, []Commiting{{"community", pushed, "both"}}, "")
	l.ok(err)
	if s, _ = a.scan(l.name); s["community"].Commits[0].Pushed || !strings.Contains(s["community"].Push, "--force-with-lease=master-split-bill:"+pushed) {
		t.Fatalf("%+v", s["community"])
	}

	// discard: a changed file, a new one, and nothing outside the folder
	l.write(wt+"/addons/pos/a.txt", "broken")
	l.write(wt+"/deep/er/x.txt", "x")
	l.ok(a.discard(l.name, "community", "addons/pos/a.txt"))
	l.ok(a.discard(l.name, "community", "deep/er/x.txt"))
	if a.discard(l.name, "community", "../../../community/addons/pos/a.txt") == nil || exists(wt+"/deep") || l.git(wt, "status", "--porcelain") != "" {
		t.Fatal("discard")
	}

	// delete the task: the branch with its commit stays
	l.write(wt+"/addons/pos/a.txt", "open")
	if err := a.remove(l.name, false, true); err == nil || !strings.HasPrefix(err.Error(), "unsaved:") {
		t.Fatal(err)
	}
	main := filepath.Join(l.root, "community")
	l.ok(a.remove(l.name, true, true))
	if !hasRef(main, "refs/heads/master-split-bill") || exists(a.reviewDir(l.name)) || strings.Contains(l.git(main, "for-each-ref"), "refs/worklens") {
		t.Fatal("after deleting:", l.git(main, "for-each-ref"))
	}
	if l.git(main, "status", "--porcelain") != "" || l.git(main, "branch", "--show-current") != "master" {
		t.Fatal("your own checkout changed")
	}
	// and it can be continued
	l = l.task(NewTask{Title: "Again", Branch: "master-split-bill", Base: "master", Mine: true})
	if l.subjects("community") != "both" {
		t.Fatal(l.subjects("community"))
	}
	l.ok(a.remove(l.name, true, true))
	if !hasRef(main, "refs/heads/master-split-bill") {
		t.Fatal("your branch is gone")
	}
}

func TestTaskRebase(t *testing.T) {
	l := newLab(t).task(NewTask{Title: "Rebase", Branch: "master-rb", Base: "master", Spec: "x"})
	a, wt, main := l.a, l.wt("community"), filepath.Join(l.root, "community")
	f := wt + "/addons/pos/a.txt"
	l.write(f, strings.Replace(lines, "one", "ONE", 1))
	_, err := a.commit(l.name, []Commiting{{"community", "new", "mine"}}, "master-rb")
	l.ok(err)
	next := func(from, to string) {
		l.write(main+"/addons/pos/a.txt", strings.Replace(l.read(main+"/addons/pos/a.txt"), from, to, 1))
		l.git(main, "commit", "--quiet", "-am", "upstream "+to)
		l.up("community")
	}
	step := func(string) {}

	next("five", "FIVE")
	l.write(f, strings.Replace(l.read(f), "nine", "NINE", 1)) // open changes
	l.write(wt+"/note.txt", "n")
	msg, err := a.devRebase(l.name, step)
	l.ok(err)
	if got := l.read(f); !strings.Contains(got, "ONE") || !strings.Contains(got, "FIVE") || !strings.Contains(got, "NINE") || !exists(wt+"/note.txt") {
		t.Fatal(msg, got)
	}
	if l.subjects("community") != "mine" || !strings.Contains(l.git(wt, "status", "--porcelain"), "?? note.txt") {
		t.Fatal(l.subjects("community"), l.git(wt, "status", "--porcelain"))
	}

	// open changes that conflict: cancel gives everything back
	next("nine", "other")
	was := l.read(f)
	if _, err = a.devRebase(l.name, step); err == nil {
		t.Fatal("expected a conflict")
	}
	r, _ := a.st.review(l.name)
	if len(r.Dev.Conflict["community"]) != 1 {
		t.Fatal(r.Dev.Conflict)
	}
	if _, err = a.commit(l.name, []Commiting{{"community", "new", "x"}}, ""); err == nil {
		t.Fatal("committed during a rebase")
	}
	l.ok(a.devSettle(l.name, "community", true))
	if l.read(f) != was || l.subjects("community") != "mine" || !exists(wt+"/note.txt") {
		t.Fatal("cancel lost something", l.subjects("community"))
	}

	// solved in the terminal: the open changes are open again, also without the button
	_, _ = a.devRebase(l.name, step)
	l.write(f, "solved\n")
	l.git(wt, "add", "-A")
	l.git(wt, "rebase", "--continue")
	s, err := a.scan(l.name)
	l.ok(err)
	r, _ = a.st.review(l.name)
	if l.subjects("community") != "mine" || len(s["community"].Files) != 2 || len(r.Dev.Conflict) != 0 || s["community"].Behind != 0 {
		t.Fatalf("%s %+v %v", l.subjects("community"), s["community"], r.Dev.Conflict)
	}

	// deleting in the middle of a rebase leaves the branch clean
	next("two", "TWO")
	next("one", "UNO")
	_, err = a.devRebase(l.name, step)
	if err == nil {
		t.Fatal("expected a conflict")
	}
	l.ok(a.remove(l.name, true, true))
	if got := l.git(main, "log", "-1", "--format=%s", "master-rb"); got != "mine" {
		t.Fatal("branch ends with", got)
	}
}
