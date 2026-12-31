package app

import (
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// openFake opens a terminal in the place of Claude; it prints now and then, as Claude does.
func (l lab) openFake(name string) *Term {
	l.Helper()
	t, err := l.a.terms.start(name+"/claude", exec.Command("sh", "-c", "while :; do echo x; sleep 0.05; done"), func() {})
	l.ok(err)
	l.Cleanup(t.kill)
	time.Sleep(150 * time.Millisecond)
	return t
}

func (l lab) isRun(want string) *reviewRun {
	l.Helper()
	r, _ := l.a.runNow("r")
	got := ""
	if r != nil {
		got = r.State
	}
	if got != want {
		l.Fatalf("state %q instead of %q", got, want)
	}
	return r
}

func TestReviewRun(t *testing.T) {
	l := newLab(t)
	a := l.a
	l.ok(a.st.edit(func(s *State) error {
		rev := &Review{Name: "r", PRs: map[string]*PR{"community": {Num: 1, Head: "x"}}}
		rev.fill()
		s.Reviews = append(s.Reviews, rev)
		return nil
	}))
	l.isRun("")
	term := l.openFake("r")
	l.isRun("") // Claude is open for something else
	a.setClaudeState("r", "busy")
	a.beginRun("r", false)
	l.isRun("busy")
	a.setClaudeState("r", "asks")
	l.isRun("asks")
	a.setClaudeState("r", "busy")
	l.isRun("busy")
	a.setClaudeState("r", "idle")
	l.isRun("paused") // no findings yet, so it may wait for you
	a.setClaudeState("r", "busy")
	l.isRun("busy")
	find := `[{"repo":"community","path":"a.py","line":1,"severity":"Minor","title":"One","comment":"c"},{"repo":"community","path":"a.py","line":2,"severity":"Minor","title":"Two","comment":"c"}]`
	l.ok(a.writeOut("r", "findings.json", []byte(find)))
	a.collect("r")
	l.isRun("busy") // it can still add some
	a.setClaudeState("r", "idle")
	if r := l.isRun("done"); r.New != 2 || r.Again || r.Took <= 0 {
		t.Errorf("done: %+v", r)
	}
	a.setClaudeState("r", "busy") // talking on does not start it again
	l.isRun("done")

	// again, with one that stays and one that is new
	a.beginRun("r", true)
	l.ok(a.st.editReview("r", func(r *Review) error { r.NewRun = true; return nil }))
	l.ok(a.writeOut("r", "findings.json", []byte(strings.Replace(find, "Two", "Three", 1)+" ")))
	a.collect("r")
	term.kill()
	if r := l.isRun("done"); r.New != 1 || !r.Again {
		t.Errorf("again: %+v", r)
	}

	// closed without findings, and findings that are read just after it closed
	term = l.openFake("r")
	a.beginRun("r", true)
	l.isRun("busy")
	term.kill()
	l.isRun("stopped")
	a.gotFindings("r", 0)
	l.isRun("done")
	a.beginRun("r", true)
	l.isRun("stopped")
	a.dropRun("r")
	l.isRun("")
}

func TestQuietClaude(t *testing.T) {
	l := newLab(t)
	a := l.a
	term := l.openFake("r")
	a.setClaudeState("r", "busy")
	a.beginRun("r", false)
	quiet := func() {
		_ = exec.Command("kill", "-STOP", "--", "-"+itoa(term.cmd.Process.Pid)).Run()
		time.Sleep(100 * time.Millisecond)
		term.mu.Lock()
		term.last = time.Now().Add(-time.Minute)
		term.mu.Unlock()
	}
	quiet()
	l.isRun("busy") // it only starts now
	a.mu.Lock()
	a.runs["r"].At -= 60000
	a.mu.Unlock()
	l.isRun("paused") // stopped with Esc, or a question that is not reported
	_ = exec.Command("kill", "-CONT", "--", "-"+itoa(term.cmd.Process.Pid)).Run()
	time.Sleep(150 * time.Millisecond)
	l.isRun("busy")
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestChecking(t *testing.T) {
	l := newLab(t)
	a := l.a
	c := make(chan string, 64)
	a.mu.Lock()
	a.subs[c] = true
	a.mu.Unlock()
	state := func() (s struct{ Checking, Botting bool }) {
		w := httptest.NewRecorder()
		a.getState(w, httptest.NewRequest("GET", "/api/state", nil))
		l.ok(json.Unmarshal(w.Body.Bytes(), &s))
		return
	}
	if s := state(); s.Checking || s.Botting {
		t.Error("nothing goes on yet")
	}
	one, two := a.checking(&a.polling), a.checking(&a.polling)
	one()
	if !state().Checking {
		t.Error("one check still goes on")
	}
	a.checkAsked() // pressed again
	two()
	if state().Checking {
		t.Error("it is over")
	}
	msgs := func() (l []string) {
		for len(c) > 0 {
			l = append(l, <-c)
		}
		return
	}
	if slices.Contains(msgs(), `{"text":"0","type":"checked"}`) {
		t.Error("the second press checked too")
	}
	a.checkAsked()
	if state().Checking || !slices.Contains(msgs(), `{"text":"0","type":"checked"}`) {
		t.Error("no answer after a check")
	}
	_ = a.checkBuilds("", false)
	if state().Botting {
		t.Error("the check of the builds never ends")
	}
}
