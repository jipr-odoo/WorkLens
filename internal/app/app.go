package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
	"worklens/internal/github"
)

// App holds everything that is running: jobs, terminals, servers and what was
// last heard from GitHub and Runbot.

const Port = 47615 // fixed, because the Chrome extension has to know it

type App struct {
	files    Files
	st       *Store
	dir      string // our data: ~/.local/share/worklens
	home     string
	box      string
	token    string // new at every start; only our window has it
	port     int
	terms    *Terms
	Show     func()    // brings the window forward
	Quit     func()    // closes the window for good
	asked    bool      // the window shows whether to close
	closing  time.Time // when it was asked to
	closedAt time.Time // last look for closed PRs

	mu      sync.Mutex
	gh      github.User
	servers map[string]*Server
	updates map[string]bool
	results map[string]map[string]string
	jobs    map[string]string // review -> what is happening right now
	locks   map[string]*sync.Mutex
	subs    map[chan string]bool
	fills   map[string]*Fill // PR page -> comments waiting for the extension
	polled  time.Time
	pollErr string
	scans   map[string]map[string]*RepoScan // task -> its folders
	taskIDs map[string][2]string            // review -> its commits, and the task number in them
	watches map[string]*watch
	tracks  map[string]string
	bots    map[string]*Bot // branch -> last builds
	extSeen bool            // the Chrome extension has contacted us

	stopDraft func() // while Claude writes a skill
	boxErr    error  // why Claude's sandbox does not work here
	noBox     bool   // you chose to run Claude without it, until WorkLens closes

	notes     context.Context // ends the waiting for a click on notifications
	stopNotes func()

	exe       string // this program
	making    *making
	makingJob bool      // the job without a review is that one
	botAt     time.Time // the last look for all builds
	botErr    bool
	polling   int                   // checks on GitHub that go on now
	botting   int                   // and on Runbot
	runs      map[string]*reviewRun // the last review by Claude, for each review

	up     *upgrade
	upErr  string // why the last look for a new version failed
	stopUp func() // while an update runs
	again  bool   // start the new version after closing
	deb    bool   // installed from the .deb file
}

// Files are built into the program.
type Files struct {
	Frontend, Extension fs.FS
	Box                 []byte // the program that starts inside the sandbox
	Version             string
}

func New(home, dir string, port int, files Files) (*App, error) {
	for _, d := range []string{dir, filepath.Join(dir, "out")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	_ = os.RemoveAll(filepath.Join(dir, "run"))
	if err := os.MkdirAll(filepath.Join(dir, "run"), 0o700); err != nil {
		return nil, err
	}
	st, err := openStore(dir)
	if err != nil {
		return nil, err
	}
	a := &App{files: files, st: st, dir: dir, home: home, token: randHex(24), port: port, box: filepath.Join(dir, "worklens-box"),
		terms: &Terms{m: map[string]*Term{}}, gh: github.User{State: "none"}, servers: map[string]*Server{}, updates: map[string]bool{},
		results: map[string]map[string]string{}, jobs: map[string]string{}, locks: map[string]*sync.Mutex{}, subs: map[chan string]bool{}, fills: map[string]*Fill{}, scans: map[string]map[string]*RepoScan{}, taskIDs: map[string][2]string{}, watches: map[string]*watch{}, tracks: map[string]string{}, bots: map[string]*Bot{}, runs: map[string]*reviewRun{}, Show: func() {}}
	a.notes, a.stopNotes = context.WithCancel(context.Background())
	a.exe, _ = os.Executable()
	if p, err := filepath.EvalSymlinks(a.exe); err == nil {
		a.exe = p
	}
	a.deb = strings.HasPrefix(a.exe, packaged)
	_ = os.Remove(a.box)
	if err := os.WriteFile(a.box, files.Box, 0o755); err != nil {
		return nil, err
	}
	a.polled = st.s.Polled
	if a.ghToken() != "" {
		a.gh.State = "wait"
	}
	if err := a.addUsed(); err != nil {
		return nil, err
	}
	return a, a.writeExtension()
}

func (a *App) named(k string) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.locks[k] == nil {
		a.locks[k] = &sync.Mutex{}
	}
	return a.locks[k]
}

func (a *App) repoLock(r string) *sync.Mutex { return a.named("repo/" + r) }

func (a *App) lock(review string) func() {
	m := a.named("review/" + review)
	m.Lock()
	return m.Unlock
}

func (a *App) send(kind, text string) {
	b, _ := json.Marshal(map[string]string{"type": kind, "text": text})
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.subs {
		select {
		case c <- string(b):
		default:
		}
	}
}

func (a *App) changed() { a.send("state", "") }

func (a *App) toast(t string) { a.send("toast", t) }

