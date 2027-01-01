package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"worklens/internal/gate"
)

// Claude in a task. Until you approve the plan the code is read-only for it.
// After that it can change the files of the task, but never git's own data.

const stateFile = ".claude-state"

var errWorking = errors.New("Claude is still working on this task. Wait until it is done, or stop it")

var codingSkills = []string{"odoo-guidelines", "odoo-web-guidelines", "odoo-pos", "odoo-git"}

// known keeps the skills that are still on this computer.
func (a *App) known(want, or []string) []string {
	if want == nil {
		want = or
	}
	out := []string{}
	for _, s := range a.skills() {
		if slices.Contains(want, s.Name) {
			out = append(out, s.Name)
		}
	}
	return out
}

var reviewName = regexp.MustCompile(`(^|-)review$`)

// reviewSkill is your own review skill when you have one, otherwise Odoo's.
func (a *App) reviewSkill() []string {
	l := a.skills()
	for _, own := range []bool{true, false} {
		for _, s := range l {
			if s.Own == own && !s.UI && reviewName.MatchString(s.Name) {
				return []string{s.Name}
			}
		}
	}
	return []string{}
}

func newSession() string {
	h := randHex(16)
	return h[:8] + "-" + h[8:12] + "-4" + h[13:16] + "-a" + h[17:20] + "-" + h[20:]
}

// claudeState: "" never started, ended, running (it works), asks (a permission,
// in the terminal) or waiting for you.
func (a *App) claudeState(rev *Review) string {
	s := a.talkState(rev.Name)
	if rev.Dev == nil && s != "" && s != "ended" {
		return "running"
	}
	return s
}

// talkState is what the open Claude does: running, asks or waiting. It is ended
// when its terminal closed, and empty when there was none.
func (a *App) talkState(name string) string {
	t := a.terms.get(name + "/claude")
	if t == nil {
		return ""
	}
	if !t.alive() {
		return "ended"
	}
	t.mu.Lock()
	quiet := time.Since(t.last)
	t.mu.Unlock()
	if t.signingIn() {
		return "login"
	}
	b, _, _ := a.readOut(name, stateFile)
	switch s := strings.TrimSpace(string(b)); {
	case s == "asks":
		return "asks"
	case s != "idle" && quiet < 12*time.Second: // a stopped answer does not report itself, but the screen gets quiet
		return "running"
	}
	return "waiting"
}

// idle tells whether Claude itself said that it is done.
func (a *App) idle(name string) bool {
	b, _, _ := a.readOut(name, stateFile)
	return strings.TrimSpace(string(b)) == "idle"
}

func (a *App) setClaudeState(name, s string) { _ = a.writeOut(name, stateFile, []byte(s)) }

type watch struct {
	state string
	since time.Time
	scan  time.Time
}

// watchClaude runs while Claude is open. It shows new changes, and tells you
// when Claude is done.
func (a *App) watchClaude(rev *Review) {
	if rev.Dev == nil {
		a.watchReview(rev.Name)
		return
	}
	now := a.claudeState(rev)
	a.mu.Lock()
	w := a.watches[rev.Name]
	if w == nil {
		w = &watch{state: now, since: time.Now()}
		a.watches[rev.Name] = w
	}
	was, took := w.state, time.Since(w.since)
	if was != now {
		w.state, w.since = now, time.Now()
	}
	look := was != now || time.Since(w.scan) > 3*time.Second
	if look {
		w.scan = time.Now()
	}
	a.mu.Unlock()
	if look {
		_, _ = a.scan(rev.Name)
	}
	if was == now {
		return
	}
	a.changed()
	if now == "asks" {
		a.notify("Claude asks for permission: "+rev.Dev.Title, "Answer it in the Terminal tab.", rev.Name, "claude")
	} else if was == "running" && now == "waiting" && took > 30*time.Second {
		a.notify("Claude is done: "+rev.Dev.Title, "Look at the task to see what is next.", rev.Name, "")
	}
}

