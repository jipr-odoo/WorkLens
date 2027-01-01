package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Working on one finding: talking to Claude about it, and trying it on the
// review's server for a screenshot or video.

// Turn is one message about a finding.
type Turn struct {
	Me   bool      `json:"me"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// Proof is what happened when Claude tried a finding on the server.
type Proof struct {
	Result string    `json:"result"` // one of proofResults
	Note   string    `json:"note"`
	Files  []string  `json:"files"` // in the outputs folder
	At     time.Time `json:"at"`
}

// Before is a finding as it was until Claude changed it.
type Before struct {
	Title     string `json:"title"`
	Severity  string `json:"severity"`
	Comment   string `json:"comment"`
	Line      int    `json:"line"`
	StartLine int    `json:"startLine"`
	Code      []Line `json:"code"`
}

var proofResults = []string{"Confirmed", "Different", "Not reproduced", "Could not run"}

// sayTo sends a message to the Claude of a review: to the open one when it still
// has this code, otherwise to a new one.
func (a *App) sayTo(rev *Review, msg string) error {
	if t := a.openTerm(rev.Name); t != nil {
		if t.signingIn() {
			return errSignIn
		}
		t.mu.Lock()
		same := t.head == heads(rev)
		t.mu.Unlock()
		if same {
			go t.say(msg)
			return nil
		}
	}
	return a.launch(rev, msg, true, nil, false)
}

// giveFinding writes the finding for Claude and returns the path as Claude sees it.
func (a *App) giveFinding(name string, f *Finding) (string, error) {
	type turn struct{ From, Text string }
	talk := []turn{}
	for _, t := range f.Talk {
		talk = append(talk, turn{map[bool]string{true: "user", false: "you"}[t.Me], t.Text})
	}
	b, err := json.MarshalIndent(map[string]any{"id": f.ID, "number": f.Num, "repo": f.Repo, "path": f.Path, "line": f.Line, "start_line": f.StartLine,
		"severity": f.Severity, "title": f.Title, "comment": f.Comment, "talk": talk}, "", " ")
	if err != nil {
		return "", err
	}
	file := "finding-" + f.ID + ".json"
	return "./" + outName + "/" + file, a.writeOut(name, file, b)
}

func (a *App) editFinding(name, id string, f func(*Finding) error) error {
	err := a.st.editReview(name, func(r *Review) error {
		x, err := r.finding(id)
		if err != nil {
			return err
		}
		return f(x)
	})
	a.changed()
	return err
}

// askFinding gives Claude your message about one finding.
func (a *App) askFinding(name, id, text string) error {
	if text = cut(strings.TrimSpace(text), 6000); text == "" {
		return errors.New("write what Claude should check or change")
	}
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	f, err := rev.finding(id)
	if err != nil {
		return err
	}
	if f.Busy != "" {
		return errors.New("Claude is still busy with this finding")
	}
	x := *f
	x.Talk = append(slices.Clone(f.Talk), Turn{true, text, time.Now()})
	file, err := a.giveFinding(name, &x)
	if err != nil {
		return err
	}
	msg := fmt.Sprintf("The user has a message about one finding of the review. Read %[1]s; their message is the last one in talk. Work on this finding only and do not run the review again. "+
		"Check what they say against the real code. They may be right or wrong: when they are wrong, say so and give the reason, and when they are right, correct the finding. "+
		"The code itself is read-only, so a change of the code means a better ```suggestion``` block in the comment. "+
		"Then write ./%[2]s/finding-answer.json with the Write tool: [{\"id\": \"%[3]s\", \"answer\": \"one to four plain sentences for the user\", \"verdict\": \"keep, change or drop\"}]. "+
		"For change, add only the fields that change, complete: title, severity, comment, line, start_line. Use drop when the finding is not a real problem. Do not write findings.json for this.", file, outName, f.ID)
	if err := a.sayTo(rev, msg); err != nil {
		return err
	}
	return a.editFinding(name, id, func(f *Finding) error {
		f.Talk, f.Busy = append(f.Talk, Turn{true, text, time.Now()}), "ask"
		return nil
	})
}

func (a *App) takeAnswer(name string, b []byte) error {
	var raw []struct {
		ID, Answer, Verdict, Title, Severity, Comment string
		Line                                          int
		StartLine                                     *int `json:"start_line"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	said, last := "", ""
	for _, r := range raw {
		f, err := rev.finding(r.ID)
		if err != nil {
			continue
		}
		var code []Line
		if p := rev.PRs[f.Repo]; r.Line > 0 && r.Line != f.Line && p != nil {
			code = a.around(f.Repo, p.Head, f.Path, r.Line)
		}
		err = a.editFinding(name, r.ID, func(f *Finding) error {
			f.Busy, f.Drop = "", r.Verdict == "drop"
			if t := cut(strings.TrimSpace(r.Answer), 6000); t != "" {
				f.Talk = append(f.Talk, Turn{false, t, time.Now()})
			}
			was := Before{f.Title, f.Severity, f.Comment, f.Line, f.StartLine, f.Code}
			if r.Verdict == "change" {
				if r.Title != "" {
					f.Title = r.Title
				}
				if slices.Contains([]string{"Blocking", "Should fix", "Minor"}, r.Severity) {
					f.Severity = r.Severity
				}
				if r.Comment != "" {
					f.Comment = r.Comment
				}
				if r.Line > 0 {
					if r.Line != f.Line {
						f.Code = code
					}
					f.Line = r.Line
				}
				if r.StartLine != nil {
					f.StartLine = *r.StartLine
				}
				if f.StartLine >= f.Line || f.StartLine < 1 {
					f.StartLine = 0
				}
			}
			if was.Title != f.Title || was.Severity != f.Severity || was.Comment != f.Comment || was.Line != f.Line || was.StartLine != f.StartLine {
				f.Before, f.Edited = &was, true // edited: the next review keeps this text
			}
			return nil
		})
		if err != nil {
			return err
		}
		said, last = f.Title, f.ID
	}
	if said != "" {
		a.toast("Claude answered about a finding")
		a.notify("Claude answered: "+name, said, name, "f:"+last)
	}
	return nil
}