// safely turns a crash in f into an error, so that one action that goes wrong
// does not close the whole app with your terminals and servers.
func safely(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(os.Stderr, "WorkLens: %v\n%s", p, debug.Stack())
			err = fmt.Errorf("something went wrong inside WorkLens: %v", p)
		}
	}()
	return f()
}

// job runs a slow action in the background and shows its progress.
func (a *App) job(review string, f func(step func(string)) error) error {
	a.mu.Lock()
	if a.jobs[review] != "" {
		a.mu.Unlock()
		return errors.New("something is still running for this review; wait until it is done")
	}
	a.jobs[review] = "Starting"
	a.mu.Unlock()
	go func() {
		err := safely(func() error {
			return f(func(s string) {
				a.mu.Lock()
				a.jobs[review] = s
				a.mu.Unlock()
				a.changed()
			})
		})
		a.mu.Lock()
		delete(a.jobs, review)
		a.mu.Unlock()
		if err != nil {
			a.send("error", plainErr(err))
		}
		a.changed()
	}()
	a.changed()
	return nil
}

func (a *App) Loop() {
	go func() {
		a.ghRefresh()
		go a.ghKeep()
		if a.st.settings().PollMin > 0 {
			_ = a.checkClosed(true)
		}
		a.changed()
	}()
	go func() { _ = a.checkSkills() }()
	go a.keepUpdated()
	go func() { _ = a.tryBox(); a.changed() }()
	go func() {
		for _, r := range a.st.reviews() {
			if r.Dev != nil {
				_, _ = a.scan(r.Name)
			}
		}
	}()
	start := time.Now()
	for range time.Tick(time.Second) {
		if time.Since(start) < 3*time.Second {
			continue
		}
		s := a.st.settings()
		a.mu.Lock()
		code := due(s.PollMin, a.polled, a.pollErr != "")
		bots := s.RunbotAPI != "" && due(s.RunbotMin, a.botAt, a.botErr) // after a start always, as builds are not saved
		if bots {
			a.botAt = time.Now()
		}
		a.mu.Unlock()
		if bots {
			go func() { _ = a.checkBuilds("", false) }()
		}
		if code {
			a.checkNow(false)
		}
	}
}

// due tells whether it is time to look again, every so many minutes. After a
// failure it does not wait longer than an hour.
func due(every int, last time.Time, failed bool) bool {
	if failed {
		every = min(every, 60)
	}
	d := time.Since(last)
	return every > 0 && (d >= time.Duration(every)*time.Minute || d < 0)
}

func (a *App) checkNow(asked bool) int {
	defer a.checking(&a.polling)()
	l := a.named("poll")
	l.Lock()
	defer l.Unlock()
	n, err := a.poll()
	if derr := a.pollDev(); err == nil {
		err = derr
	}
	if perr := a.pollComments(); err == nil {
		err = perr
	}
	if cerr := a.checkClosed(asked); err == nil && cerr != nil {
		err = fmt.Errorf("could not check whether the PRs are still open: %w", cerr)
	}
	a.mu.Lock()
	a.polled, a.pollErr = time.Now(), ""
	if err != nil {
		a.pollErr = err.Error()
	}
	now := a.polled
	a.mu.Unlock()
	_ = a.st.edit(func(s *State) error { s.Polled = now; return nil })
	a.changed()
	return n
}

// mayClose tells whether the window may close now. Otherwise the window asks you
// first. If it could not even show the question, closing again does close it.
func (a *App) MayClose() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.asked && !a.closing.IsZero() { // the last question was not shown, or not yet
		return time.Since(a.closing) > 3*time.Second
	}
	a.closing, a.asked = time.Now(), false
	go a.send("quit", "")
	return false
}

func (a *App) Shutdown() {
	a.stopNotes()
	a.mu.Lock()
	l := slices.Collect(maps.Keys(a.servers))
	if a.stopDraft != nil {
		a.stopDraft()
	}
	if a.stopUp != nil {
		a.stopUp()
	}
	a.mu.Unlock()
	var wg sync.WaitGroup
	for _, k := range l {
		i := strings.LastIndex(k, "/")
		wg.Add(1)
		go func() { defer wg.Done(); a.stopServer(k[:i], k[i+1:]) }()
	}
	wg.Wait() // first the servers, because Odoo starts again when its terminal goes away
	a.terms.closeIf(func(string) bool { return true })
}

// AlreadyOpen brings the running window forward instead of starting twice.
func AlreadyOpen(dir string) bool {
	key := readKey(filepath.Join(dir, "state.json"))
	if key == "" {
		return false
	}
	r, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/ext/show", Port), nil)
	r.Header.Set("X-WorkLens", key)
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(r)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
