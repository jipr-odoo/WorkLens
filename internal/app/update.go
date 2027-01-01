package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"worklens/internal/github"
)

// New versions of WorkLens itself. Only a release on GitHub counts, not every
// push. Updating gets that release into the folder WorkLens was built from and
// runs build.sh there, the same as you do by hand. For the .deb see update_deb.go.

const (
	sourceRepo = "jipr-odoo/WorkLens"
	sourcePage = "https://github.com/" + sourceRepo
)

// Only a test build changes this, when it is compiled.
var updateFrom = sourcePage + ".git"

type Release struct {
	Version string    `json:"version"`
	Date    time.Time `json:"date"`
	Notes   []string  `json:"notes"`
}

// Update is what is saved about it.
type Update struct {
	Last Release `json:"last"` // the newest release that was seen
	Told string  `json:"told"` // you closed the message about this version
	Off  bool    `json:"off"`  // no check by itself
}

// upgrade is an update that runs now, or the last one.
type upgrade struct {
	Version string `json:"version"`
	Step    int    `json:"step"` // 0 getting it, 1 building, 2 installing, 3 done
	Error   string `json:"error"`
	Log     string `json:"log"`
	File    string `json:"file"` // the downloaded .deb
}

var versionRe = regexp.MustCompile(`^(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// newer tells whether version x comes after y.
func newer(x, y string) bool {
	p, q := versionRe.FindStringSubmatch(x), versionRe.FindStringSubmatch(y)
	if p == nil || q == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		m, _ := strconv.Atoi(p[i])
		n, _ := strconv.Atoi(q[i])
		if m != n {
			return m > n
		}
	}
	return false
}

var mdLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)

// plainNotes makes simple lines of the text of a release.
func plainNotes(body string) []string {
	out := []string{}
	for l := range strings.Lines(body) {
		l = strings.TrimSpace(l)
		if strings.Contains(l, "To install, download") { // for people who do not have it yet
			continue
		}
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "<!--") || strings.Contains(l, "Full Changelog") {
			continue
		}
		for _, p := range []string{"- ", "* ", "+ "} {
			l = strings.TrimPrefix(l, p)
		}
		l = mdLink.ReplaceAllString(strings.NewReplacer("**", "", "`", "").Replace(l), "$1")
		if out = append(out, cut(l, 300)); len(out) == 15 {
			break
		}
	}
	return out
}

// checkUpdate asks GitHub for the newest release. Nothing about you is sent.
func (a *App) checkUpdate() error {
	var r struct {
		Tag  string    `json:"tag_name"`
		Body string    `json:"body"`
		Date time.Time `json:"published_at"`
	}
	token := ""
	if a.ghUser() != "" { // without it, GitHub's hourly limit is shared with your whole network
		token = a.ghToken()
	}
	err := github.Get(token, "repos/"+sourceRepo+"/releases/latest", &r)
	v := strings.TrimPrefix(r.Tag, "v")
	if errors.Is(err, github.ErrNotFound) { // no release yet
		err = nil
	} else if err == nil && !versionRe.MatchString(v) {
		err = fmt.Errorf("the newest release has the name %q instead of one like v1.2.3", cut(r.Tag, 40))
	}
	a.mu.Lock()
	a.upErr = ""
	if err != nil {
		a.upErr = err.Error()
	}
	a.mu.Unlock()
	if err == nil {
		err = a.st.edit(func(s *State) error {
			s.Update.Last = Release{Version: v, Date: r.Date, Notes: plainNotes(r.Body)}
			return nil
		})
	}
	a.changed()
	return err
}

// keepUpdated checks at the start and then once a day.
func (a *App) keepUpdated() {
	next := time.Now().Round(0) // without Round the hours that the computer sleeps do not count
	for ; ; time.Sleep(time.Minute) {
		if time.Now().Round(0).Before(next) || a.st.update().Off {
			continue
		}
		next = time.Now().Round(0).Add(24 * time.Hour)
		if a.checkUpdate() != nil {
			next = time.Now().Round(0).Add(time.Hour)
		}
	}
}

