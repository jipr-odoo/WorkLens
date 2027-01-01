package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var notNameRe = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

type PR struct {
	Num        int       `json:"num"`
	Branch     string    `json:"branch"`
	Base       string    `json:"base"`
	Title      string    `json:"title"`
	Head       string    `json:"head"`  // PR commit checked out here, as it is on GitHub
	Local      string    `json:"local"` // what HEAD should be (differs from Head after a local rebase)
	Behind     int       `json:"behind"`
	Incoming   string    `json:"incoming"` // newer PR commit seen on GitHub, not checked out yet
	NewKind    string    `json:"newKind"`  // commits, rewritten, rebased
	NewCount   int       `json:"newCount"`
	NewLog     []string  `json:"newLog"`
	SeenAt     time.Time `json:"seenAt"`
	Conflict   bool      `json:"conflict"`
	ConflictIn []string  `json:"conflictIn"`
	Closed     bool      `json:"closed"`
	Merged     bool      `json:"merged"`
	ClosedOK   bool      `json:"closedOk"` // you chose to keep the review
	Bot        BotOpt    `json:"bot"`
	Clash      []Clash   `json:"clash"`   // conflicts the PR has with its target branch
	ClashAt    string    `json:"clashAt"` // the two commits that was found with
}

type Finding struct {
	ID        string `json:"id"`
	Num       int    `json:"num"` // what you call it, never used twice in a review
	Repo      string `json:"repo"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"startLine"`
	Severity  string `json:"severity"`
	Title     string `json:"title"`
	Comment   string `json:"comment"`
	Skill     string `json:"skill"`
	Status    string `json:"status"` // open, posted, dismissed; solved and gone are in the history
	Edited    bool   `json:"edited"`
	Code      []Line `json:"code"`

	Busy   string  `json:"busy"` // Claude works on it: ask or proof
	Talk   []Turn  `json:"talk"`
	Drop   bool    `json:"drop"` // Claude thinks it is not a real problem
	Before *Before `json:"before,omitempty"`
	Proof  *Proof  `json:"proof,omitempty"`

	Run    int     `json:"run"`  // the review that found it, from 1
	Kept   int     `json:"kept"` // the review after which you opened it again
	Solved *Solved `json:"solved,omitempty"`
}

