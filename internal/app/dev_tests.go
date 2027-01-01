package app

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type TestRun struct {
	State string     `json:"state"` // running, done, stopped, failed
	Error string     `json:"error"`
	Mods  []string   `json:"mods"`
	Items []TestItem `json:"items"` // failed first
	Total int        `json:"total"`
	At    time.Time  `json:"at"`
}

type TestItem struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
	Err  string `json:"err"`
}

// testLog reads the results out of Odoo's log while it is written.
type testLog struct {
	mu    sync.Mutex
	s     *Server
	rest  []byte
	order []string
	fails map[string]string
	cur   string // the failed test whose error is being read
	fatal string
	done  bool // Odoo gave its final count
}

var (
	logLine   = regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d,\d+ \d+ (\w+) \S+ (\S+): ?(.*)$`)
	testStart = regexp.MustCompile(`^Starting (\w+\.\w+) `)
	testFail  = regexp.MustCompile(`^(?:FAIL|ERROR): (?:Subtest )?((?:setUpClass \([\w.]+\))|\w+(?:\.\w+)?)`)
	testCount = regexp.MustCompile(`^(\d+) failed, (\d+) error\(s\) of (\d+) tests`)
)

func (l *testLog) Write(b []byte) (int, error) {
	_, _ = l.s.Write(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rest = append(l.rest, b...)
	for {
		i := bytes.IndexByte(l.rest, '\n')
		if i < 0 {
			return len(b), nil
		}
		l.line(strings.TrimRight(ansi.ReplaceAllString(string(l.rest[:i]), ""), "\r"))
		l.rest = l.rest[i+1:]
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

func (l *testLog) line(s string) {
	m := logLine.FindStringSubmatch(s)
	if m == nil { // a traceback; its last line says what is wrong
		if l.cur != "" && strings.TrimSpace(s) != "" && !strings.HasPrefix(s, " ") {
			l.fails[l.cur] = cut(s, 600)
		}
		return
	}
	l.cur = ""
	level, text := m[1], m[3]
	if x := testStart.FindStringSubmatch(text); x != nil {
		if !slices.Contains(l.order, x[1]) {
			l.order = append(l.order, x[1])
		}
	} else if x := testFail.FindStringSubmatch(text); x != nil && level == "ERROR" {
		l.cur = x[1]
		if _, ok := l.fails[l.cur]; !ok {
			l.fails[l.cur] = "See the log for the error"
		}
	} else if testCount.MatchString(text) {
		l.done = true
	} else if level == "CRITICAL" || strings.HasPrefix(text, "Failed to load registry") || strings.HasPrefix(text, "Failed to initialize database") {
		l.fatal = cut(text, 400)
		l.cur = "\x00fatal"
	}
}

func (l *testLog) result() *TestRun {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := &TestRun{Items: []TestItem{}, At: time.Now(), State: "done"}
	if e := l.fails["\x00fatal"]; e != "" {
		l.fatal += ": " + e
	}
	delete(l.fails, "\x00fatal")
	for n, e := range l.fails {
		r.Items = append(r.Items, TestItem{n, false, e})
	}
	slices.SortFunc(r.Items, func(x, y TestItem) int { return strings.Compare(x.Name, y.Name) })
	for _, n := range l.order {
		if _, bad := l.fails[n]; !bad {
			r.Items = append(r.Items, TestItem{n, true, ""})
		}
	}
	r.Total = len(r.Items)
	r.Items = r.Items[:min(len(r.Items), 400)]
	if l.fatal != "" {
		r.State, r.Error = "failed", l.fatal
	}
	return r
}

// runTests runs the tests of the changed modules on a database of their own.
func (a *App) runTests(name string) error {
	if a.server(name, "test").on() {
		return errors.New("the tests are still running")
	}
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	mods := a.devModules(rev)
	if len(mods) == 0 {
		return errors.New("no changed module has tests to run")
	}
	dir, db, port, py := a.reviewDir(name), rev.DB+"_test", rev.Port+500, a.st.settings().Python
	if err := canStart(py, db, port); err != nil {
		return err
	}
	args, has, _, err := a.odooArgs(rev, dir, db, port)
	if err != nil {
		return err
	}
	there, err := hasDB(db)
	if err != nil {
		return fmt.Errorf("PostgreSQL could not be reached: %w", err)
	}
	if there && !slices.Contains(rev.OldDBs, db) {
		return fmt.Errorf("the database %s exists, but WorkLens did not make it. Change the database name in the Server tab", db)
	}
	args = append(args, "-i", strings.Join(mods, ","))
	if there {
		args = append(args, "-u", strings.Join(mods, ","))
	} else if has("--with-demo") {
		args = append(args, "--with-demo")
	}
	args = append(args, "--test-tags=/"+strings.Join(mods, ",/"), "--stop-after-init")
	c := odooCmd(py, dir, args)
	s := &Server{cmd: c, port: port, state: "running", done: make(chan struct{})}
	l := &testLog{s: s, fails: map[string]string{}}
	c.Stdout, c.Stderr, c.WaitDelay = l, l, 3*time.Second
	fmt.Fprintf(s, "$ odoo-bin %s\n", strings.Join(args[1:], " "))
	if err := a.st.editReview(name, func(r *Review) error {
		if !there {
			r.OldDBs = append(slices.DeleteFunc(r.OldDBs, func(d string) bool { return d == db }), db)
		}
		r.Dev.Tests = &TestRun{State: "running", Mods: mods, Items: []TestItem{}, At: time.Now()}
		return nil
	}); err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		_ = a.st.editReview(name, func(r *Review) error { r.Dev.Tests = nil; return nil })
		return err
	}
	a.mu.Lock()
	a.servers[name+"/test"] = s
	a.mu.Unlock()
	go func() {
		err := c.Wait()
		s.mu.Lock()
		stopped := s.state == "stopped"
		s.state = "stopped"
		s.mu.Unlock()
		close(s.done)
		r := l.result()
		r.Mods = mods
		bad := len(slices.DeleteFunc(slices.Clone(r.Items), func(t TestItem) bool { return t.OK }))
		switch {
		case stopped:
			r.State = "stopped"
		case r.Error == "" && err != nil && bad == 0:
			r.State, r.Error = "failed", "Odoo stopped before the tests were done. The log says why"
		}
		_ = a.st.editReview(name, func(x *Review) error { x.Dev.Tests = r; return nil })
		if !stopped {
			msg := fmt.Sprintf("All %d tests passed", r.Total)
			if r.State == "failed" {
				msg = "Odoo could not run the tests"
			} else if bad > 0 {
				msg = fmt.Sprintf("%d of %d tests failed", bad, r.Total)
			}
			a.toast(msg)
			a.notify("Tests finished: "+rev.Dev.Title, msg, rev.Name, "tests")
		}
		a.changed()
	}()
	a.changed()
	return nil
}

func (a *App) fixTests(name string) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	if rev.Dev.Tests == nil {
		return errors.New("run the tests first")
	}
	s := ""
	for _, t := range rev.Dev.Tests.Items {
		if !t.OK && len(s) < 12000 {
			s += "- " + t.Name + ": " + t.Err + "\n"
		}
	}
	if rev.Dev.Tests.Error != "" {
		s += "Odoo could not start: " + rev.Dev.Tests.Error + "\n"
	}
	if s == "" {
		return errors.New("no test failed")
	}
	log := a.server(name, "test").tail(6000)
	return a.tell(name, "These tests fail with the current code of the task. Find out why and fix it. When a test is wrong itself, fix the test and say why.\n"+s+"\nEnd of the log:\n"+log, false)
}

func (s *Server) tail(n int) string {
	if s == nil {
		return "(not kept)"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := ansi.ReplaceAllString(string(s.log), "")
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return strings.ToValidUTF8(b, "?")
}
