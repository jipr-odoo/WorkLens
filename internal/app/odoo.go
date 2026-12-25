package app

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var modsRe = regexp.MustCompile(`^[a-z0-9_,]*$`)

const waitShort = 60 * time.Second

type Server struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	port  int
	log   []byte
	state string // starting, running, stopped, failed
	done  chan struct{}
}

func (s *Server) status() string {
	if s == nil {
		return "stopped"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// on tells whether the program runs or is about to.
func (s *Server) on() bool {
	st := s.status()
	return st == "starting" || st == "running"
}

func (s *Server) Write(b []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log = append(s.log, b...); len(s.log) > 300<<10 {
		s.log = append([]byte(nil), s.log[len(s.log)-200<<10:]...)
	}
	return len(b), nil
}

func (a *App) server(name, kind string) *Server {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.servers[name+"/"+kind]
}

func portFree(p int) bool {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func (a *App) freePort() int {
	used := map[int]bool{8072: true} // Odoo's default second port
	for _, r := range a.st.reviews() {
		used[r.Port], used[r.Port+500] = true, true
	}
	for p := 8070; p < 8900; p++ {
		if !used[p] && portFree(p) && portFree(p+1000) {
			return p
		}
	}
	return 8070
}

func databases() ([]string, error) {
	out, err := run(waitShort, "", "psql", "-d", "postgres", "-Atc", "select datname from pg_database where not datistemplate and datname <> 'postgres' order by 1")
	return strings.Fields(out), err
}

func hasDB(n string) (bool, error) {
	l, err := databases()
	return slices.Contains(l, n), err
}

func (a *App) filestore(db string) string {
	return filepath.Join(a.home, ".local/share/Odoo/filestore", db)
}

// dropDB deletes a database and its filestore. Callers make sure that WorkLens
// created it. When PostgreSQL refuses, the filestore stays too.
func (a *App) dropDB(db string) error {
	if !dbRe.MatchString(db) || db == "postgres" {
		return errors.New("that database cannot be deleted")
	}
	ok, err := hasDB(db)
	if err != nil {
		return fmt.Errorf("PostgreSQL could not be reached: %w", err)
	}
	if ok {
		if _, err := run(waitShort, "", "dropdb", "--", db); err != nil {
			if strings.Contains(err.Error(), "being accessed by other users") {
				return fmt.Errorf("the database %s is still used by another program. Close it and try again", db)
			}
			return err
		}
	}
	return os.RemoveAll(a.filestore(db))
}

// canStart checks what every start of Odoo needs.
func canStart(py, db string, port int) error {
	switch {
	case !exists(py):
		return fmt.Errorf("Python for Odoo was not found at %s. Change it in Settings", py)
	case !dbRe.MatchString(db):
		return errors.New("use lowercase letters, numbers and _ for the database name")
	case port < 1024 || port > 60000:
		return errors.New("choose a port between 1024 and 60000")
	case !portFree(port):
		return fmt.Errorf("port %d is already used by another program; choose another one in the Server tab", port)
	}
	return nil
}

func (a *App) startServer(name, kind string) error {
	if a.server(name, kind).on() {
		return nil
	}
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	dir, db, port := a.reviewDir(name), rev.DB, rev.Port
	if kind == "base" {
		dir, db, port = filepath.Join(dir, "base"), rev.DB+"_base", rev.Port+500
	}
	py := a.st.settings().Python
	if err := canStart(py, db, port); err != nil {
		return err
	}
	if rev.Dev != nil && strings.TrimSpace(rev.Modules) == "" {
		rev.Modules = strings.Join(a.devModules(rev), ",")
	}
	mods := strings.Join(strings.FieldsFunc(rev.Modules, func(r rune) bool { return r == ',' || r == ' ' }), ",")
	if !modsRe.MatchString(mods) {
		return errors.New("module names may only use lowercase letters, numbers and _, separated by commas")
	}
	args, has, more, err := a.odooArgs(rev, dir, db, port)
	if err != nil {
		return err
	}
	if kind == "base" { // the base branch may not have a module the PR adds
		keep := []string{}
		for _, m := range strings.Split(mods, ",") {
			if exists(filepath.Join(dir, "community/addons", m, "__manifest__.py")) || exists(filepath.Join(dir, "enterprise", m, "__manifest__.py")) || slices.ContainsFunc(more, func(d string) bool { return exists(filepath.Join(d, m, "__manifest__.py")) }) {
				keep = append(keep, m)
			}
		}
		mods = strings.Join(keep, ",")
	}
	if mods == "" {
		mods = "base"
	}
	there, err := hasDB(db)
	if err != nil {
		return fmt.Errorf("PostgreSQL could not be reached: %w", err)
	}
	made := false
	if !there && kind == "pr" && rev.DBSource == "copy" {
		if !dbRe.MatchString(strings.ToLower(rev.DBCopy)) {
			return errors.New("choose the database to copy")
		}
		if err := a.copyDB(rev.DBCopy, db); err != nil {
			return err
		}
		made = true
		there = true
		args = append(args, "-u", mods)
	} else if !there {
		made = true
		args = append(args, "-i", mods)
		demo := rev.DBSource != "empty"
		if has("--with-demo") && demo {
			args = append(args, "--with-demo")
		} else if !has("--with-demo") && !demo {
			args = append(args, "--without-demo=all")
		}
	}
	now := mods + " " + a.codeStamp(rev)
	if there && !made && kind == "pr" && rev.Installed != now {
		args = append(args, "-i", mods, "-u", mods) // new modules or new code since the last start
	}
	c := odooCmd(py, dir, args)
	s := &Server{cmd: c, port: port, state: "starting", done: make(chan struct{})}
	c.Stdout, c.Stderr = s, s
	c.WaitDelay = 3 * time.Second
	fmt.Fprintf(s, "$ odoo-bin %s\n", strings.Join(args[1:], " "))
	if err := c.Start(); err != nil {
		return err
	}
	if made {
		_ = a.st.editReview(name, func(r *Review) error {
			r.DBCreated, r.BaseCreated = r.DBCreated || kind == "pr", r.BaseCreated || kind == "base"
			return nil
		})
	}
	a.mu.Lock()
	a.servers[name+"/"+kind] = s
	a.mu.Unlock()
	go func() {
		err := c.Wait()
		s.mu.Lock()
		if s.state != "stopped" && s.state != "failed" {
			s.state = "failed"
			s.log = append(s.log, fmt.Sprintf("\nThe server stopped by itself (%v).\n", err)...)
		}
		s.mu.Unlock()
		close(s.done)
		a.changed()
	}()
	go func() {
		cl := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		for {
			select {
			case <-s.done:
				return
			case <-time.After(1200 * time.Millisecond):
			}
			r, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/web/login", port))
			if err != nil {
				continue
			}
			r.Body.Close()
			s.mu.Lock()
			broken := s.state == "starting" && (bytes.Contains(s.log, []byte("Failed to load registry")) || bytes.Contains(s.log, []byte("Failed to initialize database")))
			if broken { // Odoo keeps running without a usable database
				s.state = "failed"
				s.log = append(s.log, "\nOdoo could not load the database, so WorkLens stopped the server. The reason is in the log above.\n"...)
			}
			s.mu.Unlock()
			if broken {
				_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
				a.changed()
				return
			}
			if r.StatusCode >= 400 {
				continue
			}
			s.mu.Lock()
			if s.state == "starting" {
				s.state = "running"
			}
			s.mu.Unlock()
			if kind == "pr" {
				_ = a.st.editReview(name, func(r *Review) error { r.Installed = now; return nil })
			}
			a.changed()
			a.toast(fmt.Sprintf("Server ready at localhost:%d", port))
			return
		}
	}()
	a.changed()
	return nil
}

// odooArgs are the options every Odoo program of a review starts with.
func (a *App) odooArgs(rev *Review, dir, db string, port int) (args []string, has func(string) bool, more []string, err error) {
	for _, repo := range a.extraTrees(rev) { // addons of repositories you added
		more = append(more, addonDirs(filepath.Join(dir, repo))...)
	}
	comm, ent := filepath.Join(dir, "community"), filepath.Join(dir, "enterprise")
	opts, err := os.ReadFile(filepath.Join(comm, "odoo/tools/config.py"))
	if err != nil {
		return nil, nil, nil, err
	}
	has = func(o string) bool {
		return strings.Contains(string(opts), `"`+o+`"`) || strings.Contains(string(opts), `'`+o+`'`)
	}
	addons := filepath.Join(comm, "addons")
	if exists(ent) {
		addons = ent + "," + addons
	}
	if len(more) > 0 {
		addons = strings.Join(more, ",") + "," + addons
	}
	args = []string{filepath.Join(comm, "odoo-bin"), "-d", db, "--addons-path=" + addons, "--db-filter=^" + regexp.QuoteMeta(db) + "$",
		"--http-port=" + strconv.Itoa(port), "--http-interface=127.0.0.1", "--workers=0", "--max-cron-threads=0"}
	if has("--gevent-port") {
		args = append(args, "--gevent-port="+strconv.Itoa(port+1000))
	} else if has("--longpolling-port") {
		args = append(args, "--longpolling-port="+strconv.Itoa(port+1000))
	}
	return args, has, more, nil
}

func odooCmd(py, dir string, args []string) *exec.Cmd {
	c := exec.Command(py, args...)
	c.Dir = filepath.Join(dir, "community")
	c.Env = append(os.Environ(), "PATH="+filepath.Dir(py)+":"+os.Getenv("PATH"), "PYTHONUNBUFFERED=1", "PYTHONDONTWRITEBYTECODE=1")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return c
}

func (a *App) copyDB(from, to string) error {
	if _, err := run(20*time.Minute, "", "createdb", "-T", from, "--", to); err != nil {
		// a template must have no connections, so copy the slow way when it is in use
		if _, err := run(waitShort, "", "createdb", "--", to); err != nil {
			return err
		}
		if _, err := run(30*time.Minute, "", "bash", "-c", `set -o pipefail; pg_dump --no-owner -- "$1" | psql -q -v ON_ERROR_STOP=1 -d "$2" >/dev/null`, "copy", from, to); err != nil {
			_, _ = run(waitShort, "", "dropdb", "--", to)
			return fmt.Errorf("could not copy %s: %w", from, err)
		}
	}
	if exists(a.filestore(from)) {
		if _, err := run(20*time.Minute, "", "cp", "-a", "--reflink=auto", "--", a.filestore(from), a.filestore(to)); err != nil {
			return err
		}
	}
	return nil
}

// stopServers stops everything of Odoo that runs for a review or task.
func (a *App) stopServers(name string) {
	for _, kind := range []string{"pr", "base", "test"} {
		a.stopServer(name, kind)
	}
}

func (a *App) stopServer(name, kind string) {
	s := a.server(name, kind)
	if s == nil {
		return
	}
	s.mu.Lock()
	run := s.state == "starting" || s.state == "running"
	if run {
		s.state = "stopped"
	}
	s.mu.Unlock()
	if !run {
		return
	}
	_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-s.done:
	case <-time.After(6 * time.Second):
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		<-s.done
	}
	a.changed()
}

// skillWithServers prepares both sides (PR and base branch, each with its own server)
// and then opens Claude with the skill. Claude stays in the sandbox and
// reaches just those two servers.
func (a *App) skillWithServers(name, skillName string, restart bool, step func(string)) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	skill, err := a.skill(skillName)
	if err != nil {
		return err
	}
	if a.openTerm(name) != nil && !restart {
		return errRunning
	}
	step("Creating the base worktrees")
	unlock := a.lock(name)
	err = each(append([]string{"community", "enterprise"}, rev.extras()...), func(repo string) error {
		to := filepath.Join(a.reviewDir(name), "base", repo)
		if exists(to) || !exists(a.mainRepo(repo)) {
			return nil
		}
		at := baseRef(rev.baseOf(repo))
		if rev.PRs[repo] != nil {
			mb, err := a.mergeBase(rev, repo)
			if err != nil {
				return err
			}
			at = mb
		}
		_, err := git(a.mainRepo(repo), "worktree", "add", "--quiet", "--detach", to, at)
		return err
	})
	unlock()
	if err != nil {
		return err
	}
	for _, k := range []string{"pr", "base"} {
		step("Starting the " + map[string]string{"pr": "PR", "base": "base branch"}[k] + " server; the first start installs the modules")
		if err := a.startServer(name, k); err != nil {
			return err
		}
		for limit := time.Now().Add(25 * time.Minute); ; time.Sleep(time.Second) {
			st := a.server(name, k).status()
			if st == "running" {
				break
			}
			if st != "starting" || time.Now().After(limit) {
				return fmt.Errorf("the %s server did not start; see its log in the Server tab", k)
			}
		}
	}
	root := a.st.settings().Root
	msg := fmt.Sprintf("/%s %s. WorkLens already did the setup, so replace the skill's steps for branches, databases and servers with this: "+
		"CURRENT is http://localhost:%d (database %s, code in %s/community and %s/enterprise). BEFORE is http://localhost:%d (database %s_base, code in %s/base/community and %s/base/enterprise). "+
		"Both have user admin with password admin. Never check out branches, start servers or use psql or odoo-bin shell; add test data through the web client or /web/dataset/call_kw. "+
		"Put the scratch files in /tmp. Save the final files (pictures, GIFs, videos, notes) in %s/%s/outputs instead of the project root, and skip any question about deleting them. When you make before and after pictures, name them <number>_<slug>_before and <number>_<slug>_current.",
		skill.Name, prList(rev), rev.Port, rev.DB, root, root, rev.Port+500, rev.DB, root, root, root, outName)
	return a.launch(rev, msg, restart, []int{rev.Port, rev.Port + 500}, true)
}
