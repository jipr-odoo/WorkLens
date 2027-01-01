package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// No test shows notifications on your desktop or changes your clipboard.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "worklens-test-")
	if err != nil {
		panic(err)
	}
	for _, n := range []string{"notify-send", "xclip", "wl-copy"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			panic(err)
		}
	}
	_ = os.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	_ = os.Setenv("XDG_SESSION_TYPE", "x11")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// stubs puts small scripts first in the PATH. They find their folder in $STUB.
func stubs(t *testing.T, m map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, s := range m {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"+s+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("STUB", dir)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 400 {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("waited too long: " + what)
}

// fakeClaude signs in with "auth login" and writes down how it was started.
const fakeClaude = `#!/bin/sh
case "$1 $2" in
"auth status") [ -e "$HOME/signed" ] && echo '{"loggedIn": true}' || { echo '{"loggedIn": false}'; exit 1; };;
"auth login") echo sign in here; read x; [ "$x" = yes ] && touch "$HOME/signed";;
*) pwd > "$HOME/started"; for x in "$@"; do printf '%s\n--\n' "$x"; done >> "$HOME/started"; while read x; do echo "$x" >> "$HOME/heard"; done;;
esac
`

func TestStart(t *testing.T) {
	old := loginWait
	loginWait = 20 * time.Millisecond
	t.Cleanup(func() { loginWait = old })
	bin := stubs(t, map[string]string{"bwrap": `exit 1`})
	l := newLab(t).task(NewTask{Title: "Sample", Spec: "x", Branch: "19.0-sample", Base: "master"})
	a, name := l.a, l.name
	t.Cleanup(a.Shutdown)
	home := a.home
	code := func(err error) string {
		var n needs
		_ = errors.As(err, &n)
		return n.code
	}
	if err := a.tell(name, "hello", false); code(err) != "claude-gone" || !strings.Contains(plainErr(err), "install.sh") {
		t.Errorf("without Claude: %v", err)
	}
	l.write(home+"/.local/bin/claude", fakeClaude)
	l.ok(os.Chmod(home+"/.local/bin/claude", 0o755))
	l.write(home+"/.claude.json", `{"hasCompletedOnboarding": true}`)
	if err := a.tell(name, "hello", false); code(err) != "claude-box-blocked" {
		t.Errorf("blocked: %v", err)
	}
	if a.openTerm(name) != nil || exists(home+"/started") {
		t.Error("Claude started without the sandbox, and nobody chose that")
	}
	// your choice, then the sign in, then Claude
	l.ok(a.setNoBox(false))
	l.ok(a.tell(name, "Read ./worklens-out/files/a.png in "+l.root+"/community.", false))
	rev, err := a.st.review(name)
	l.ok(err)
	if v := a.view(rev); !v.Login || v.Claude != "login" {
		t.Errorf("no sign in: %+v", v.Claude)
	}
	if err := a.tell(name, "more", false); !errors.Is(err, errSignIn) {
		t.Errorf("a message reached the sign in: %v", err)
	}
	if exists(home + "/started") {
		t.Error("started before the sign in")
	}
	_, _ = a.openTerm(name).f.WriteString("yes\r")
	until(t, "Claude after the sign in", func() bool { return exists(home+"/started") && strings.Contains(l.read(home+"/started"), "a.png") })
	got, out, wt := l.read(home+"/started"), a.outDir(name), a.wt(name, "community")
	if !strings.HasPrefix(got, a.reviewDir(name)+"\n") || !strings.Contains(got, "Read "+out+"/files/a.png in "+wt+".\n") || !strings.Contains(got, "Write(/"+out+"/**)") || !strings.Contains(got, "git -C "+wt+" diff") {
		t.Errorf("wrong places:\n%s", got)
	}
	if strings.Contains(got, l.root+"/community") || strings.Contains(got, "worklens-out") || strings.Contains(got, "in a sandbox") || strings.Contains(got, "dangerously") {
		t.Errorf("places of the sandbox are left:\n%s", got)
	}
	if !strings.Contains(got, `"ask":["Bash(git commit)"`) || !strings.Contains(got, `"hooks":`) {
		t.Error("the settings are not complete")
	}
	if v := a.view(rev); !v.Bare || v.Login {
		t.Errorf("the page does not say that there is no sandbox: %+v", v)
	}
	until(t, "the open terminal", func() bool { return a.openTerm(name) != nil })
	a.setClaudeState(name, "idle")
	l.ok(a.tell(name, "Look in ./worklens-out/files", false))
	until(t, "the message", func() bool {
		return exists(home+"/heard") && strings.Contains(l.read(home+"/heard"), "Look in "+out+"/files")
	})
	link := a.talkLink(a.reviewDir(name))
	if to, _ := os.Readlink(link); !strings.HasPrefix(to, a.talks(name)) {
		t.Errorf("conversations are at %q", to)
	}
	// when the sandbox works again it is used, also after Remember my choice
	l.ok(a.setNoBox(true))
	l.write(bin+"/bwrap", "#!/bin/sh\nexit 0\n")
	l.ok(a.canClaude())
	if a.bareNow() {
		t.Error("the sandbox works, but it is not used")
	}
	l.write(bin+"/bwrap", "#!/bin/sh\nexit 1\n")
	if a.canClaude() != nil || !a.bareNow() {
		t.Error("the choice was not remembered")
	}
	a.stopClaude(name)
	a.dropTalks(name)
	if _, err := os.Lstat(link); err == nil {
		t.Error("the link to the conversations is still there")
	}
}

func TestSignInStopped(t *testing.T) {
	old := loginWait
	loginWait = 20 * time.Millisecond
	t.Cleanup(func() { loginWait = old })
	stubs(t, map[string]string{"bwrap": `exit 0`})
	a, err := New(t.TempDir(), t.TempDir(), Port, Files{Extension: os.DirFS(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(a.home+"/.local/bin", 0o755)
	_ = os.WriteFile(a.claudeBin(), []byte(fakeClaude), 0o755)
	_ = os.WriteFile(a.home+"/.claude.json", []byte(`{"hasCompletedOnboarding": true}`), 0o600)
	t.Setenv("HOME", a.home)
	_ = a.st.edit(func(s *State) error {
		s.Reviews = append(s.Reviews, &Review{Name: "r", Findings: []*Finding{{ID: "a", Busy: "ask"}}})
		return nil
	})
	a.beginRun("r", false)
	if err := a.signIn("r", func() error { t.Error("it went on"); return nil }); err != nil {
		t.Fatal(err)
	}
	if r, _ := a.runNow("r"); r == nil || r.State != "login" {
		t.Errorf("run %+v", r)
	}
	a.stopClaude("r")
	until(t, "the end", func() bool {
		r, _ := a.st.review("r")
		x, _ := a.runNow("r")
		return x == nil && r.Findings[0].Busy == ""
	})
}

func TestNumbers(t *testing.T) {
	r := &Review{Findings: []*Finding{{ID: "a", Repo: "community", Title: "A", Status: "open", Run: 1}, {ID: "b", Repo: "community", Title: "B", Status: "open", Run: 1}, {ID: "c", Repo: "community", Title: "C", Status: "dismissed", Run: 1}}, Runs: []Run{{}}}
	nums := func() (out []string) {
		for _, f := range r.Findings {
			out = append(out, f.Title+string(rune('0'+f.Num)))
		}
		slices.Sort(out)
		return
	}
	r.fill()
	if got := nums(); !slices.Equal(got, []string{"A1", "B2", "C3"}) {
		t.Errorf("first %v", got)
	}
	r.NewRun = true
	settle(r, []*Finding{{Repo: "community", Title: "D", Status: "open"}, {ID: "b", Repo: "community", Title: "B2", Status: "open"}}, []verdict{{ID: "a", State: "solved"}}, nil)
	if got := nums(); !slices.Equal(got, []string{"A1", "B22", "C3", "D4"}) {
		t.Errorf("second %v", got)
	}
	r.Findings = r.Findings[1:2] // a number never comes back
	r.Findings = append(r.Findings, &Finding{Title: "E"})
	if r.number(); r.Findings[1].Num != 5 {
		t.Errorf("used again: %d", r.Findings[1].Num)
	}
}

func TestNotify(t *testing.T) {
	bin := stubs(t, map[string]string{"notify-send": `printf '%s\n' "$@" >> "$STUB/args"; [ -e "$STUB/old" ] && [ "$5" = -A ] && exit 1; echo default`})
	a, err := New(t.TempDir(), t.TempDir(), Port, Files{Extension: os.DirFS(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	shown, c := make(chan bool, 9), make(chan string, 9)
	a.Show = func() { shown <- true }
	a.subs[c] = true
	a.notify("T", "--text", "r", "f:abc")
	<-shown
	if m := <-c; !strings.Contains(m, `"goto"`) || !strings.Contains(m, `"r f:abc"`) {
		t.Errorf("sent %s", m)
	}
	_ = os.WriteFile(bin+"/old", nil, 0o600) // a version without clicks still shows it
	_ = os.Remove(bin + "/args")
	a.notify("T", "x", "r", "")
	until(t, "the plain one", func() bool { b, _ := os.ReadFile(bin + "/args"); return strings.Count(string(b), "WorkLens") == 2 })
}
