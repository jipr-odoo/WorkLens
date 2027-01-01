package app

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// doApp handles the buttons that do not belong to one review: new reviews,
// skills, repositories and everything in Settings.
func (a *App) doApp(action string, q req) (any, error) {
	switch action {
	case "create":
		rb, err := checkRunbot(q.New.Runbot)
		if err != nil {
			return nil, err
		}
		q.New.Runbot = rb
		n, name := 0, slugify(q.New.Name)
		for _, repo := range repoNames() {
			x, err := parsePR(repo, q.New.PRs[repo])
			if err != nil {
				return nil, err
			}
			if n += x; x > 0 && name == "" {
				name = "PR " + strconv.Itoa(x)
			}
		}
		if n == 0 {
			return nil, errors.New("enter at least one PR link or number")
		}
		return nil, a.make(making{Kind: "work", Name: name, Steps: 3, run: func(step func(string)) (string, error) {
			name, err := a.create(q.New, step)
			if err != nil {
				return "", err
			}
			a.made("created", name)
			if a.ghUser() != "" {
				_ = a.loadComments(name)
			}
			return name, nil
		}})
	case "make-again":
		return nil, a.makeAgain()
	case "make-close":
		a.dropMaking()
	case "match":
		return a.match(q.Repo, q.Num)
	case "quit-asked": // the window shows the question
		a.mu.Lock()
		a.asked = true
		a.mu.Unlock()
	case "quit":
		if a.Quit == nil {
			return nil, errors.New("this version has no window to close")
		}
		go func() { time.Sleep(150 * time.Millisecond); a.Quit() }() // after this answer is sent
	case "check-now":
		go a.checkAsked()
	case "builds-now":
		go func() {
			if err := a.checkBuilds("", false); err != nil {
				a.send("error", err.Error())
			} else {
				a.toast("Builds are up to date")
			}
		}()
	case "open-build":
		api := a.st.settings().RunbotAPI
		if q.Num <= 0 || api == "" {
			return nil, errors.New("that build cannot be opened")
		}
		return nil, openChrome(buildPage(api, q.Num))
	case "runbot-set":
		api, err := checkAPI(q.Text)
		if err != nil {
			return nil, err
		}
		if api != "" {
			if _, err := askRunbot(api, []string{"master"}, nil); err != nil {
				return nil, err
			}
		}
		err = a.st.edit(func(s *State) error {
			s.Settings.RunbotAPI, s.Settings.RunbotBel = api, q.Value
			return nil
		})
		a.changed()
		if err == nil && api != "" {
			go func() { _ = a.checkBuilds("", false) }()
		}
		return nil, err
	case "runbot-sample":
		a.notify("Runbot failed: Sample task", "Community Run: this is only an example.", "", "bot", openButton)
	case "paste":
		return clipboardText()
	case "copy":
		return nil, copyText(q.Text)
	case "space":
		return a.space()
	case "open-source":
		return nil, openChrome(sourcePage)
	case "leftovers":
		err := a.deleteLeftovers()
		a.changed()
		return nil, err
	case "skill-save":
		err := a.saveSkill(q.Name, q.Text)
		a.changed()
		return nil, err
	case "skill-add":
		err := a.addSkill(q.From, q.Name, strings.TrimSpace(q.Text))
		a.changed()
		return nil, err
	case "skill-draft": // Key: the text to change, empty for a new one
		return nil, a.draftSkill(q.Name, q.Text, q.Key)
	case "skill-draft-stop":
		a.mu.Lock()
		if a.stopDraft != nil {
			a.stopDraft()
		}
		a.mu.Unlock()
	case "skill-draft-save":
		err := a.saveNewSkill(q.Name, q.Text)
		if err == nil {
			err = a.dropDraft()
		}
		a.changed()
		return nil, err
	case "skill-draft-drop":
		err := a.dropDraft()
		a.changed()
		return nil, err
	case "skill-delete":
		err := a.deleteSkill(q.Name)
		a.changed()
		return nil, err
	case "skill-check":
		return nil, a.job("", func(step func(string)) error {
			step("Checking the skills for updates")
			return a.checkSkills()
		})
	case "skill-update":
		return nil, a.updateSkills(q.Name)
	case "gh-login":
		return nil, a.ghConnect(q.Text)
	case "gh-cancel":
		return nil, a.ghDisconnect()
	case "gh-test":
		go func() {
			if a.ghRefresh(); a.ghUser() != "" {
				a.ghTest()
			}
		}()
	case "settings":
		err := a.st.edit(func(s *State) error { return setSettings(&s.Settings, q.Settings) })
		a.changed()
		return nil, err
	case "claude-try": // you fixed what was missing; Value: the sandbox, also when you chose to go without
		err := a.canClaude()
		if q.Value {
			err = a.tryBox()
		}
		a.changed()
		return nil, err
	case "claude-bare": // Value: also the next times
		return nil, a.setNoBox(q.Value)
	case "repo-remove":
		err := a.removeRepo(q.Repo)
		a.changed()
		return nil, err
	case "extension":
		return nil, spawn("", "xdg-open", filepath.Join(a.dir, "chrome-extension"))
	default:
		return a.doUpdate(action, q)
	}
	return nil, nil
}
