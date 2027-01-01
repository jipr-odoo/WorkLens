package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What Claude writes for WorkLens: findings, and verdicts on earlier comments.

// dropResults deletes earlier answers of Claude, so that only new ones are read.
func (a *App) dropResults(name string, files ...string) {
	if r, err := os.OpenRoot(a.outDir(name)); err == nil {
		for _, f := range files {
			_ = r.Remove(f)
		}
		r.Close()
	}
	a.mu.Lock()
	for _, f := range files {
		delete(a.results[name], f)
	}
	a.mu.Unlock()
}

// writeOut writes a file for Claude. Claude can change that folder too, so the
// file is always a new one inside it, never what a link there points to.
func (a *App) writeOut(name, file string, b []byte) error {
	if err := os.MkdirAll(a.outDir(name), 0o755); err != nil {
		return err
	}
	r, err := os.OpenRoot(a.outDir(name))
	if err != nil {
		return err
	}
	defer r.Close()
	_ = r.Remove(file)
	f, err := r.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Close())
}

// readOut reads a file Claude wrote. os.Root refuses links that lead outside
// the folder, so the sandbox cannot make us read something else.
func (a *App) readOut(name, file string) ([]byte, time.Time, error) {
	r, err := os.OpenRoot(a.outDir(name))
	if err != nil {
		return nil, time.Time{}, err
	}
	defer r.Close()
	f, err := r.Open(file)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > 5<<20 {
		return nil, time.Time{}, errors.New("not a usable file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 5<<20))
	return b, st.ModTime(), err
}

var resultFiles = []string{"findings.json", "comments-result.json", "questions.json", "plan.json", "messages.json", "replies.json", "finding-answer.json", "proof.json"}

// collect reads the files that Claude wrote since the last time.
func (a *App) collect(name string) {
	l := a.named("collect/" + name) // the end of Claude and the timer can ask at the same time
	l.Lock()
	defer l.Unlock()
	for _, file := range resultFiles {
		b, at, err := a.readOut(name, file)
		if err != nil {
			continue
		}
		stamp := at.String() + strconv.Itoa(len(b))
		a.mu.Lock()
		same := a.results[name][file] == stamp
		a.mu.Unlock()
		if same {
			continue
		}
		if rev, e := a.st.review(name); e != nil {
			return
		} else if rev.Dev != nil {
			err = a.takeDev(rev, file, b)
		} else if file == "findings.json" {
			err = a.takeFindings(name, b)
		} else if file == "comments-result.json" {
			err = a.takeVerdicts(name, b)
		} else if file == "finding-answer.json" {
			err = a.takeAnswer(name, b)
		} else if file == "proof.json" {
			err = a.takeProof(name, b)
		}
		if err != nil {
			continue // probably half written; tried again shortly
		}
		a.mu.Lock()
		if a.results[name] == nil {
			a.results[name] = map[string]string{}
		}
		a.results[name][file] = stamp
		a.mu.Unlock()
		a.changed()
	}
}

type rawFinding struct {
	ID        string `json:"id"`
	Repo      string `json:"repo"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"start_line"`
	Severity  string `json:"severity"`
	Title     string `json:"title"`
	Comment   string `json:"comment"`
	Skill     string `json:"skill"`
}

var spaces = regexp.MustCompile(`\s+`)

// readFindings reads the findings that Claude wrote, for these repositories.
func readFindings(b []byte, repos []string) ([]*Finding, error) {
	var raw []rawFinding
	if err := json.Unmarshal(b, &raw); err != nil {
		var w struct{ Findings []rawFinding }
		if json.Unmarshal(b, &w) != nil || w.Findings == nil {
			return nil, err
		}
		raw = w.Findings
	}
	l := []*Finding{}
	for _, r := range raw {
		if !slices.Contains(repos, r.Repo) || r.Title == "" || len(l) >= 300 {
			continue
		}
		if r.Severity != "Blocking" && r.Severity != "Minor" {
			r.Severity = "Should fix"
		}
		if r.StartLine >= r.Line || r.StartLine < 1 {
			r.StartLine = 0
		}
		l = append(l, &Finding{ID: r.ID, Repo: r.Repo, Path: strings.TrimPrefix(r.Path, "./"), Line: r.Line, StartLine: r.StartLine, Severity: r.Severity,
			Title: r.Title, Comment: r.Comment, Skill: strings.TrimPrefix(r.Skill, "/"), Status: "open"})
	}
	return l, nil
}

func openFindings(l []*Finding) int {
	n := 0
	for _, f := range l {
		if f.Status == "open" {
			n++
		}
	}
	return n
}

func (a *App) takeFindings(name string, b []byte) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	fresh, err := readFindings(b, rev.repos())
	if err != nil {
		return err
	}
	var more struct{ Earlier []verdict }
	_ = json.Unmarshal(b, &more) // only there when Claude looked at earlier findings
	said := more.Earlier
	for _, f := range fresh {
		f.Code = a.around(f.Repo, rev.PRs[f.Repo].Head, f.Path, f.Line)
	}
	now := map[string][]Line{} // read before the state is locked
	for _, v := range said {
		if f, err := rev.finding(v.ID); err == nil && rev.PRs[f.Repo] != nil {
			now[v.ID] = a.around(f.Repo, rev.PRs[f.Repo].Head, f.Path, v.Line)
		}
	}
	done := 0
	err = a.st.editReview(name, func(rv *Review) error {
		done = settle(rv, fresh, said, now)
		fresh = rv.Findings
		for repo, p := range rv.PRs {
			rv.Reviewed[repo] = p.Head
		}
		return nil
	})
	if err == nil {
		n, now := openFindings(fresh), 0
		if rv, e := a.st.review(name); e == nil {
			a.writeNumbers(rv)
			for _, f := range rv.Findings {
				if f.Run == len(rv.Runs) && f.Status == "open" {
					now++
				}
			}
		}
		a.gotFindings(name, now)
		msg := fmt.Sprintf("%d open findings", n)
		if n == 1 {
			msg = "1 open finding"
		}
		if done > 0 {
			msg += fmt.Sprintf(", %d solved", done)
		}
		a.toast("Review finished: " + msg)
		a.notify("Review finished: "+name, msg, name, "findings")
	}
	return err
}

// checkComments asks Claude which earlier comments the new code settles.
func (a *App) checkComments(name string) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	list := []*Comment{}
	for _, c := range rev.Comments {
		if c.Status == "changed" || (c.Status == "left" && c.Why == "") {
			list = append(list, c)
		}
	}
	if len(list) == 0 {
		return errors.New("no earlier comment needs a check: none of the commented code changed")
	}
	b, _ := json.MarshalIndent(list, "", " ")
	if err := a.writeOut(name, "comments.json", b); err != nil {
		return err
	}
	a.dropResults(name, "comments-result.json")
	msg := fmt.Sprintf("Check whether the earlier review comments in ./%[1]s/comments.json are settled by the PR code as it is now. For each one read the current code around it and any reply. Then write ./%[1]s/comments-result.json with the Write tool: a JSON array of {\"id\": \"the comment id\", \"fixed\": true or false, \"why\": \"one short plain sentence\"}. Say fixed only when the code really does what the comment asked, or the discussion settled it.", outName)
	return a.sayTo(rev, msg)
}

func (a *App) takeVerdicts(name string, b []byte) error {
	var raw []struct {
		ID    string `json:"id"`
		Fixed bool   `json:"fixed"`
		Why   string `json:"why"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	left := 0
	err := a.st.editReview(name, func(r *Review) error {
		for _, v := range raw {
			for _, c := range r.Comments {
				if c.ID != v.ID {
					continue
				}
				c.Status, c.Why = "left", v.Why
				if v.Fixed {
					c.Status = "fixed"
				}
				if p := r.PRs[c.Repo]; p != nil {
					c.Checked = p.Head
				}
			}
		}
		for _, c := range r.Comments {
			if c.Status == "left" {
				left++
			}
		}
		return nil
	})
	if err == nil {
		a.toast(fmt.Sprintf("Comments checked: %d still need a change", left))
		a.notify("Comments checked: "+name, fmt.Sprintf("%d still need a change", left), name, "comments")
	}
	return err
}
