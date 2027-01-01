package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		x, y string
		want bool
	}{{"1.1.0", "1.0.0", true}, {"1.0.10", "1.0.9", true}, {"2.0.0", "1.9.9", true}, {"1.0.0", "1.0.0", false}, {"1.0.0", "1.1.0", false}, {"", "1.0.0", false}, {"1.1", "1.0.0", false}, {"1.1.0;x", "1.0.0", false}} {
		if newer(c.x, c.y) != c.want {
			t.Errorf("newer(%q, %q)", c.x, c.y)
		}
	}
	got := plainNotes("**To install, download `worklens_amd64.deb`.** The source code files are only for developers.\n## What's new\r\n- **Fast** `list`\r\n* See [this](https://x.y)\n\nPlain\n**Full Changelog**: https://x")
	if strings.Join(got, "|") != "Fast list|See this|Plain" {
		t.Errorf("notes %q", got)
	}
}

func TestUpdate(t *testing.T) {
	l := newLab(t)
	a := l.a
	tmp := filepath.Dir(l.root)
	up, dir := tmp+"/up", tmp+"/WorkLens"
	old := updateFrom
	updateFrom = up
	t.Cleanup(func() { updateFrom = old })
	release := func(tag, version, build string) {
		l.write(up+"/VERSION", version+"\n")
		l.write(up+"/build.sh", "#!/bin/sh\n"+build+"\n")
		l.ok(os.Chmod(up+"/build.sh", 0o755))
		l.git(up, "add", "-A")
		l.git(up, "commit", "--quiet", "--allow-empty", "-m", tag)
		l.git(up, "tag", tag)
	}
	build := `mkdir -p bin; printf '#!/bin/sh\necho %s\n' "$(cat VERSION)" > bin/new; chmod +x bin/new; mv bin/new bin/worklens; echo built`
	l.git(tmp, "init", "--quiet", up)
	l.write(up+"/hooks/post-merge", "#!/bin/sh\ntouch "+tmp+"/hook-ran\n")
	l.ok(os.Chmod(up+"/hooks/post-merge", 0o755))
	release("v1.0.0", "1.0.0", build)
	l.git(tmp, "clone", "--quiet", up, dir)
	l.write(dir+"/bin/worklens", "old")
	a.exe, a.files.Version = dir+"/bin/worklens", "1.0.0"
	release("v1.1.0", "1.1.0", build)
	last := func(v string) {
		l.ok(a.st.edit(func(s *State) error { s.Update.Last.Version = v; return nil }))
	}
	try := func() *upgrade {
		t.Helper()
		l.ok(a.startUpdate())
		for range 200 {
			a.mu.Lock()
			busy, u := a.stopUp != nil, *a.up
			a.mu.Unlock()
			if !busy {
				return &u
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("the update did not end")
		return nil
	}
	failed := func(u *upgrade, step int, words string) {
		t.Helper()
		if u.Step != step || !strings.Contains(u.Error, words) || l.read(a.exe) != "old" {
			t.Errorf("got %+v, want step %d with %q", u, step, words)
		}
	}

	if a.startUpdate() == nil {
		t.Error("started without a new version")
	}
	for v, big := range map[string]bool{"1.0.1": false, "1.1.0": false, "2.0.0": true, "10.0.0": true} {
		if m := a.updateState(Update{Last: Release{Version: v}}); m["next"] != v || m["big"] != big {
			t.Errorf("%s: %v", v, m)
		}
	}
	last("1.1.0")
	// changed files are never touched
	l.write(dir+"/VERSION", "mine")
	if why, cmds := a.byHand("1.1.0"); why != "changed" || !strings.HasPrefix(cmds, "cd ~/WorkLens\n") || a.startUpdate() == nil {
		t.Errorf("changed folder: %q %q", why, cmds)
	}
	l.git(dir, "checkout", "--quiet", "VERSION")
	// commits of your own are not in the release
	head := l.git(dir, "rev-parse", "HEAD")
	l.git(dir, "commit", "--quiet", "--allow-empty", "-m", "mine")
	failed(try(), 0, "commits of its own")
	l.git(dir, "reset", "--quiet", "--hard", head)
	// a release with a forgotten number, and one that does not build
	release("v1.2.0", "1.1.0", build)
	last("1.2.0")
	failed(try(), 0, "VERSION file")
	if l.git(dir, "rev-parse", "HEAD") != head {
		t.Error("the folder moved")
	}
	release("v1.3.0", "1.3.0", "echo oops; exit 1")
	last("1.3.0")
	u := try()
	failed(u, 1, "did not work")
	if !strings.Contains(u.Log, "oops") {
		t.Errorf("log %q", u.Log)
	}
	// and a good one after that
	release("v1.4.0", "1.4.0", build)
	last("1.4.0")
	if u = try(); u.Step != 3 || u.Error != "" || strings.TrimSpace(l.git(dir, "show", "HEAD:VERSION")) != "1.4.0" {
		t.Errorf("good one: %+v", u)
	}
	if m := a.updateState(a.st.update()); m["ready"] != "1.4.0" || m["next"] != "" {
		t.Errorf("state %v", m)
	}
	if a.startUpdate() == nil {
		t.Error("installed it twice")
	}
	a.exe = tmp + "/elsewhere/worklens"
	if why, _ := a.byHand("1.4.0"); why != "folder" {
		t.Errorf("no folder: %q", why)
	}
}