func (st *Store) update() Update {
	st.mu.Lock()
	defer st.mu.Unlock()
	u := st.s.Update
	u.Last.Notes = slices.Clone(u.Last.Notes)
	return u
}

// updateState is what the page shows. The caller holds a.mu.
func (a *App) updateState(u Update) map[string]any {
	m := map[string]any{"cur": a.files.Version, "next": "", "big": false, "date": u.Last.Date, "notes": u.Last.Notes, "told": u.Told, "auto": !u.Off, "error": a.upErr, "ready": "", "run": nil, "deb": a.deb}
	if newer(u.Last.Version, a.files.Version) {
		m["next"] = u.Last.Version
		x, _, _ := strings.Cut(u.Last.Version, ".")
		y, _, _ := strings.Cut(a.files.Version, ".")
		m["big"] = x != y
	}
	if a.up != nil {
		m["run"] = *a.up
		if a.up.Step == 3 {
			m["next"], m["ready"] = "", a.up.Version
		}
	}
	return m
}

// source is the folder that this program was built in, or "".
func (a *App) source() string {
	d := filepath.Dir(filepath.Dir(a.exe))
	if a.exe == "" || filepath.Base(filepath.Dir(a.exe)) != "bin" || !exists(filepath.Join(d, "build.sh")) || !exists(filepath.Join(d, ".git")) {
		return ""
	}
	return d
}

// byHand says why WorkLens cannot update itself here, and what to do instead.
func (a *App) byHand(v string) (why, cmds string) {
	if a.deb {
		return "", ""
	}
	d := a.source()
	if d == "" {
		return "folder", "git clone " + updateFrom + "\ncd WorkLens\n./build.sh"
	}
	if out, err := git(d, "status", "--porcelain", "--untracked-files=no"); err == nil && out == "" {
		return "", ""
	}
	p := a.short(d)
	if !regexp.MustCompile(`^[\w~/.-]+$`).MatchString(p) {
		p = "'" + strings.ReplaceAll(d, "'", `'\''`) + "'"
	}
	return "changed", "cd " + p + "\ngit fetch --tags " + updateFrom + "\ngit merge v" + v + "\n./build.sh"
}

// startUpdate installs the newest release in the background.
func (a *App) startUpdate() error {
	v := a.st.update().Last.Version
	if !newer(v, a.files.Version) {
		return errors.New("there is no new version")
	}
	if why, _ := a.byHand(v); why != "" {
		return errors.New("WorkLens cannot update itself in this folder")
	}
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Minute)
	a.mu.Lock()
	if a.stopUp != nil || a.up != nil && a.up.Step == 3 {
		a.mu.Unlock()
		stop()
		return errors.New("the update is already running or done")
	}
	a.up, a.stopUp = &upgrade{Version: v}, stop
	a.mu.Unlock()
	a.changed()
	go func() {
		err := safely(func() error {
			if a.deb {
				return a.installDeb(ctx, v)
			}
			return a.install(ctx, a.source(), v)
		})
		stop()
		a.mu.Lock()
		a.stopUp = nil
		if err != nil {
			a.up.Error = err.Error()
		} else {
			a.up.Step = 3
		}
		a.mu.Unlock()
		if err != nil {
			a.send("updated", "")
		} else {
			a.send("updated", v)
		}
	}()
	return nil
}

