package app

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"time"
)

// Tells the page what is still going on: a check on GitHub or Runbot, and a review.

// reviewRun is a review that Claude does now, or that just ended. It is not saved,
// because Claude stops together with WorkLens.
type reviewRun struct {
	State string `json:"state"` // busy, login, asks, paused, done or stopped
	At    int64  `json:"at"`    // Unix milliseconds
	Took  int64  `json:"took"`
	Again bool   `json:"again"`
	New   int    `json:"new"` // findings that were not there before

	got bool // the findings are in
}

// stateHooks makes Claude write down whether it works, asks or is done.
func (a *App) stateHooks() string {
	state := filepath.Join(a.st.settings().Root, outName, stateFile)
	on := func(s string) []any {
		return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "printf " + s + " > " + quote(state)}}}}
	}
	asks := on("asks")
	asks[0].(map[string]any)["matcher"] = "permission_prompt"
	b, _ := json.Marshal(map[string]any{"hooks": map[string]any{"UserPromptSubmit": on("busy"), "PostToolUse": on("busy"), "Stop": on("idle"), "Notification": asks}})
	return string(b)
}

func (a *App) beginRun(name string, again bool) {
	a.mu.Lock()
	a.runs[name] = &reviewRun{State: "busy", At: time.Now().UnixMilli(), Again: again}
	a.mu.Unlock()
	a.changed()
}

func (a *App) dropRun(name string) {
	a.mu.Lock()
	delete(a.runs, name)
	a.mu.Unlock()
}

// gotFindings notes that the findings are in. The review is over when Claude
// also stops working, because it can still add some.
func (a *App) gotFindings(name string, fresh int) {
	a.mu.Lock()
	if r := a.runs[name]; r != nil && r.State != "done" {
		r.got, r.New = true, fresh
		if r.State == "stopped" { // Claude closed just before they were read
			r.State = "done"
		}
	}
	a.mu.Unlock()
}

// runNow brings the state of the review up to date and returns a copy.
func (a *App) runNow(name string) (now *reviewRun, changed bool) {
	a.mu.Lock()
	r := a.runs[name]
	over := r == nil || r.State == "done" || r.State == "stopped"
	a.mu.Unlock()
	if !over {
		talk := a.talkState(name)
		a.mu.Lock()
		if a.runs[name] == r {
			was := r.State
			switch {
			case talk == "" || talk == "ended":
				r.State = "stopped"
				if r.got {
					r.State = "done"
				}
			case talk == "waiting" && r.got:
				r.State = "done"
			case talk == "waiting":
				r.State = "paused"
				if time.Since(time.UnixMilli(r.At)) < 15*time.Second && !a.idle(name) { // it is still starting
					r.State = "busy"
				}
			case talk == "asks" || talk == "login":
				r.State = talk
			default:
				r.State = "busy"
			}
			if changed = was != r.State; r.State == "done" || r.State == "stopped" {
				r.Took = time.Now().UnixMilli() - r.At
			}
		}
		a.mu.Unlock()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if r = a.runs[name]; r == nil {
		return nil, changed
	}
	c := *r
	return &c, changed
}

// watchReview runs while Claude is open for a review.
func (a *App) watchReview(name string) {
	r, changed := a.runNow(name)
	if !changed {
		return
	}
	a.changed()
	if r != nil && r.State == "asks" {
		a.notify("Claude asks for permission: "+name, "The review waits. Answer it in the Terminal tab.", name, "claude")
	}
}

// checking tells the page that a check goes on, until the returned function is called.
func (a *App) checking(n *int) func() {
	a.mu.Lock()
	*n++
	a.mu.Unlock()
	a.changed()
	return func() {
		a.mu.Lock()
		*n--
		a.mu.Unlock()
		a.changed()
	}
}

// checkAsked is the Check now button. Pressing it again during a check does nothing.
func (a *App) checkAsked() {
	a.mu.Lock()
	on := a.polling > 0
	a.mu.Unlock()
	if on {
		return
	}
	n := a.checkNow(true)
	a.mu.Lock()
	failed := a.pollErr != ""
	a.mu.Unlock()
	if !failed || n > 0 {
		a.send("checked", strconv.Itoa(n))
	}
}