func (a *App) devContext(rev *Review) (string, error) {
	root := a.st.settings().Root
	var b strings.Builder
	b.WriteString("You are running inside WorkLens, an app for developing Odoo, in a sandbox. You help the developer with one task.\n\nThe code of the task:\n")
	for _, repo := range a.trees(rev.Name) {
		mb, err := git(a.wt(rev.Name, repo), "merge-base", "HEAD", baseRef(rev.baseOf(repo)))
		if err != nil {
			return "", fmt.Errorf("%s: %w", repo, err)
		}
		fmt.Fprintf(&b, "- %s/%s: based on %s. All changes of the task: git -C %s/%s diff %s\n", root, repo, rev.baseOf(repo), root, repo, mb)
	}
	b.WriteString("\nRules here:\n")
	if rev.Dev.Approved {
		b.WriteString("- You may edit the files in these folders. Change only what the task needs, in whichever repository it belongs.\n")
	} else {
		b.WriteString("- The code is read-only until the developer approves your plan. Do not try to change it yet.\n")
	}
	fmt.Fprintf(&b, `- Git is read-only. Do not commit, switch branches, fetch or push. The developer reads your changes in WorkLens and commits them there.
- GitHub, PostgreSQL and a running Odoo cannot be reached from here, so do not try to run Odoo or its tests. WorkLens runs the tests of the changed modules, and gives you the errors.
- If a skill has steps for branches, commits, databases or servers, skip those steps.
- Ask questions through the questions file described when needed, not with a question tool.

You exchange results with WorkLens through files in %[1]s/%[2]s/, which you may write with the Write tool. The developer's screenshots and files for this task are in %[1]s/%[2]s/files/. Other files you make for the developer go in %[1]s/%[2]s/outputs/.
`+numberWords, root, outName)
	return b.String(), nil
}

func skillWords(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return " First load these skills with the Skill tool and follow them: " + strings.Join(l, ", ") + "."
}

const planFormat = `Write ./` + outName + `/plan.json with the Write tool: a JSON array of short strings, one for each step, in simple words, that says what changes and in which repository when it is not community.`

func planPrompt(rev *Review, left string) string {
	d := rev.Dev
	s := "This is a new task. Do not change any code yet.\n\nTask: " + d.Title + "\n\n" + d.Spec + "\n"
	if len(d.Files) > 0 {
		l := []string{}
		for _, f := range d.Files {
			l = append(l, "./"+outName+"/files/"+f.Name)
		}
		s += "\nRead these files too, they belong to the task: " + strings.Join(l, ", ") + "\n"
	}
	if rev.Extra != "" {
		s += "\nExtra instructions: " + rev.Extra + "\n"
	}
	return s + "\n" + strings.TrimSpace(skillWords(d.Skills)+left) + ` Read the code that this task touches. Then decide what you must know from the developer: only choices that change the result and that the code or the task does not answer.
Write ./` + outName + `/questions.json with the Write tool: a JSON array of {"question": "short and simple", "why": "one sentence on why it matters", "options": ["your recommendation first", "another choice"]}, with 2 to 4 options each and at most 6 questions. Write [] when nothing is unclear.
If you have questions, stop after writing that file and wait for the answers. If you have none, also make the plan now. ` + planFormat
}

func answersPrompt(rev *Review) string {
	s := "Here are the answers to your questions:\n"
	for i, q := range rev.Dev.Questions {
		s += fmt.Sprintf("%d. %s\nAnswer: %s\n", i+1, q.Q, q.Answer)
	}
	return s + "\nNow make the plan. Do not change code yet. " + planFormat + " Then stop and wait for approval."
}

func codePrompt(rev *Review, left string) string {
	s := "The plan is approved, and the code is writable now. Implement it:\n"
	for i, p := range rev.Dev.Plan {
		s += fmt.Sprintf("%d. %s\n", i+1, p)
	}
	return s + "\n" + strings.TrimSpace(skillWords(rev.Dev.Skills)+left) + " Add or change tests where that makes sense. At the end say in a few short sentences what you did and what the developer should check."
}

func (a *App) hasTalk(rev *Review) bool {
	if rev.Dev.Session == "" {
		return false
	}
	l, _ := filepath.Glob(filepath.Join(a.talks(rev.Name), "projects", "*", rev.Dev.Session+".jsonl"))
	return len(l) > 0
}