func (a *App) install(ctx context.Context, dir, v string) error {
	const ref = "refs/worklens/update"
	a.upLog("$ git fetch " + updateFrom + " v" + v + "\n")
	if _, err := gitFor(5*time.Minute, dir, "fetch", "--quiet", "--no-tags", updateFrom, "+refs/tags/v"+v+":"+ref); err != nil {
		return fmt.Errorf("could not get the new version: %w", err)
	}
	if ctx.Err() != nil {
		return errors.New("the update was stopped")
	}
	// a release that still has the old number inside would ask you to update again and again
	if t, err := git(dir, "show", ref+":VERSION"); err != nil || strings.TrimSpace(t) != v {
		return fmt.Errorf("release v%s has another number in its VERSION file, so it was not installed", v)
	}
	within := func(x, y string) bool { _, err := git(dir, "merge-base", "--is-ancestor", x, y); return err == nil }
	if !within(ref+"^{commit}", "HEAD") {
		if !within("HEAD", ref+"^{commit}") {
			return fmt.Errorf("this folder has commits of its own that are not in version %s. Merge v%s yourself, then run ./build.sh", v, v)
		}
		move := []string{"merge", "--quiet", "--ff-only", ref + "^{commit}"}
		if _, err := git(dir, "symbolic-ref", "--quiet", "HEAD"); err != nil { // not on a branch
			move = []string{"checkout", "--quiet", "--detach", ref + "^{commit}"}
		}
		if _, err := git(dir, move...); err != nil {
			return fmt.Errorf("could not change to the new version: %w", err)
		}
	}
	a.upStep(1)
	a.upLog("$ ./build.sh\nBuilding WorkLens " + v + "\n")
	c := exec.CommandContext(ctx, "./build.sh")
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 2 * time.Second
	c.Stdout = upWriter{a}
	c.Stderr = c.Stdout
	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return errors.New("the build was stopped")
		}
		return errors.New("the build did not work. The output says why")
	}
	a.upStep(2)
	out, err := run(10*time.Second, "", a.exe, "--version")
	if err != nil || strings.TrimSpace(out) != v {
		return errors.New("the build finished, but the new program does not start")
	}
	return nil
}

type upWriter struct{ a *App }

func (w upWriter) Write(b []byte) (int, error) { w.a.upLog(string(b)); return len(b), nil }

func (a *App) upLog(t string) {
	a.mu.Lock()
	a.up.Log += strings.ToValidUTF8(ansi.ReplaceAllString(t, ""), "?")
	if n := len(a.up.Log); n > 20000 {
		a.up.Log = strings.ToValidUTF8(a.up.Log[n-20000:], "")
	}
	a.mu.Unlock()
	a.changed()
}

func (a *App) upStep(n int) {
	a.mu.Lock()
	a.up.Step = n
	a.mu.Unlock()
	a.changed()
}

// doUpdate handles the buttons about new versions.
func (a *App) doUpdate(action string, q req) (any, error) {
	v := a.st.update().Last.Version
	switch action {
	case "update-check":
		_ = a.checkUpdate() // the page shows what went wrong
	case "update-look":
		why, cmds := a.byHand(v)
		return map[string]string{"why": why, "cmds": cmds}, nil
	case "update-start":
		return nil, a.startUpdate()
	case "update-file":
		a.mu.Lock()
		f := ""
		if a.up != nil {
			f = a.up.File
		}
		a.mu.Unlock()
		if f == "" || !exists(f) {
			return nil, errors.New("the file was not downloaded")
		}
		return nil, showFile(f)
	case "update-page":
		return nil, openChrome(sourcePage + "/releases/tag/v" + v)
	case "update-told", "update-auto":
		err := a.st.edit(func(s *State) error {
			switch action {
			case "update-told":
				s.Update.Told = v
			default:
				s.Update.Off = !q.Value
			}
			return nil
		})
		a.changed()
		return nil, err
	case "update-restart":
		a.mu.Lock()
		ok := a.up != nil && a.up.Step == 3 && a.Quit != nil
		a.again = ok
		a.mu.Unlock()
		if !ok {
			return nil, errors.New("there is no new version to start")
		}
		go func() { time.Sleep(150 * time.Millisecond); a.Quit() }() // after this answer is sent
	default:
		return nil, errors.New("unknown action")
	}
	return nil, nil
}

// StartAgain replaces this program by the new version, when you asked for that.
func (a *App) StartAgain() error {
	a.mu.Lock()
	ok := a.again
	a.mu.Unlock()
	if !ok {
		return nil
	}
	return syscall.Exec(a.exe, append([]string{a.exe}, os.Args[1:]...), os.Environ())
}
