package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// What has to be right before Claude can start: it is installed, its sandbox
// works or you chose to go without, and you are signed in.

// needs is an error that the page answers with a popup. In places without one
// its words are shown.
type needs struct{ code, text string }

func (e needs) Error() string { return e.code }

var (
	errGone    = needs{"claude-gone", "Claude Code is not installed. Run: curl -fsSL https://claude.ai/install.sh | bash"}
	errBlocked = needs{"claude-box-blocked", "Ubuntu blocks the sandbox that Claude runs in. Open Claude in the Terminal tab to see how to fix it"}
	errNoBwrap = needs{"claude-box-missing", "the sandbox that Claude runs in is not installed. Run: sudo apt install bubblewrap"}
	errSignIn  = errors.New("sign in to Claude first, in the Terminal tab")
)

// plainErr gives the words of an error that no popup answers.
func plainErr(err error) string {
	var n needs
	if errors.As(err, &n) {
		return n.text
	}
	return err.Error()
}

func (a *App) claudeBin() string { return filepath.Join(a.home, ".local/bin/claude") }

// tryBox starts an empty sandbox of the same kind as Claude's.
func (a *App) tryBox() error {
	var err error
	if _, e := exec.LookPath("bwrap"); e != nil {
		err = errNoBwrap
	} else if _, e := run(10*time.Second, "", "bwrap", "--unshare-all", "--die-with-parent", "--ro-bind", "/", "/", "--proc", "/proc", "--dev", "/dev", "true"); e != nil {
		err = errBlocked
	}
	a.mu.Lock()
	a.boxErr = err
	a.mu.Unlock()
	return err
}

func (a *App) boxWhy() error { a.mu.Lock(); defer a.mu.Unlock(); return a.boxErr }

// bareNow tells whether the next Claude would run without the sandbox: only
// when it does not work here and you chose that.
func (a *App) bareNow() bool {
	keep := a.st.settings().NoBox
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.boxErr != nil && (a.noBox || keep)
}

// setNoBox is your choice in the popup, for now or for always.
func (a *App) setNoBox(keep bool) error {
	a.mu.Lock()
	a.noBox = true
	a.mu.Unlock()
	err := a.st.edit(func(s *State) error { s.Settings.NoBox = keep; return nil })
	a.changed()
	return err
}

// canClaude tells what is missing before Claude can start.
func (a *App) canClaude() error {
	if !exists(a.claudeBin()) {
		return errGone
	}
	if err := a.tryBox(); err != nil && !a.bareNow() {
		return err
	}
	return nil
}