// undoFinding takes back Claude's last change of a finding.
func undoFinding(f *Finding) error {
	b := f.Before
	if b == nil {
		return errors.New("there is no earlier text")
	}
	f.Title, f.Severity, f.Comment, f.Line, f.StartLine, f.Code, f.Before = b.Title, b.Severity, b.Comment, b.Line, b.StartLine, b.Code, nil
	return nil
}

// waitServer waits until a server that was started is ready.
func (a *App) waitServer(name, kind string) error {
	for limit := time.Now().Add(25 * time.Minute); ; time.Sleep(time.Second) {
		st := a.server(name, kind).status()
		if st == "running" {
			return nil
		}
		if st != "starting" || time.Now().After(limit) {
			return fmt.Errorf("the %s server did not start; see its log in the Server tab", map[bool]string{true: "base", false: "PR"}[kind == "base"])
		}
	}
}

// showFinding lets Claude try a finding on the server, with a skill or without.
func (a *App) showFinding(name, id, kind, skill, note string, step func(string)) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	f, err := rev.finding(id)
	if err != nil {
		return err
	}
	if f.Busy != "" {
		return errors.New("Claude is still busy with this finding")
	}
	if skill != "" {
		if _, err := a.skill(skill); err != nil {
			return err
		}
	}
	if !a.server(name, "pr").on() {
		step("Starting the server; the first start installs the modules")
		if err := a.startServer(name, "pr"); err != nil {
			return err
		}
	}
	step("Waiting for the server")
	if err := a.waitServer(name, "pr"); err != nil {
		return err
	}
	if rev, err = a.st.review(name); err != nil { // the start may have made its database
		return err
	}
	file, err := a.giveFinding(name, f)
	if err != nil {
		return err
	}
	if err := a.sayTo(rev, showPrompt(rev, f.ID, file, kind, skill, note)); err != nil {
		return err
	}
	return a.editFinding(name, id, func(f *Finding) error { f.Busy = "proof"; return nil })
}

func showPrompt(rev *Review, id, file, kind, skill, note string) string {
	want := map[string]string{"image": "a screenshot", "video": "a short video (.webm)"}[kind]
	if want == "" {
		want = "a screenshot when one screen shows it, otherwise a short video (.webm)"
	}
	s := fmt.Sprintf("Show one review finding on the running Odoo. The finding is in %s. ", file)
	if skill != "" {
		s = "/" + skill + " " + s
	}
	if note = oneLine(note); note != "" {
		s += "The user adds: " + note + ". "
	}
	s += fmt.Sprintf("Make %s. Use the server http://localhost:%d with database %s, and sign in with admin / admin. ", want, rev.Port, rev.DB)
	if skill == "" {
		s += "Do the steps of this finding in the browser with Playwright and the installed Google Chrome (channel chrome), as a user would, and check the real values. " +
			"Do not try other findings, and never edit the page to make a problem look true. When the problem shows, mark the exact place with a red box and a one-line caption with the actual and the expected result. " +
			"When the flow is right, try it a second time, then mark the correct result in green. Look at each picture yourself before you finish. "
	}
	return s + fmt.Sprintf("Save the final files in ./%[1]s/outputs/ and do not replace older ones. Then write ./%[1]s/proof.json with the Write tool: "+
		"[{\"id\": \"%[2]s\", \"result\": \"%[3]s\", \"note\": \"one or two plain sentences: what happened, or what stopped you\", \"files\": [\"file name\"]}], with one of these results. "+
		"A failed step or a server error is Could not run, never Not reproduced.", outName, id, strings.Join(proofResults, " | "))
}

