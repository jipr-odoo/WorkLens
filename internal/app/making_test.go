package app

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (l lab) idle() {
	l.Helper()
	for range 500 {
		l.a.mu.Lock()
		busy := l.a.jobs[""] != ""
		l.a.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.Fatal("still busy")
}

func (l lab) card() *making {
	l.Helper()
	w := httptest.NewRecorder()
	l.a.getState(w, httptest.NewRequest("GET", "/api/state", nil))
	var s struct{ Making *making }
	l.ok(json.Unmarshal(w.Body.Bytes(), &s))
	return s.Making
}

func TestMakeAgain(t *testing.T) {
	l := newLab(t)
	a := l.a
	if a.makeAgain() == nil {
		t.Error("nothing to try again")
	}
	dir := l.root + "/community"
	l.ok(os.Rename(dir, dir+"-away"))
	_, err := a.doDev("dev-create", req{Task: NewTask{Title: "Split bill", Branch: "master-split", Base: "master", Spec: "x"}})
	l.ok(err)
	l.idle()
	c := l.card()
	if c == nil || c.Error == "" || c.Kind != "dev" || c.Name != "Split bill" || len(a.st.reviews()) != 0 {
		t.Fatalf("card after a failure: %+v", c)
	}
	l.ok(os.Rename(dir+"-away", dir))
	l.ok(a.makeAgain())
	l.idle()
	if r := a.st.reviews(); l.card() != nil || len(r) != 1 || r[0].Dev.Spec != "x" || r[0].Dev.Title != "Split bill" {
		t.Errorf("after trying again: %+v, %d tasks", l.card(), len(r))
	}
}

func TestMakeCard(t *testing.T) {
	l := newLab(t)
	a := l.a
	went, sent := make(chan bool), make(chan string, 64)
	a.mu.Lock()
	a.subs[sent] = true
	a.mu.Unlock()
	fail := errors.New("no access")
	l.ok(a.make(making{Kind: "work", Name: "x", Steps: 2, run: func(step func(string)) (string, error) {
		for _, s := range []string{"one", "two", "three"} {
			step(s)
		}
		went <- true
		<-went
		return "", fail
	}}))
	<-went
	if c := l.card(); c.Step != 1 || c.Text != "three" || c.Error != "" {
		t.Errorf("while it runs: %+v", c)
	}
	if a.make(making{Kind: "dev"}) == nil || a.makeAgain() == nil {
		t.Error("two at the same time")
	}
	a.dropMaking() // only a failed one can be closed
	if l.card() == nil || l.card().Name != "x" {
		t.Error("the running card is gone")
	}
	went <- true
	l.idle()
	if c := l.card(); c == nil || c.Error != "no access" {
		t.Errorf("failed: %+v", c)
	}
	a.dropMaking()
	if l.card() != nil {
		t.Error("closed, but still there")
	}
	fail = nil
	l.ok(a.make(making{Kind: "work", Name: "y", Steps: 1, run: func(func(string)) (string, error) {
		a.made("created", "y")
		return "", errors.New("later trouble")
	}}))
	l.idle()
	if l.card() != nil {
		t.Error("made, but the card is still there")
	}
	time.Sleep(20 * time.Millisecond)
	all := ""
	for len(sent) > 0 {
		all += <-sent
	}
	for _, x := range []string{`"notmade"`, `"created"`, `later trouble`} {
		if !strings.Contains(all, x) {
			t.Errorf("no message with %s", x)
		}
	}
}

func TestEvery(t *testing.T) {
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	for i, c := range []struct {
		every  int
		last   time.Time
		failed bool
		want   bool
	}{{0, time.Time{}, false, false}, {0, ago(time.Hour), true, false}, {10, time.Time{}, false, true}, {10, ago(9 * time.Minute), false, false}, {10, ago(11 * time.Minute), false, true},
		{2880, ago(47 * time.Hour), false, false}, {2880, ago(49 * time.Hour), false, true}, {2880, ago(2 * time.Hour), true, true}, {10, ago(5 * time.Minute), true, false}, {10, ago(-time.Hour), false, true}} {
		if due(c.every, c.last, c.failed) != c.want {
			t.Errorf("case %d", i)
		}
	}
	d := t.TempDir()
	st, err := openStore(d)
	if err != nil || st.settings().PollMin != 0 || st.settings().RunbotMin != 0 {
		t.Errorf("a new install checks by itself: %v", err)
	}
	set := func(k string, v float64, want int) {
		t.Helper()
		s := st.settings()
		if err := setSettings(&s, map[string]any{k: v}); err != nil || s.PollMin+s.RunbotMin != want {
			t.Errorf("%s %v: %d %v", k, v, s.PollMin+s.RunbotMin, err)
		}
	}
	set("pollMin", 2880, 2880)
	set("runbotMin", 999*1440, 999*1440)
	set("runbotMin", 1e12, 999*1440)
	set("pollMin", -5, 0)
	old := t.TempDir() // someone who already uses WorkLens keeps the time
	if err := os.WriteFile(filepath.Join(old, "state.json"), []byte(`{"settings":{"root":"/x","pollMin":5,"runbotMin":15,"set2":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err = openStore(old); err != nil || st.settings().PollMin != 5 || st.settings().RunbotMin != 15 {
		t.Errorf("the time of an existing install changed: %v", err)
	}
}