// tell gives Claude a message in the task's conversation. It opens Claude when
// it is not open, or when restart asks for new rights on the code.
func (a *App) tell(name, msg string, restart bool, drop ...string) error {
	rev, err := a.st.review(name)
	if err != nil || rev.Dev == nil {
		return errors.New("that task is gone")
	}
	for _, r := range a.trees(name) {
		if msg != "" && rebasing(a.wt(name, r)) {
			return fmt.Errorf("%s has an unfinished rebase. Finish or cancel it first", r)
		}
	}
	t := a.openTerm(name)
	if t != nil && !restart {
		switch a.claudeState(rev) {
		case "running":
			return errWorking
		case "login":
			return errSignIn
		case "asks":
			return errors.New("Claude waits for your answer in the terminal first")
		}
		if msg == "" {
			return nil
		}
		a.dropResults(name, drop...)
		a.setClaudeState(name, "busy")
		t.mu.Lock()
		t.last = time.Now()
		t.mu.Unlock()
		go t.paste(msg)
		a.changed()
		return nil
	}
	if err := a.canClaude(); err != nil {
		return err
	}
	if t != nil {
		t.kill()
	}
	a.writeNumbers(rev)
	ctx, err := a.context(rev)
	if err != nil {
		return err
	}
	mode := "default"
	if rev.Dev.Approved {
		mode = "acceptEdits"
	}
	cl := []string{"claude", "--append-system-prompt", ctx, "--permission-mode", mode, "--settings", a.stateHooks(),
		"--allowedTools", "Read", "Grep", "Glob", "Skill", "Write(./" + outName + "/**)", "Edit(./" + outName + "/**)",
		"Bash(git -C * diff *)", "Bash(git -C * log *)", "Bash(git -C * show *)", "Bash(git -C * status *)", "Bash(git -C * grep *)"}
	if a.hasTalk(rev) {
		cl = append(cl, "--resume", rev.Dev.Session)
	} else {
		s := newSession()
		if err := a.st.editReview(name, func(r *Review) error { r.Dev.Session = s; return nil }); err != nil {
			return err
		}
		cl = append(cl, "--session-id", s)
	}
	a.setClaudeState(name, "idle")
	if msg != "" {
		a.setClaudeState(name, "busy")
		cl = append(cl, "--", msg)
	}
	a.mu.Lock()
	delete(a.watches, name)
	a.mu.Unlock()
	return a.openClaude(rev, cl, gate.ClaudeHosts, nil, false)
}

