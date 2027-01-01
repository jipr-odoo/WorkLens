package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// What the buttons do. doDev in dev_actions.go has those of the Development page.

type req struct {
	Review, Repo, ID, Name, Text, From, Key string
	Restart, Force, DropDB, Value           bool
	Num                                     int
	Skills, IDs                             []string
	New                                     NewReview
	Task                                    NewTask
	Commits                                 []Commiting
	Settings                                map[string]any
}

func (a *App) action(w http.ResponseWriter, r *http.Request) {
	var q req
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&q); err != nil {
		reply(w, nil, err)
		return
	}
	v, err := a.do(r.PathValue("action"), q)
	if v == nil {
		v = "ok"
	}
	reply(w, v, err)
}

func (a *App) do(action string, q req) (any, error) {
	edit := func(f func(*Review) error) error {
		err := a.st.editReview(q.Review, f)
		a.changed()
		return err
	}
	rev := func() (*Review, error) { return a.st.review(q.Review) }
	finding := func(f func(*Finding) error) error {
		return edit(func(r *Review) error {
			x, err := r.finding(q.ID)
			if err != nil {
				return err
			}
			return f(x)
		})
	}
	if strings.HasPrefix(action, "dev-") {
		return a.doDev(action, q)
	}
	switch action {
	case "update", "recheck":
		return nil, a.job(q.Review, func(step func(string)) error {
			step("Getting the latest PR code")
			n, err := a.update(q.Review, q.Repo)
			if err != nil {
				return err
			}
			msg := "Already up to date"
			if n > 0 {
				msg = fmt.Sprintf("Updated with %d new commits", n)
			}
			if a.ghUser() != "" {
				step("Loading the comments")
				if err := a.loadComments(q.Review); err != nil {
					return err
				}
			}
			a.toast(msg)
			if action == "recheck" && a.ghUser() != "" {
				rv, err := rev()
				if err != nil {
					return err
				}
				for _, c := range rv.Comments {
					if c.Status == "changed" {
						return a.checkComments(q.Review)
					}
				}
			}
			return nil
		})
	case "rebase":
		return nil, a.job(q.Review, func(step func(string)) error {
			step("Rebasing")
			if err := a.rebase(q.Review, q.Repo); err != nil {
				return err
			}
			a.toast("Rebased locally. Nothing was pushed.")
			return nil
		})
	case "settle":
		return nil, a.settleRebase(q.Review, q.Repo, q.Value)
	case "remove":
		err := a.remove(q.Review, q.Force, q.DropDB)
		if err == nil {
			a.forget(q.Review)
		}
		a.changed()
		return nil, err
	case "closed-ok":
		err := a.st.editReview(q.Review, func(r *Review) error {
			for _, p := range r.PRs {
				p.ClosedOK = p.Closed
			}
			return nil
		})
		a.changed()
		return nil, err
	case "closed-seen":
		return nil, edit(func(r *Review) error { r.ClosedSeen, r.ClosedTold = true, true; return nil })
	case "closed-told":
		return nil, edit(func(r *Review) error { r.ClosedTold = true; return nil })
	case "open-pr":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		for _, repo := range r.repos() {
			if q.Repo == "" || q.Repo == repo {
				if err := openChrome(prLink(repo, r.PRs[repo].Num)); err != nil {
					return nil, err
				}
			}
		}
	case "open-runbot":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		if r.Runbot != "" {
			return nil, openChrome(r.Runbot)
		}
		if r.Dev != nil {
			return nil, openChrome(runbotSearch(r.Dev.Branch))
		}
		repo := q.Repo
		if repo == "" {
			repo = r.repos()[0]
		}
		if r.PRs[repo] == nil {
			return nil, errors.New("no PR for that repository")
		}
		return nil, openChrome(runbotSearch(r.PRs[repo].Branch))
	case "set-runbot":
		rb, err := checkRunbot(q.Text)
		if err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Runbot = rb; return nil })
	case "builds":
		go func() {
			if err := a.checkBuilds(q.Review, true); err != nil {
				a.send("error", err.Error())
			} else {
				a.toast("Builds are up to date")
			}
		}()
	case "bot-opt": // for one branch of a review, or the branch of a task
		return nil, edit(func(r *Review) error {
			l := []*BotOpt{}
			if r.Dev != nil {
				l = append(l, &r.Dev.Bot)
			}
			for _, p := range r.PRs {
				if p.Branch == q.Name {
					l = append(l, &p.Bot)
				}
			}
			for _, o := range l {
				if q.Key == "off" {
					o.Off = q.Value
				} else {
					o.Mute = q.Value
				}
			}
			return nil
		})
	case "open-line":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		f, err := r.finding(q.ID)
		if err != nil {
			return nil, err
		}
		_ = copyText(f.Comment)
		return a.openFill(r, []string{q.ID})
	case "fill":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		return a.openFill(r, q.IDs)
	case "fill-check":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		return a.fillCheck(r)
	case "open-comment":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		for _, c := range r.Comments {
			if c.ID == q.ID {
				return nil, openChrome(c.URL)
			}
		}
	case "finding-status":
		return nil, edit(func(r *Review) error {
			f, err := r.finding(q.ID)
			if err != nil {
				return err
			}
			return r.setStatus(f, q.Text)
		})
	case "finding-text":
		return nil, a.st.editReview(q.Review, func(r *Review) error {
			for _, f := range r.Findings {
				if f.ID == q.ID && f.Comment != q.Text {
					f.Comment, f.Edited = q.Text, true
				}
			}
			return nil
		})
	case "finding-ask":
		return nil, a.askFinding(q.Review, q.ID, q.Text)
	case "finding-undo":
		return nil, finding(undoFinding)
	case "finding-stop":
		return nil, a.stopFinding(q.Review, q.ID)
	case "finding-show": // Key: image, video or empty; Name: a skill; Text: your note
		if err := a.canClaude(); err != nil {
			return nil, err
		}
		return nil, a.job(q.Review, func(step func(string)) error { return a.showFinding(q.Review, q.ID, q.Key, q.Name, q.Text, step) })
	case "copy-out":
		return nil, a.copyOutput(q.Review, q.Name)
	case "comment-status":
		return nil, edit(func(r *Review) error {
			for _, c := range r.Comments {
				if c.ID == q.ID && (q.Text == "fixed" || q.Text == "left") {
					c.Status, c.Why = q.Text, "Set by you."
					if p := r.PRs[c.Repo]; p != nil {
						c.Checked = p.Head
					}
				}
			}
			return nil
		})
	case "load-comments":
		return nil, a.job(q.Review, func(step func(string)) error {
			step("Loading the comments")
			return a.loadComments(q.Review)
		})
	case "check-comments":
		return nil, a.checkComments(q.Review)
	case "run-review": // Text: more instructions, for this run only
		return nil, a.startReview(q.Review, q.Text, q.Restart)
	case "set-task":
		t, err := checkTask(q.Text, a.st.settings().TaskURL)
		if err != nil {
			return nil, err
		}
		return nil, edit(func(r *Review) error { r.Task = t; return nil })
	case "open-task":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		return nil, a.openTask(r)
	case "out-folder":
		if _, err := rev(); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(a.outputs(q.Review), 0o755); err != nil {
			return nil, err
		}
		return nil, spawn("", "xdg-open", a.outputs(q.Review))
	case "out-delete":
		err := a.deleteOutputs(q.Review, q.Name)
		a.changed()
		return nil, err
	case "sizes":
		return a.sizes(q.Review)
	case "run-skill": // Value: with the PR and base servers
		if a.openTerm(q.Review) != nil && !q.Restart {
			return nil, errRunning
		}
		if err := a.canClaude(); err != nil { // before the servers, which take minutes
			return nil, err
		}
		if !q.Value {
			return nil, a.runSkill(q.Review, q.Name, q.Restart)
		}
		return nil, a.job(q.Review, func(step func(string)) error { return a.skillWithServers(q.Review, q.Name, q.Restart, step) })
	case "run-seen": // you saw that it is done
		if r, _ := a.runNow(q.Review); r != nil && r.State == "done" {
			a.dropRun(q.Review)
			a.changed()
		}
	case "stop-claude":
		a.stopClaude(q.Review)
		a.changed()
	case "set-skills":
		return nil, edit(func(r *Review) error { r.Skills = q.Skills; r.fill(); return nil })
	case "set-extra":
		return nil, a.st.editReview(q.Review, func(r *Review) error { r.Extra = q.Text; return nil })
	case "seen":
		return nil, a.st.editReview(q.Review, func(r *Review) error {
			delete(r.Seen, q.Key)
			if repo, _, ok := strings.Cut(q.Key, "/"); ok && q.Value && r.PRs[repo] != nil {
				r.Seen[q.Key] = r.PRs[repo].Head
			}
			return nil
		})
	case "server-set":
		return nil, a.st.editReview(q.Review, func(r *Review) error {
			switch q.Key {
			case "port":
				r.Port = q.Num
			case "db":
				if q.Text != r.DB {
					if r.DBCreated {
						r.OldDBs = append(r.OldDBs, r.DB)
					}
					if r.BaseCreated {
						r.OldDBs = append(r.OldDBs, r.DB+"_base")
					}
					r.DB, r.DBCreated, r.BaseCreated, r.Installed = q.Text, false, false, ""
				}
			case "modules":
				r.Modules = q.Text
			case "dbSource":
				r.DBSource = q.Text
			case "dbCopy":
				r.DBCopy = q.Text
			}
			return nil
		})
	case "server-start":
		return nil, a.job(q.Review, func(step func(string)) error { step("Starting the server"); return a.startServer(q.Review, "pr") })
	case "db-drop":
		return nil, a.job(q.Review, func(step func(string)) error {
			step("Deleting the database")
			if err := a.dropReviewDBs(q.Review); err != nil {
				return err
			}
			a.toast("Database and filestore deleted")
			return nil
		})
	case "server-stop":
		a.stopServer(q.Review, "pr")
		a.stopServer(q.Review, "base")
	case "open-server":
		r, err := rev()
		if err != nil {
			return nil, err
		}
		return nil, openChrome(fmt.Sprintf("http://localhost:%d/odoo", a.serverPort(r)))
	case "terminal":
		if _, err := rev(); err != nil {
			return nil, err
		}
		if idx(q.Repo) == len(repoNames()) {
			return nil, errors.New("no such worktree")
		}
		return nil, spawn("", "gnome-terminal", "--working-directory="+a.wt(q.Review, q.Repo))
	case "add-pr":
		n, err := parsePR(q.Repo, q.Text)
		if err != nil {
			return nil, err
		}
		if n == 0 || slugOf(q.Repo) == "" {
			return nil, errors.New("enter a PR link or number")
		}
		return nil, a.job(q.Review, func(step func(string)) error { return a.addPRAndTell(q.Review, q.Repo, n, step) })
	case "repo-add": // from a review page, a PR link also adds that PR to the review
		num := 0
		if m := prURL.FindStringSubmatch(strings.TrimSpace(q.Text)); m != nil && q.Review != "" {
			num, _ = strconv.Atoi(m[2])
			for _, r := range repoList() {
				if strings.EqualFold(r.Slug, m[1]) {
					return nil, a.job(q.Review, func(step func(string)) error { return a.addPRAndTell(q.Review, r.Name, num, step) })
				}
			}
		}
		r, err := a.checkRepo(q.Text, q.Name)
		if err != nil {
			return nil, err
		}
		return nil, a.job(q.Review, func(step func(string)) error {
			if err := a.addRepo(r, step); err != nil {
				return err
			}
			if a.ghUser() != "" {
				go a.ghTest()
			}
			if num > 0 {
				return a.addPRAndTell(q.Review, r.Name, num, step)
			}
			a.toast(r.Name + " was added")
			return nil
		})
	default:
		return a.doApp(action, q)
	}
	return nil, nil
}

func (a *App) addPRAndTell(review, repo string, num int, step func(string)) error {
	if err := a.addPR(review, repo, num, step); err != nil {
		return err
	}
	if a.ghUser() != "" {
		_ = a.loadComments(review)
	}
	a.toast(fmt.Sprintf("%s #%d was added to this review", repo, num))
	return nil
}
