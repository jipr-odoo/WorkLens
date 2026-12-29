package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pr makes a review "r" of community PR 1, whose file and whose target branch have these texts.
func (l lab) pr(t *testing.T, mine, target string) {
	t.Helper()
	dir, up := filepath.Join(l.root, "community"), gitHost+"odoo/odoo.git"
	file := dir + "/addons/pos/a.txt"
	l.git(dir, "checkout", "--quiet", "-b", "change")
	l.write(file, mine)
	l.git(dir, "commit", "--quiet", "-am", "change")
	l.git(up, "fetch", "--quiet", dir, "+HEAD:refs/pull/1/head")
	l.git(dir, "checkout", "--quiet", "master")
	if target != lines {
		l.write(file, target)
		l.git(dir, "commit", "--quiet", "-am", "target")
		l.up("community")
	}
	rev := &Review{Name: "r", Base: "master", PRs: map[string]*PR{"community": {Num: 1, Base: "master", Branch: "change"}}}
	rev.fill()
	l.ok(l.a.fetchRefs(rev, "community"))
	p := rev.PRs["community"]
	l.git(dir, "worktree", "add", "--quiet", "-b", "worklens/r", l.a.wt("r", "community"), p.Head)
	p.Local = p.Head
	l.ok(l.a.st.edit(func(s *State) error { s.Reviews = append(s.Reviews, rev); return nil }))
}

func TestConflictsBeforeRebase(t *testing.T) {
	t.Setenv("PATH", noNotify(t))
	l := newLab(t)
	mine := strings.Replace(lines, "three", "mine", 1)
	l.pr(t, mine, lines)
	l.a.checkClash("r")
	get := func() *PR { r, err := l.a.st.review("r"); l.ok(err); return r.PRs["community"] }
	if p := get(); len(p.Clash) != 0 || p.Behind != 0 || p.ClashAt == "" {
		t.Fatalf("at first %+v", p)
	}
	// somebody changes the same line in the target branch: the timed check sees it
	dir := filepath.Join(l.root, "community")
	l.write(dir+"/addons/pos/a.txt", strings.Replace(lines, "three", "theirs", 1))
	l.git(dir, "commit", "--quiet", "-am", "target")
	l.up("community")
	_, err := l.a.poll()
	l.ok(err)
	p := get()
	if len(p.Clash) != 1 || p.Behind != 1 || p.Clash[0].Path != "addons/pos/a.txt" || strings.Join(p.Clash[0].Theirs, "|") != "theirs" || strings.Join(p.Clash[0].Ours, "|") != "mine" {
		t.Fatalf("after the change %+v", p)
	}
	if ok, _ := clean(l.a.wt("r", "community")); !ok || rebasing(l.a.wt("r", "community")) {
		t.Error("the check touched the folder")
	}
	// the developer pushes a solution: seen before you fetch it
	l.git(dir, "checkout", "--quiet", "change")
	l.git(dir, "reset", "--quiet", "--hard", "master")
	l.write(dir+"/addons/pos/a.txt", strings.Replace(lines, "three", "both", 1))
	l.git(dir, "commit", "--quiet", "-am", "solved")
	l.git(gitHost+"odoo/odoo.git", "fetch", "--quiet", dir, "+HEAD:refs/pull/1/head")
	_, err = l.a.poll()
	l.ok(err)
	if p = get(); len(p.Clash) != 0 || p.Incoming == "" {
		t.Errorf("after the solution %+v", p)
	}
	// closed: nothing to solve any more, and the review asks for attention again
	l.ok(l.a.st.editReview("r", func(r *Review) error {
		r.PRs["community"].Clash = []Clash{{Path: "x"}}
		r.PRs["community"].setState(prInfo{Closed: true})
		return nil
	}))
	if p = get(); len(p.Clash) != 0 || !p.Closed {
		t.Errorf("closed %+v", p)
	}
}

// noNotify is a PATH with everything but notify-send doing nothing.
func noNotify(t *testing.T) string {
	d := t.TempDir()
	_ = os.WriteFile(d+"/notify-send", []byte("#!/bin/sh\n"), 0o755)
	return d + ":" + os.Getenv("PATH")
}

func TestClashKinds(t *testing.T) {
	l := newLab(t)
	dir := filepath.Join(l.root, "enterprise")
	l.git(dir, "checkout", "--quiet", "-b", "x")
	l.git(dir, "rm", "--quiet", "addons/pos/a.txt")
	l.git(dir, "commit", "--quiet", "-m", "delete")
	l.git(dir, "checkout", "--quiet", "master")
	l.write(dir+"/addons/pos/a.txt", lines+"ten\n")
	l.git(dir, "commit", "--quiet", "-am", "change")
	c, err := clashes(dir, "master", "x")
	if err != nil || len(c) != 1 || c[0].Path != "addons/pos/a.txt" || len(c[0].Theirs)+len(c[0].Ours) != 0 {
		t.Errorf("deleted on one side: %+v, %v", c, err)
	}
	if _, err := clashes(dir, "master", "nothing-here"); err == nil {
		t.Error("an unknown commit is an error, not a conflict")
	}
	th, ou := clashLines("a\n<<<<<<< x\n1\n=======\n2\n3\n>>>>>>> y\nb\n<<<<<<< x\n=======\n4\n>>>>>>> y\n")
	if strings.Join(th, "|") != "1|..." || strings.Join(ou, "|") != "2|3|...|4" {
		t.Errorf("sides %q %q", th, ou)
	}
}

func TestSpace(t *testing.T) {
	l := newLab(t)
	l.pr(t, "x\n", lines)
	l.write(l.a.wt("r", "community")+"/big", strings.Repeat("x", 3<<20))
	z, err := l.a.space()
	l.ok(err)
	one := z["space"].(map[string]any)["r"].(map[string]any)
	if n := one["repos"].(map[string]int64)["community"]; n < 3<<20 || n > one["code"].(int64) || z["free"].(int64) <= 0 {
		t.Errorf("space %+v", z)
	}
}

func TestTaskConflictBeforeRebase(t *testing.T) {
	l := newLab(t)
	l = l.task(NewTask{Title: "Sample", Base: "master", Spec: "x", Branch: "master-sample"})
	wt := l.wt("community")
	l.git(wt, "checkout", "--quiet", "-b", "master-sample")
	l.write(wt+"/addons/pos/a.txt", strings.Replace(lines, "three", "mine", 1))
	l.git(wt, "commit", "--quiet", "-am", "mine")
	dir := filepath.Join(l.root, "community")
	l.write(dir+"/addons/pos/a.txt", strings.Replace(lines, "three", "theirs", 1))
	l.git(dir, "commit", "--quiet", "-am", "target")
	l.up("community")
	l.ok(l.a.fetchBase("community", "master"))
	for range 2 { // the second time from what is known
		s, err := l.a.scan(l.name)
		l.ok(err)
		if c := s["community"].Clash; len(c) != 1 || strings.Join(c[0].Ours, "") != "mine" || len(s["enterprise"].Clash) != 0 {
			t.Fatalf("scan %+v", s["community"])
		}
		l.write(wt+"/other.txt", "not committed")
	}
}