func (a *App) takeProof(name string, b []byte) error {
	var raw []struct {
		ID, Title, Result, Note string
		Files                   []string
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	have := map[string]bool{}
	for _, o := range a.outFiles(name) {
		have[o.Name] = o.Kind == "image" || o.Kind == "video"
	}
	plain := func(s string) string { return strings.ToLower(oneLine(s)) }
	said, last := "", ""
	err := a.st.editReview(name, func(r *Review) error {
		for _, p := range raw {
			for _, f := range r.Findings {
				if f.ID != p.ID && (p.Title == "" || plain(f.Title) != plain(p.Title)) {
					continue
				}
				i := slices.IndexFunc(proofResults, func(s string) bool { return plain(s) == plain(p.Result) })
				if i < 0 {
					i = len(proofResults) - 1
				}
				x := &Proof{Result: proofResults[i], Note: cut(strings.TrimSpace(p.Note), 1000), Files: []string{}, At: time.Now()}
				for _, n := range p.Files {
					if n = filepath.Base(n); have[n] && len(x.Files) < 12 {
						x.Files = append(x.Files, n)
					}
				}
				if f.Proof = x; f.Busy == "proof" {
					f.Busy = ""
				}
				said, last = x.Result+": "+f.Title, f.ID
			}
		}
		return nil
	})
	if err == nil && said != "" {
		a.toast(cut(said, 120))
		a.notify("Tried on the server: "+name, said, name, "f:"+last)
	}
	return err
}

// stopFinding interrupts Claude, which stays open.
func (a *App) stopFinding(name, id string) error {
	if t := a.openTerm(name); t != nil {
		_, _ = t.f.WriteString("\x1b")
	}
	return a.editFinding(name, id, func(f *Finding) error { f.Busy = ""; return nil })
}

// notBusy clears what Claude was doing, after it ended.
func (a *App) notBusy(name string) {
	if a.openTerm(name) != nil { // a new one took its place
		return
	}
	_ = a.st.editReview(name, func(r *Review) error {
		for _, f := range r.Findings {
			f.Busy = ""
		}
		return nil
	})
}

// copyOutput puts a file from the outputs on the clipboard, so that you can paste
// it into a GitHub comment. Chrome takes a picture only as PNG; a GIF, JPG or
// video goes as a file, like one you copy in the Files app.
func (a *App) copyOutput(name, file string) error {
	kind, file := outType(file), filepath.Base(file)
	r, err := os.OpenRoot(a.outDir(name))
	if err != nil {
		return err
	}
	defer r.Close()
	st, err := r.Stat(filepath.Join("outputs", file))
	if err != nil || !st.Mode().IsRegular() || kind == "" {
		return errors.New("that file cannot be copied. Use Show the folder instead")
	}
	if !strings.HasPrefix(kind, "text/") && kind != "image/png" {
		u := url.URL{Scheme: "file", Path: filepath.Join(a.outputs(name), file)}
		return copyAs("text/uri-list", []byte(u.String()+"\r\n"))
	}
	if st.Size() > 50<<20 {
		return errors.New("that file is too large to copy. Use Show the folder instead")
	}
	b, err := r.ReadFile(filepath.Join("outputs", file))
	if err != nil {
		return err
	}
	if kind != "image/png" {
		return copyText(strings.ToValidUTF8(string(b), "?"))
	}
	return copyAs(kind, b)
}

// getLines gives the code above a finding's comment, as GitHub shows it: a few
// lines before, up to the line of the comment.
func (a *App) getLines(w http.ResponseWriter, r *http.Request) {
	rev, err := a.st.review(r.URL.Query().Get("review"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	f, err := rev.finding(r.URL.Query().Get("id"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	if rev.PRs[f.Repo] == nil {
		reply(w, nil, errors.New("there is no PR of that repository here"))
		return
	}
	files, err := a.diffWith(rev, f.Repo, f.Path, 1<<20) // the whole file, with what the PR changed
	if err != nil {
		reply(w, nil, err)
		return
	}
	all := []Line{}
	for _, x := range files {
		for _, h := range x.Hunks {
			all = append(all, h.Lines...)
		}
	}
	if len(all) == 0 { // the PR does not touch this file
		out, err := git(a.mainRepo(f.Repo), "show", rev.PRs[f.Repo].Head+":"+f.Path)
		if err != nil {
			reply(w, nil, errors.New("that file is not in the PR's code"))
			return
		}
		for i, t := range strings.Split(out, "\n") {
			all = append(all, Line{N: i + 1, T: t})
		}
	}
	reply(w, linesFor(all, f.StartLine, f.Line), nil)
}

func linesFor(all []Line, start, line int) []Line {
	if start < 1 || start > line {
		start = line
	}
	from := slices.IndexFunc(all, func(l Line) bool { return l.N >= max(1, start-3) })
	to := slices.IndexFunc(all, func(l Line) bool { return l.N == line })
	if from < 0 || to < from || to-from > 400 {
		return []Line{}
	}
	return all[from : to+1]
}
