package app

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// The work task of a review or task: its number is in the commit messages, and
// the address before that number is in Settings. Nothing is asked from that site.

// task-1234567, Task: 1234567, task id 1234567, opw-1234567 or a link that ends in tasks/1234567
var taskRe = regexp.MustCompile(`(?i)\b(?:tasks?|opw)(?:[ _-]?id)?(?:[ \t]*[-:#=/][-:#=/ \t]*(\d{2,12})|[ \t]*(\d{4,12}))\b`)

var (
	digitsRe   = regexp.MustCompile(`^\d{1,12}$`)
	taskTailRe = regexp.MustCompile(`(/tasks?/)\d+/?$`)
)

// taskIn finds the number in a commit message. The last one counts, because it is mostly in the last lines.
func taskIn(msg string) string {
	l := taskRe.FindAllStringSubmatch(msg, -1)
	if len(l) == 0 {
		return ""
	}
	m := l[len(l)-1]
	return m[1] + m[2]
}

// taskID is the number in the newest commit that has one.
func (a *App) taskID(rev *Review) string {
	if rev.Dev != nil {
		scan := a.scanNow(rev.Name)
		for _, repo := range repoNames() {
			if s := scan[repo]; s != nil {
				for _, c := range slices.Backward(s.Commits) {
					if id := taskIn(c.Msg); id != "" {
						return id
					}
				}
			}
		}
		return ""
	}
	key := ""
	for _, repo := range rev.repos() {
		key += repo + " " + rev.baseOf(repo) + " " + rev.PRs[repo].Head + "\n"
	}
	a.mu.Lock()
	old, ok := a.taskIDs[rev.Name]
	a.mu.Unlock()
	if ok && old[0] == key {
		return old[1]
	}
	id := ""
	for _, repo := range rev.repos() {
		mb, err := a.mergeBase(rev, repo)
		if err != nil {
			return "" // not there yet, so look again the next time
		}
		out, err := git(a.mainRepo(repo), "log", "--max-count=50", "--format=%B%x1e", mb+".."+rev.PRs[repo].Head)
		if err != nil {
			return ""
		}
		for _, msg := range strings.Split(out, "\x1e") {
			if id = taskIn(msg); id != "" {
				break
			}
		}
		if id != "" {
			break
		}
	}
	a.mu.Lock()
	a.taskIDs[rev.Name] = [2]string{key, id}
	a.mu.Unlock()
	return id
}

// webAddr checks an address that Chrome will open.
func webAddr(s string) (string, error) {
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || strings.ContainsAny(s, " \t\r\n") || !(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "localhost") {
		return "", errors.New("paste the whole address, starting with https://")
	}
	return s, nil
}

// checkTaskURL prepares the address that a task number is added to.
func checkTaskURL(s string) (string, error) {
	if s = strings.TrimSpace(s); s == "" {
		return "", nil
	}
	s, err := webAddr(s)
	if err != nil {
		return "", err
	}
	s = taskTailRe.ReplaceAllString(s, "$1") // the link of one task
	if c := s[len(s)-1]; c != '/' && c != '=' && c != '-' {
		s += "/"
	}
	return s, nil
}

// checkTask reads what you typed for one review: a number, or a whole link.
func checkTask(s, base string) (string, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch {
	case s == "":
		return "", nil
	case httpRe.MatchString(s):
		return webAddr(s)
	case base == "":
		return "", errors.New("paste the whole address, starting with https://")
	case !digitsRe.MatchString(s):
		return "", errors.New("a task number has only digits")
	}
	return s, nil
}

func (a *App) openTask(rev *Review) error {
	n, base := rev.Task, a.st.settings().TaskURL
	if n == "" {
		n = a.taskID(rev)
	}
	if n == "" || (base == "" && !httpRe.MatchString(n)) {
		return errors.New("enter the task first")
	}
	if !httpRe.MatchString(n) {
		n = base + n
	}
	return openChrome(n)
}