type Comment struct {
	ID       string `json:"id"`
	Num      int    `json:"num"`
	Repo     string `json:"repo"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	By       string `json:"by"`
	Mine     bool   `json:"mine"`
	Body     string `json:"body"`
	Replies  []Note `json:"replies"`
	URL      string `json:"url"`
	Resolved bool   `json:"resolved"`
	Outdated bool   `json:"outdated"`
	Status   string `json:"status"` // changed, left, fixed, resolved; for a task open, answered, done, resolved
	Why      string `json:"why"`
	Was      string `json:"was"`
	Now      string `json:"now"`
	Checked  string `json:"checked"` // PR head the verdict belongs to

	// for a task
	At    time.Time `json:"at"`
	Asked time.Time `json:"asked"` // Claude got it, to change the code
	Draft string    `json:"draft"` // your reply, not posted yet
}

type Note struct {
	By   string `json:"by"`
	Body string `json:"body"`
}

type Review struct {
	Name        string            `json:"name"`
	Base        string            `json:"base"`
	PRs         map[string]*PR    `json:"prs"`
	Skills      []string          `json:"skills"`
	Extra       string            `json:"extra"`
	Runbot      string            `json:"runbot"`
	Findings    []*Finding        `json:"findings"`
	LastNum     int               `json:"lastNum"`  // the highest number a finding had
	LastNote    int               `json:"lastNote"` // and a comment
	Task        string            `json:"task"`     // its work task when you typed it: a number or a whole link
	Comments    []*Comment        `json:"comments"`
	Loaded      bool              `json:"loaded"` // comments were loaded at least once
	Runs        []Run             `json:"runs"`
	NewRun      bool              `json:"newRun"`     // Claude was started, so its next findings are of a new review
	ClosedSeen  bool              `json:"closedSeen"` // you opened it after its PRs were closed
	ClosedTold  bool              `json:"closedTold"` // you closed the message about that
	Reviewed    map[string]string `json:"reviewed"`   // repo -> PR head at the last finished review
	Seen        map[string]string `json:"seen"`       // repo/path -> PR head when ticked as viewed
	Port        int               `json:"port"`
	DB          string            `json:"db"`
	Modules     string            `json:"modules"`
	DBSource    string            `json:"dbSource"` // demo, empty, copy
	DBCopy      string            `json:"dbCopy"`
	DBCreated   bool              `json:"dbCreated"`   // WorkLens made this database, so it may offer to drop it
	BaseCreated bool              `json:"baseCreated"` // the same for the base branch's database of a UI review
	OldDBs      []string          `json:"oldDbs"`      // made by WorkLens under an earlier database name
	Installed   string            `json:"installed"`   // modules + heads of the last successful start
	Created     time.Time         `json:"created"`
	Dev         *Dev              `json:"dev,omitempty"` // set for a task of the Development page
}

type Settings struct {
	Root     string `json:"root"`
	Python   string `json:"python"`
	Venv     string `json:"venv"`    // already on in new terminals; empty: none
	PollMin  int    `json:"pollMin"` // 0: only when asked
	Theme    string `json:"theme"`
	Accent   string `json:"accent"`
	Bg       string `json:"bg"`
	BgStr    int    `json:"bgStr"`
	HasPhoto bool   `json:"hasPhoto"`
	Repos    []Repo `json:"repos"` // added next to community, enterprise and upgrade

	Set2      bool                `json:"set2"` // the settings below got their first values
	Nav       []string            `json:"nav"`  // order of the pages in the top bar
	Editor    string              `json:"editor"`
	EditorCmd string              `json:"editorCmd"`
	Ending    string              `json:"ending"`    // added to suggested branch names
	RunbotAPI string              `json:"runbotApi"` // empty: off
	RunbotMin int                 `json:"runbotMin"` // 0: only when asked
	RunbotBel bool                `json:"runbotBell"`
	Checks    []string            `json:"checks"`  // the default skills for a self review
	Coding    []string            `json:"coding"`  // for coding
	Reviews   []string            `json:"reviews"` // and for a review
	Set3      bool                `json:"set3"`    // see addUsed
	TaskURL   string              `json:"taskUrl"` // the number of a work task comes after it; empty: ask
	Pins      map[string][]string `json:"pins"`    // buttons next to the title, for work and dev; nil: the usual ones
	NoBox     bool                `json:"noBox"`   // run Claude without its sandbox where that does not work
}

type State struct {
	Reviews  []*Review `json:"reviews"`
	Settings Settings  `json:"settings"`
	ExtToken string    `json:"extToken"`
	Update   Update    `json:"update"`
	Polled   time.Time `json:"polled"` // the last look for new code
}

type Store struct {
	mu   sync.Mutex
	file string
	s    State
}

func openStore(dir string) (*Store, error) {
	st := &Store{file: filepath.Join(dir, "state.json")}
	b, err := os.ReadFile(st.file)
	if err == nil {
		if err := json.Unmarshal(b, &st.s); err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", st.file, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	d := &st.s.Settings
	home, _ := os.UserHomeDir()
	if d.Root == "" {
		*d = Settings{Root: filepath.Join(home, "odoo"), Theme: "system", Accent: "#0b5d63", Bg: "code", BgStr: 12}
	}
	if !d.Set2 {
		d.Set2, d.Nav, d.Editor, d.RunbotAPI, d.RunbotMin, d.RunbotBel = true, []string{"work", "dev", "skills"}, "code", runbotAPI, 0, true
	}
	if d.Python == "" {
		d.Python = filepath.Join(d.Root, ".venv/bin/python")
	}
	if st.s.ExtToken == "" {
		st.s.ExtToken = randHex(24)
	}
	for _, r := range st.s.Reviews {
		r.fill()
		for _, f := range r.Findings {
			f.Busy = "" // no Claude is open yet
		}
		if r.Dev != nil && r.Dev.Tests != nil && r.Dev.Tests.State == "running" { // the app was closed during the tests
			r.Dev.Tests.State = "stopped"
		}
	}
	setRepos(d.Repos)
	return st, st.save()
}

func (r *Review) fill() {
	if r.PRs == nil {
		r.PRs = map[string]*PR{}
	}
	if r.Seen == nil {
		r.Seen = map[string]string{}
	}
	if r.Reviewed == nil {
		r.Reviewed = map[string]string{}
	}
	if r.Skills == nil {
		r.Skills = []string{}
	}
	if r.Findings == nil {
		r.Findings = []*Finding{}
	}
	if r.Comments == nil {
		r.Comments = []*Comment{}
	}
	if r.Runs == nil {
		r.Runs = []Run{}
	}
	if r.Dev == nil && len(r.Runs) == 0 && (len(r.Findings) > 0 || len(r.Reviewed) > 0) { // from before the history
		r.Runs = append(r.Runs, Run{r.Created})
	}
	for _, f := range r.Findings {
		f.Run = max(1, f.Run)
	}
	r.number()
	if r.Dev != nil {
		r.Dev.fill()
	}
}

// number gives findings and comments without a number the next free one.
func (r *Review) number() {
	for _, f := range r.Findings {
		r.LastNum = max(r.LastNum, f.Num)
	}
	for _, f := range r.Findings {
		if f.Num == 0 {
			r.LastNum++
			f.Num = r.LastNum
		}
	}
	for _, c := range r.Comments {
		r.LastNote = max(r.LastNote, c.Num)
	}
	for _, c := range r.Comments {
		if c.Num == 0 {
			r.LastNote++
			c.Num = r.LastNote
		}
	}
}

// setComments takes the comments that are on GitHub now. Those you had keep their number.
func (r *Review) setComments(l []*Comment) {
	for _, c := range l {
		for _, o := range r.Comments {
			if o.ID == c.ID {
				c.Num = o.Num
			}
		}
	}
	r.Comments = l
	r.number()
}

// save writes the state atomically. The caller holds mu (or is the only user).
func (st *Store) save() error {
	b, err := json.MarshalIndent(&st.s, "", " ")
	if err != nil {
		return err
	}
	tmp := st.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.file)
}

// edit runs f on the state under the lock and saves when f succeeds.
func (st *Store) edit(f func(*State) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := f(&st.s); err != nil {
		return err
	}
	return st.save()
}

func (s *State) find(name string) *Review {
	for _, r := range s.Reviews {
		if r.Name == name {
			return r
		}
	}
	return nil
}

func (st *Store) editReview(name string, f func(*Review) error) error {
	return st.edit(func(s *State) error {
		r := s.find(name)
		if r == nil {
			return fmt.Errorf("review %s does not exist", name)
		}
		return f(r)
	})
}

// review returns a deep copy, safe to use without the lock.
func (st *Store) review(name string) (*Review, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	r := st.s.find(name)
	if r == nil {
		return nil, fmt.Errorf("review %s does not exist", name)
	}
	return clone(r), nil
}

func (st *Store) reviews() []*Review {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []*Review{}
	for _, r := range st.s.Reviews {
		out = append(out, clone(r))
	}
	return out
}

func (st *Store) settings() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return *clone(&st.s.Settings)
}

func clone[T any](v *T) *T {
	b, _ := json.Marshal(v)
	n := new(T)
	_ = json.Unmarshal(b, n)
	if r, ok := any(n).(*Review); ok {
		r.fill()
	}
	return n
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,80}$`)
var branchRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.~/+-]{0,200}$`)
var dbRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,60}$`)
var shaRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

func slugify(s string) string {
	s = notNameRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-._")
	if len(s) > 70 {
		s = s[:70]
	}
	return s
}

// baseOf is the branch a repository is compared with and rebased on.
// upgrade only has master, whatever version the other two target.
func (r *Review) baseOf(repo string) string {
	if p := r.PRs[repo]; p != nil && p.Base != "" {
		return p.Base
	}
	if r.Dev != nil && r.Dev.Bases[repo] != "" {
		return r.Dev.Bases[repo]
	}
	if repo == "upgrade" {
		return "master"
	}
	return r.Base
}

func (r *Review) finding(id string) (*Finding, error) {
	for _, f := range r.Findings {
		if f.ID == id {
			return f, nil
		}
	}
	return nil, errors.New("that finding is gone")
}

func (r *Review) repos() []string {
	return slices.SortedFunc(maps.Keys(r.PRs), func(x, y string) int { return idx(x) - idx(y) })
}

func idx(repo string) int {
	l := repoNames()
	if i := slices.Index(l, repo); i >= 0 {
		return i
	}
	return len(l)
}

func readKey(file string) string {
	var s struct {
		ExtToken string `json:"extToken"`
	}
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return ""
	}
	return s.ExtToken
}
