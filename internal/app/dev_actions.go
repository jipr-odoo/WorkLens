package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What the buttons of the Development page do.

func (a *App) forget(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.scans, name)
	delete(a.taskIDs, name)
	delete(a.watches, name)
	for k := range a.tracks {
		if strings.HasPrefix(k, name+"/") {
			delete(a.tracks, k)
		}
	}
	for k := range a.servers {
		if strings.HasPrefix(k, name+"/") {
			delete(a.servers, k)
		}
	}
}

// doDev handles the buttons of the Development page.
func (a *App) doDev(action string, q req) (any, error) {
	if action == "dev-create" {
		if err := a.checkTask(&q.Task); err != nil {
			return nil, err
		}
		return nil, a.make(making{Kind: "dev", Name: q.Task.Title, Steps: 2, run: func(step func(string)) (string, error) {
			name, err := a.createTask(q.Task, step)
			if err != nil {
				return "", err
			}
			_, _ = a.scan(name)
			a.made("task", name)
			go func() { _ = a.checkBuilds(name, false) }()
			rev, err := a.st.review(name)
			if err != nil || rev.Dev.Approved {
				return name, err
			}
			err = a.tell(name, planPrompt(rev, a.leftOut(rev)), true, resultFiles...)
			if n := (needs{}); errors.As(err, &n) { // the task is there, and the page asks what to do
				a.send("needs", n.code+" "+name)
				err = nil
			}
			return name, err
		}})
	}
	if action == "dev-paste" {
		return a.pastePicture()
	}
	if action == "dev-editor" { // for tasks and reviews; without one it is the test in Settings
		return nil, a.openEditor(q.Review, q.Repo, q.Text, q.Num)
	}
	rev, err := a.st.review(q.Review)
	if err != nil || rev.Dev == nil {
		return nil, errors.New("that task is gone")
	}
	name, d := rev.Name, rev.Dev
	edit := func(f func(*Review) error) error {
		err := a.st.editReview(name, f)
		a.changed()
		return err
	}
	after := func(v any, err error) (any, error) { // the folders may be different now
		_, _ = a.scan(name)
		a.changed()
		return v, err
	}
	if strings.HasPrefix(action, "dev-pr-") {
		return a.doPR(action, q, rev)
	}
	switch action {
	case "dev-look": // the page is open, so look for changes made in an editor
		_, err := a.scan(name)
		return nil, err
	case "dev-text":
		return nil, a.st.editReview(name, func(r *Review) error {
			switch q.Key {
			case "spec":
				r.Dev.Spec = q.Text
			case "extra":
				r.Extra = q.Text
			case "title":
				if strings.TrimSpace(q.Text) != "" {
					r.Dev.Title = cut(q.Text, 100)
				}
			}
			return nil
		})
	case "dev-skills":
		return nil, a.st.edit(func(s *State) error {
			r := s.find(name)
			if r == nil {
				return errors.New("that task is gone")
			}
			l := append([]string{}, q.Skills...)
			if q.Key == "checks" {
				r.Dev.Checks = l
			} else {
				r.Dev.Skills = l
			}
			return nil
		})
	case "dev-attach":
		l, err := a.takeUploads(name, d.Files, q.IDs)
		if err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Dev.Files = l; return nil })
	case "dev-detach":
		if !slices.ContainsFunc(d.Files, func(f Attach) bool { return f.Name == q.Name }) {
			return nil, errors.New("that file is gone")
		}
		if root, err := os.OpenRoot(a.outDir(name)); err == nil {
			_ = root.Remove(filepath.Join("files", q.Name))
			root.Close()
		}
		return nil, edit(func(r *Review) error {
			r.Dev.Files = slices.DeleteFunc(r.Dev.Files, func(f Attach) bool { return f.Name == q.Name })
			return nil
		})
	case "dev-plan": // read the task again and start over
		if d.Approved {
			return nil, errors.New("the plan is already approved")
		}
		if d.Spec == "" && len(d.Files) == 0 {
			return nil, errors.New("write in the Task tab what should be built or fixed first")
		}
		if err := a.tell(name, planPrompt(rev, a.leftOut(rev)), false, "questions.json", "plan.json"); err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Dev.Questions, r.Dev.Plan, r.Dev.Sent = nil, nil, false; r.fill(); return nil })
	case "dev-answer":
		return nil, edit(func(r *Review) error {
			if q.Num < 0 || q.Num >= len(r.Dev.Questions) || r.Dev.Sent {
				return errors.New("that question is already closed")
			}
			r.Dev.Questions[q.Num].Answer = cut(q.Text, 2000)
			return nil
		})
	case "dev-answers":
		if slices.ContainsFunc(d.Questions, func(x *Question) bool { return x.Answer == "" }) {
			return nil, errors.New("answer all questions first")
		}
		if err := a.tell(name, answersPrompt(rev), false, "plan.json"); err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Dev.Sent = true; return nil })
	case "dev-replan":
		msg := "Make a new plan. Do not change code yet."
		if t := strings.TrimSpace(q.Text); t != "" {
			msg = "Change the plan. Do not change code yet. What should be different:\n" + t
		}
		if err := a.tell(name, msg+"\n"+planFormat+" Then stop and wait for approval.", false, "plan.json"); err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Dev.Plan = []string{}; return nil })
	case "dev-approve":
		if len(d.Plan) == 0 || d.Approved {
			return nil, errors.New("there is no plan to approve")
		}
		if a.claudeState(rev) == "running" {
			return nil, errWorking
		}
		if err := edit(func(r *Review) error { r.Dev.Approved = true; return nil }); err != nil {
			return nil, err
		}
		// a new start in the same conversation, now with the right to change the code
		if err := a.tell(name, codePrompt(rev, a.leftOut(rev)), true); err != nil {
			_ = edit(func(r *Review) error { r.Dev.Approved = false; return nil })
			return nil, err
		}
	case "dev-claude":
		return nil, a.tell(name, "", false)
	case "dev-ask":
		t := strings.TrimSpace(q.Text)
		if t == "" {
			return nil, errors.New("write what Claude should change")
		}
		if !d.Approved {
			return nil, errors.New("approve the plan first, because the code is read-only until then")
		}
		msg := t
		if q.Name != "" {
			msg = "In " + q.Repo + "/" + q.Name
			if q.Num > 0 {
				msg += fmt.Sprintf(" at line %d, which is: %s", q.Num, cut(q.Key, 300))
			}
			msg += "\nChange this: " + t + "\nKeep the change small, and answer in one or two sentences."
		}
		return nil, a.tell(name, msg, false)
	case "dev-stop":
		a.stopClaude(name)
		a.changed()
	case "dev-discard":
		return after(nil, a.discard(name, q.Repo, q.Name))
	case "dev-commit":
		return after(a.commit(name, q.Commits, strings.TrimSpace(q.Name)))
	case "dev-reword":
		return after(nil, a.reword(name, q.Repo, q.ID, q.Text, q.Value))
	case "dev-message":
		return nil, a.writeMessage(name, q.Commits)
	case "dev-rebase":
		return nil, a.job(name, func(step func(string)) error {
			step("Fetching")
			msg, err := a.devRebase(name, step)
			_, _ = after(nil, nil)
			if err != nil {
				return err
			}
			a.toast(msg)
			return nil
		})
	case "dev-settle":
		return after(nil, a.devSettle(name, q.Repo, q.Value))
	case "dev-tests":
		return nil, a.runTests(name)
	case "dev-tests-stop":
		a.stopServer(name, "test")
	case "dev-tests-fix":
		return nil, a.fixTests(name)
	case "dev-self":
		return after(nil, a.selfReview(name, q.Text))
	case "dev-fix":
		f, err := rev.finding(q.ID)
		if err != nil {
			return nil, err
		}
		if err := a.tell(name, "Fix this finding of the self review, in "+at(f)+".\n"+f.Title+"\n"+f.Comment+"\nWhen you think it is wrong, change nothing and say why.", false); err != nil {
			return nil, err
		}
		fallthrough
	case "dev-skip":
		return nil, edit(func(r *Review) error {
			f, err := r.finding(q.ID)
			if err == nil {
				f.Status = map[string]string{"dev-fix": "fixed", "dev-skip": "dismissed"}[action]
			}
			return err
		})
	case "dev-bot-fix":
		return nil, a.fixBuilds(name)
	case "dev-prpage":
		s := a.scanNow(name)[q.Repo]
		if s == nil || s.Branch == "" || len(s.Commits) == 0 {
			return nil, errors.New("commit something in this repository first")
		}
		_, slug := a.devRemote(q.Repo)
		owner, _, _ := strings.Cut(slug, "/")
		title, body, _ := strings.Cut(s.Commits[0].Msg, "\n")
		v := url.Values{"expand": {"1"}, "title": {title}, "body": {cut(body, 4000)}}
		return nil, openChrome("https://github.com/" + slugOf(q.Repo) + "/compare/" + rev.baseOf(q.Repo) + "..." + owner + ":" + s.Branch + "?" + v.Encode())
	case "dev-findpr":
		found, _ := a.taskPRs(name)
		return found, nil
	default:
		return nil, errors.New("unknown action")
	}
	return nil, nil
}

func (a *App) scanNow(name string) map[string]*RepoScan {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.scans[name]
}