// signedIn asks Claude Code itself, because there are many ways to sign in.
func (a *App) signedIn() bool {
	if !exists(filepath.Join(a.home, ".claude.json")) {
		return false
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	out, _ := exec.CommandContext(ctx, a.claudeBin(), "auth", "status").Output()
	var s struct{ LoggedIn *bool }
	if json.Unmarshal(out, &s) == nil && s.LoggedIn != nil {
		return *s.LoggedIn
	}
	return true // a version that cannot tell: Claude itself asks when it has to
}

// welcomed tells whether you went through Claude's first screens.
func (a *App) welcomed() bool {
	var s struct{ HasCompletedOnboarding bool }
	b, _ := os.ReadFile(filepath.Join(a.home, ".claude.json"))
	return json.Unmarshal(b, &s) == nil && s.HasCompletedOnboarding
}

// signIn opens Claude's own sign in where the review's Claude will be, and calls
// then when you are through. It runs outside the sandbox, which only has a
// copy of Claude's account file, and has nothing of the review.
func (a *App) signIn(name string, then func() error) error {
	dir := filepath.Join(a.dir, "run", "login")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cmd := exec.Command(a.claudeBin())
	if a.welcomed() {
		cmd.Args = append(cmd.Args, "auth", "login") // it ends by itself
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	t, err := a.terms.start(name+"/claude", cmd, nil)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.login = true
	t.mu.Unlock()
	go func() {
		for over := false; ; {
			select {
			case <-t.done:
				over = true
			case <-time.After(loginWait):
			}
			if a.welcomed() && a.signedIn() {
				break
			}
			if over {
				a.dropRun(name)
				a.notBusy(name)
				a.send("error", "you are not signed in to Claude, so it did not start")
				a.changed()
				return
			}
		}
		t.kill()
		if _, err := a.st.review(name); err != nil { // removed meanwhile
			return
		}
		a.mu.Lock()
		if r := a.runs[name]; r != nil {
			r.At = time.Now().UnixMilli()
		}
		a.mu.Unlock()
		if err := safely(then); err != nil {
			a.dropRun(name)
			a.notBusy(name)
			a.send("error", plainErr(err))
		}
		a.changed()
	}()
	a.changed()
	return nil
}

var loginWait = time.Second

// signingIn tells whether the open terminal is the sign in.
func (t *Term) signingIn() bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.login && !t.exited
}

func (t *Term) isBare() bool { t.mu.Lock(); defer t.mu.Unlock(); return t.bare }

// outside changes the places that Claude has in the sandbox to the real ones.
func (a *App) outside(name string) func(string) string {
	root, out := a.st.settings().Root, a.outDir(name)
	places := regexp.MustCompile(regexp.QuoteMeta(root) + `/(base/)?([\w.-]+)`)
	return func(s string) string {
		s = places.ReplaceAllStringFunc(s, func(p string) string {
			m := places.FindStringSubmatch(p)
			at := strings.TrimRight(m[2], ".") // the end of a sentence
			rest := m[2][len(at):]
			if m[1] == "" && at == outName {
				return out + rest
			}
			if real := filepath.Join(a.reviewDir(name), m[1], at); idx(at) < len(repoNames()) && exists(real) {
				return real + rest
			}
			return p
		})
		for _, tool := range []string{"Write", "Edit"} { // a rule with one slash would start at the folder of the settings
			s = strings.ReplaceAll(s, tool+"(./"+outName+"/", tool+"(/"+out+"/")
		}
		return strings.ReplaceAll(s, "./"+outName, out)
	}
}

// bare is the command for Claude without the sandbox: in the folder of the
// review, with your own rights. Claude still asks before it changes or runs
// something, and always before a commit or push.
func (a *App) bare(rev *Review, claude []string) (*exec.Cmd, func(), error) {
	tmp, err := os.MkdirTemp(filepath.Join(a.dir, "run"), "bare-")
	if err != nil {
		return nil, nil, err
	}
	done := func() { _ = os.RemoveAll(tmp) }
	fail := func(err error) (*exec.Cmd, func(), error) { done(); return nil, nil, err }
	out := a.outDir(rev.Name)
	if err := os.MkdirAll(a.outputs(rev.Name), 0o755); err != nil {
		return fail(err)
	}
	// skills that Claude would not find by itself from here
	skills := filepath.Join(tmp, ".claude/skills")
	if err := os.MkdirAll(skills, 0o700); err != nil {
		return fail(err)
	}
	for _, s := range a.skills() {
		if !exists(filepath.Join(a.home, ".claude/skills", s.Name)) {
			_ = os.Symlink(s.Path, filepath.Join(skills, filepath.Base(s.Name)))
		}
	}
	dir := a.reviewDir(rev.Name)
	if !exists(dir) { // a new skill has no code
		dir = out
	}
	if err := a.shareTalks(rev.Name, dir); err != nil {
		return fail(err)
	}
	real := a.outside(rev.Name)
	args := []string{"--add-dir", out, tmp}
	for i, x := range claude[1:] {
		x = real(x)
		switch claude[i] {
		case "--append-system-prompt":
			x = strings.Replace(x, ", in a sandbox.", ".", 1)
		case "--settings":
			ask, _ := json.Marshal([]string{"Bash(git commit)", "Bash(git commit *)", "Bash(git * commit *)", "Bash(git push)", "Bash(git push *)", "Bash(git * push *)"})
			x = `{"permissions":{"ask":` + string(ask) + `},` + strings.TrimPrefix(x, "{")
		}
		args = append(args, x)
	}
	cmd := exec.Command(a.claudeBin(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	return cmd, done, nil
}

var notWord = regexp.MustCompile(`[^A-Za-z0-9]`)

// talkLink is where Claude keeps the conversations of a folder.
func (a *App) talkLink(dir string) string {
	return filepath.Join(a.home, ".claude/projects", notWord.ReplaceAllString(dir, "-"))
}

// shareTalks keeps the conversations with the review, so that Claude can go on
// with them in the sandbox and without it, and they go when the review goes.
func (a *App) shareTalks(name, dir string) error {
	to := filepath.Join(a.talks(name), "projects", notWord.ReplaceAllString(a.st.settings().Root, "-"))
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	at := a.talkLink(dir)
	if _, err := os.Lstat(at); err == nil { // it is there, or you used Claude in that folder before
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		return err
	}
	return os.Symlink(to, at)
}

func (a *App) dropTalks(name string) {
	for _, dir := range []string{a.reviewDir(name), a.outDir(name)} {
		at := a.talkLink(dir)
		if to, err := os.Readlink(at); err == nil && strings.HasPrefix(to, a.talks(name)+"/") {
			_ = os.Remove(at)
		}
	}
}
