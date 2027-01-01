package app

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// What the page asks for: the whole state, a diff, a log or a skill.

// view is a review or task with what the page needs next to its saved data.
type view struct {
	*Review
	Job     string               `json:"job"`
	Login   bool                 `json:"login"`  // its terminal shows Claude's sign in
	Bare    bool                 `json:"bare"`   // Claude runs without its sandbox, or will
	Run     *reviewRun           `json:"run"`    // a review by Claude, now or just over
	Claude  string               `json:"claude"` // "", running or ended; see claudeState for tasks
	Server  string               `json:"server"`
	BaseSv  string               `json:"baseServer"`
	SvPort  int                  `json:"serverPort"` // where the running server listens
	HasBase bool                 `json:"hasBase"`    // the base branch has its own server terminal
	Bases   map[string]string    `json:"bases"`
	Trees   []string             `json:"trees"`
	Outs    []OutFile            `json:"outs"`
	Dir     string               `json:"dir"`
	TaskID  string               `json:"taskId"`         // in its commit messages
	Scan    map[string]*RepoScan `json:"scan,omitempty"` // only for tasks
}

func (a *App) view(x *Review) view {
	v := view{Review: x, Claude: a.claudeState(x), Server: a.server(x.Name, "pr").status(), BaseSv: a.server(x.Name, "base").status(),
		Bases: map[string]string{}, Trees: a.trees(x.Name), Outs: a.outFiles(x.Name), Dir: a.short(a.reviewDir(x.Name))}
	v.Run, _ = a.runNow(x.Name)
	t := a.openTerm(x.Name)
	if v.Login, v.Bare = t.signingIn(), a.bareNow(); t != nil && !v.Login {
		v.Bare = t.isBare()
	}
	v.SvPort, v.HasBase = a.serverPort(x), exists(a.serverDir(x.Name, "base"))
	for _, repo := range repoNames() {
		v.Bases[repo] = x.baseOf(repo)
	}
	v.TaskID = a.taskID(x)
	a.mu.Lock()
	defer a.mu.Unlock()
	v.Job, v.Scan = a.jobs[x.Name], a.scans[x.Name]
	return v
}

func (a *App) getState(w http.ResponseWriter, r *http.Request) {
	reviews, tasks := []view{}, []view{}
	for _, x := range a.st.reviews() {
		if x.Dev != nil {
			tasks = append(tasks, a.view(x))
		} else {
			reviews = append(reviews, a.view(x))
		}
	}
	sk, def, eds, old, set, dark := a.skills(), a.defaults(), editors(), len(a.leftovers()), a.st.settings(), systemDark()
	up := a.st.update()
	var why string
	if n := (needs{}); errors.As(a.boxWhy(), &n) {
		why = n.code
	}
	a.mu.Lock()
	var card *making // a copy: the real one changes while the reply is written
	if a.making != nil {
		c := *a.making
		card = &c
	}
	res := map[string]any{"reviews": reviews, "tasks": tasks, "bots": maps.Clone(a.bots), "editors": eds, "venvs": a.venvs(set.Root), "venvGone": set.Venv != "" && !isVenv(set.Venv), "runbotDefault": runbotAPI, "settings": set, "box": why, "repos": repoList(), "leftovers": old, "skills": sk, "defaults": def, "update": a.updateState(up), "draft": a.draft(), "drafting": a.stopDraft != nil, "deletedSkills": a.short(a.deletedSkills()), "gh": a.gh, "job": a.jobs[""], "making": card, "makingJob": a.makingJob, "botAt": a.botAt, "checking": a.polling > 0, "botting": a.botting > 0, "systemDark": dark,
		"polled": a.polled, "extSeen": a.extSeen, "pollError": a.pollErr, "extension": a.short(filepath.Join(a.dir, "chrome-extension")), "extPath": filepath.Join(a.dir, "chrome-extension")}
	a.mu.Unlock()
	reply(w, res, nil)
}

func systemDark() bool {
	out, err := run(2*time.Second, "", "gsettings", "get", "org.gnome.desktop.interface", "color-scheme")
	return err == nil && strings.Contains(out, "dark")
}

func (a *App) short(p string) string {
	if rest, ok := strings.CutPrefix(p, a.home+"/"); ok {
		return "~/" + rest
	}
	return p
}

// getDiff gives the changes of a review or task: of all its repositories, or
// the whole of one file.
func (a *App) getDiff(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rev, err := a.st.review(q.Get("review"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	diff, repos := a.diff, rev.repos()
	if rev.Dev != nil {
		diff, repos = a.devDiff, a.trees(rev.Name)
	}
	if repo := q.Get("repo"); repo != "" {
		if !slices.Contains(repos, repo) {
			reply(w, nil, errors.New("there is no code of that repository here"))
			return
		}
		l, err := diff(rev, repo, q.Get("path"))
		reply(w, l, err)
		return
	}
	parts := make([][]File, len(repos))
	err = each(repos, func(repo string) error {
		l, err := diff(rev, repo, "")
		if err != nil {
			return fmt.Errorf("%s: %w", repo, err)
		}
		parts[slices.Index(repos, repo)] = l
		return nil
	})
	reply(w, append([]File{}, slices.Concat(parts...)...), err)
}

// getLog gives the log of a task's tests.
func (a *App) getLog(w http.ResponseWriter, r *http.Request) {
	s := a.server(r.URL.Query().Get("review"), "test")
	t := ""
	if s != nil {
		s.mu.Lock()
		t = string(s.log)
		s.mu.Unlock()
	}
	reply(w, map[string]string{"log": strings.ToValidUTF8(ansi.ReplaceAllString(t, ""), "?")}, nil)
}

func (a *App) getSkill(w http.ResponseWriter, r *http.Request) {
	s, err := a.skill(r.URL.Query().Get("name"))
	if err != nil {
		reply(w, nil, err)
		return
	}
	b, err := os.ReadFile(filepath.Join(s.Path, "SKILL.md"))
	reply(w, map[string]any{"text": string(b), "skill": s}, err)
}