var control = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`)

// paste gives a longer message to Claude the way a terminal pastes text.
func (t *Term) paste(msg string) {
	_, _ = t.f.Write([]byte("\x1b[200~" + control.ReplaceAllString(t.told(msg), "") + "\x1b[201~"))
	time.Sleep(500 * time.Millisecond)
	_, _ = t.f.Write([]byte("\r"))
}

func cut(s string, n int) string {
	if s = strings.TrimSpace(s); len(s) > n {
		s = strings.ToValidUTF8(s[:n], "") + "..."
	}
	return s
}

// takeDev reads a file that Claude wrote for a task.
func (a *App) takeDev(rev *Review, file string, b []byte) error {
	name := rev.Name
	switch file {
	case "questions.json":
		var l []*Question
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		l = slices.DeleteFunc(l, func(q *Question) bool { return q == nil || strings.TrimSpace(q.Q) == "" })
		l = l[:min(len(l), 12)]
		for _, q := range l {
			q.Q, q.Why, q.Answer = cut(q.Q, 400), cut(q.Why, 600), ""
			q.Options = append([]string{}, q.Options[:min(len(q.Options), 6)]...)
		}
		if len(l) > 0 {
			a.notify("Claude has questions: "+rev.Dev.Title, "Your answers go into the plan.", name, "plan")
		}
		return a.st.editReview(name, func(r *Review) error { r.Dev.Questions, r.Dev.Sent = l, len(l) == 0; r.fill(); return nil })
	case "plan.json":
		var l []string
		if err := json.Unmarshal(b, &l); err != nil {
			return err
		}
		l = slices.DeleteFunc(l, func(s string) bool { return strings.TrimSpace(s) == "" })
		if len(l) == 0 {
			return nil
		}
		for i := range l {
			l[i] = cut(l[i], 1500)
		}
		if !rev.Dev.Approved {
			a.notify("The plan is ready: "+rev.Dev.Title, "Claude writes code only after you approve it.", name, "plan")
		}
		return a.st.editReview(name, func(r *Review) error {
			if !r.Dev.Approved {
				r.Dev.Plan = l[:min(len(l), 40)]
			}
			return nil
		})
	case "messages.json":
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			return err
		}
		b, _ := json.Marshal(map[string]any{"review": name, "messages": m})
		a.send("messages", string(b))
		return nil
	case "replies.json":
		return a.takeReplies(rev, b)
	case "findings.json":
		return a.takeOwnFindings(rev, b)
	}
	return nil
}

func (a *App) takeOwnFindings(rev *Review, b []byte) error {
	l, err := readFindings(b, a.trees(rev.Name))
	if err != nil {
		return err
	}
	for _, f := range l {
		f.ID = randHex(6)
	}
	err = a.st.editReview(rev.Name, func(r *Review) error {
		for _, f := range l { // what you skipped before stays skipped
			for _, o := range r.Findings {
				if o.Repo != f.Repo || o.Path != f.Path || !strings.EqualFold(o.Title, f.Title) {
					continue
				}
				if !slices.ContainsFunc(l, func(x *Finding) bool { return x.Num == o.Num }) {
					f.Num = o.Num
				}
				if o.Status == "dismissed" {
					f.Status = o.Status
				}
			}
		}
		r.Findings, r.Loaded = l, true
		r.number()
		return nil
	})
	if err == nil {
		if r, e := a.st.review(rev.Name); e == nil {
			a.writeNumbers(r)
		}
		n := openFindings(l)
		a.toast(fmt.Sprintf("Self review finished: %d open", n))
		a.notify("Self review finished: "+rev.Dev.Title, fmt.Sprintf("%d to look at", n), rev.Name, "self")
	}
	return err
}

func (a *App) selfReview(name, more string) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	use := a.known(rev.Dev.Checks, nil)
	start, skip := splitUsed(a.skills(), use)
	if len(use) == 0 {
		return errors.New("tick at least one skill to run the review")
	}
	msg := "Review the changes of this task, committed and not committed, before a colleague sees them. Do not change code now. Look at them in every repository with the git diff commands from your instructions, and read new files that git does not list there yet: git -C <repository> status shows them." +
		skillWords(start) + skipWords(skip) + " There is no PR yet: where a skill wants one, use this change instead.\nWrite ./" + outName + `/findings.json with the Write tool: a JSON array, [] when there is nothing to report, of {"repo": "` + strings.Join(a.trees(name), "|") + `", "path": "path inside the repository", "line": 142, "severity": "Blocking|Should fix|Minor", "title": "one short sentence", "comment": "what is wrong and how to fix it, in simple words", "skill": "skill that found it"}`
	if more = strings.TrimSpace(more); more != "" {
		msg += "\nThe developer adds for this review: " + more
	}
	if err := a.tell(name, msg, false, "findings.json"); err != nil {
		return err
	}
	return a.st.editReview(name, func(r *Review) error { r.Dev.Checked, r.Loaded = use, false; return nil })
}

func (a *App) writeMessage(name string, l []Commiting) error {
	rev, err := a.st.review(name)
	if err != nil || rev.Dev == nil || len(l) != 1 || !slices.Contains(a.trees(name), l[0].Repo) {
		return errors.New("that task is gone")
	}
	c, what := l[0], "the changes that are not committed yet"
	if c.To != "new" && shaRe.MatchString(c.To) {
		what = "commit " + c.To + " together with the changes that are not committed yet, because they go into that commit"
	}
	skill := ""
	if len(a.known([]string{"odoo-git"}, nil)) > 0 {
		skill = " Use the odoo-git skill for the format."
	}
	return a.tell(name, "Write a commit message for "+c.Repo+", for "+what+"."+skill+" Do not change code and do not commit. Write ./"+outName+`/messages.json with the Write tool: {"`+c.Repo+`": "the complete message"}`, false, "messages.json")
}

func at(f *Finding) string { return f.Repo + "/" + f.Path + ":" + strconv.Itoa(f.Line) }
