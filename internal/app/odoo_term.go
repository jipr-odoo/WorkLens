package app

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The terminal of the Server tab. It is your own shell in the code of the
// review or task. Start server types the command there, so you can stop it with
// Ctrl+C, change the command and run it again. WorkLens looks at which program
// runs in it, so a server that you start by hand is seen too.

const typedWait = 20 * time.Second // for a typed command to become a program

func termOf(kind string) string {
	if kind == "base" {
		return "server-base"
	}
	return "server"
}

func (a *App) serverDir(name, kind string) string {
	d := a.reviewDir(name)
	if kind == "base" {
		d = filepath.Join(d, "base")
	}
	return filepath.Join(d, "community")
}

// serverTerm gives the open server terminal of a review or task, or opens one.
func (a *App) serverTerm(name, kind string) (*Server, error) {
	l := a.named("term/" + name + "/" + kind)
	l.Lock()
	defer l.Unlock()
	old := a.server(name, kind)
	if old != nil && old.term.alive() {
		return old, nil
	}
	dir := a.serverDir(name, kind)
	if !exists(dir) {
		return nil, errors.New("there is no community code here")
	}
	c, err := a.shell(dir, odooEnv(a.st.settings().Python)...)
	if err != nil {
		return nil, err
	}
	t, err := a.terms.start(name+"/"+termOf(kind), c, nil)
	if err != nil {
		return nil, err
	}
	s := &Server{state: "stopped", term: t}
	a.mu.Lock()
	a.servers[name+"/"+kind] = s
	a.mu.Unlock()
	go a.watchServer(name, kind, s)
	if old.status() != "stopped" {
		a.changed()
	}
	return s, nil
}

// typeStart types the start command into the server terminal.
func (a *App) typeStart(name, kind string, args []string, port int, stamp string) error {
	s, err := a.serverTerm(name, kind)
	if err != nil {
		return err
	}
	if s.term.busy() {
		return errors.New("another program is running in the server terminal. Stop it there with Ctrl+C first")
	}
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end) && !s.term.quiet(250*time.Millisecond); { // a new shell shows its prompt first
		time.Sleep(50 * time.Millisecond)
	}
	words := []string{}
	for _, x := range args {
		words = append(words, quote(x))
	}
	s.mu.Lock()
	s.state, s.port, s.stamp, s.typed, s.mark = "starting", port, stamp, time.Now(), s.term.size()
	s.mu.Unlock()
	// Ctrl+E and Ctrl+U clear what is already on the line
	_, err = s.term.f.WriteString("\x05\x15" + strings.Join(words, " ") + "\r")
	return err
}

// watchServer follows what runs in a server terminal until it is closed.
func (a *App) watchServer(name, kind string, s *Server) {
	sh := s.term.cmd.Process.Pid
	for {
		open := true
		select {
		case <-s.term.done:
			open = false
		case <-time.After(300 * time.Millisecond):
		}
		pid, args := 0, []string(nil)
		if open {
			pid, args = odooIn(sh)
		}
		s.mu.Lock()
		was := s.state
		switch {
		case pid != 0 && pid != s.pid:
			s.pid, s.since, s.once = pid, time.Now(), slices.Contains(args, "--stop-after-init")
			if s.typed.IsZero() { // you started it by hand
				s.stamp, s.mark = "", s.term.size()
				if p := portIn(args); p > 0 {
					s.port = p
				}
				go a.ownsDB(name, kind, args)
			}
			s.typed, s.state = time.Time{}, "starting"
			go a.untilReady(name, kind, s, pid)
		case pid == 0 && s.pid != 0:
			if s.up() {
				if s.state = "failed"; s.once || !open || s.term.stoppedAfter(s.since) {
					s.state = "stopped"
				}
			}
			s.pid = 0
		case pid == 0 && !s.typed.IsZero() && (!open || s.term.stoppedAfter(s.typed)):
			s.typed, s.state = time.Time{}, "stopped"
		case pid == 0 && !s.typed.IsZero() && time.Since(s.typed) > typedWait:
			s.typed, s.state = time.Time{}, "failed"
		}
		now := s.state
		s.mu.Unlock()
		if was != now {
			a.changed()
		}
		if !open {
			return
		}
	}
}

// ownsDB remembers that a server you started by hand makes the database of this
// review or task, so that WorkLens deletes it together with the rest.
func (a *App) ownsDB(name, kind string, args []string) {
	rev, err := a.st.review(name)
	if err != nil {
		return
	}
	db := rev.DB
	if kind == "base" {
		db += "_base"
	}
	if !slices.Contains(args, db) && !slices.Contains(args, "--database="+db) {
		return
	}
	if there, err := hasDB(db); err == nil && !there {
		a.madeDB(name, kind)
	}
}

func (a *App) madeDB(name, kind string) {
	_ = a.st.editReview(name, func(r *Review) error {
		r.DBCreated, r.BaseCreated = r.DBCreated || kind == "pr", r.BaseCreated || kind == "base"
		return nil
	})
}

// untilReady waits until the Odoo with this process number answers.
func (a *App) untilReady(name, kind string, s *Server, pid int) {
	cl := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		time.Sleep(1200 * time.Millisecond)
		s.mu.Lock()
		port, stamp, mark, same := s.port, s.stamp, s.mark, s.pid == pid && s.state == "starting"
		s.mu.Unlock()
		if !same {
			return
		}
		r, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/web/login", port))
		if err != nil {
			continue
		}
		r.Body.Close()
		log := s.term.since(mark)
		broken := bytes.Contains(log, []byte("Failed to load registry")) || bytes.Contains(log, []byte("Failed to initialize database"))
		if !broken && r.StatusCode >= 400 {
			continue
		}
		s.mu.Lock()
		if same = s.pid == pid && s.state == "starting"; same {
			s.state = map[bool]string{true: "failed", false: "running"}[broken]
		}
		s.mu.Unlock()
		if !same {
			return
		}
		if broken { // Odoo keeps running without a usable database
			s.term.emit([]byte("\r\n\x1b[31mOdoo could not load the database, so WorkLens stopped the server. The reason is in the log above.\x1b[0m\r\n"))
			_ = syscall.Kill(-pid, syscall.SIGTERM)
			a.changed()
			return
		}
		if kind == "pr" && stamp != "" {
			_ = a.st.editReview(name, func(r *Review) error { r.Installed = stamp; return nil })
		}
		a.changed()
		a.toast(fmt.Sprintf("Server ready at localhost:%d", port))
		return
	}
}

// stopTyped stops the Odoo in a server terminal. The terminal stays open.
func (a *App) stopTyped(s *Server) {
	s.mu.Lock()
	pid, waiting := s.pid, !s.typed.IsZero()
	if s.up() {
		s.state = "stopped"
	}
	s.typed = time.Time{}
	s.mu.Unlock()
	if waiting && pid == 0 {
		_, _ = s.term.f.WriteString("\x03")
		for end := time.Now().Add(time.Second); pid == 0 && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			pid, _ = odooIn(s.term.cmd.Process.Pid) // it may have started just now
		}
	}
	if pid != 0 {
		gone := func(limit time.Duration) bool {
			for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if now, _ := odooIn(s.term.cmd.Process.Pid); now != pid {
					return true
				}
			}
			return false
		}
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		_ = syscall.Kill(-pid, syscall.SIGCONT) // Ctrl+Z may have paused it
		if !gone(6 * time.Second) {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			gone(2 * time.Second)
		}
	}
	a.changed()
}

// ---- which programs run in a shell ----

// odooIn finds an Odoo server among the programs that a shell started.
func odooIn(shell int) (int, []string) {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", shell, shell))
	for _, f := range strings.Fields(string(b)) {
		c, _ := os.ReadFile("/proc/" + f + "/cmdline")
		args := strings.Split(strings.TrimRight(string(c), "\x00"), "\x00")
		if isServer(args) {
			pid, _ := strconv.Atoi(f)
			return pid, args
		}
	}
	return 0, nil
}

// isServer tells an Odoo server from odoo-bin shell and from an editor that
// shows odoo-bin.
func isServer(args []string) bool {
	i := slices.IndexFunc(args, func(s string) bool { return filepath.Base(s) == "odoo-bin" })
	if i < 0 || i > 0 && !strings.HasPrefix(filepath.Base(args[0]), "python") {
		return false
	}
	return i+1 == len(args) || strings.HasPrefix(args[i+1], "-") || args[i+1] == "server"
}

// portIn reads the port from Odoo's options.
func portIn(args []string) int {
	port := 8069
	for i, x := range args {
		v, ok := strings.CutPrefix(x, "--http-port=")
		if !ok && (x == "--http-port" || x == "-p") && i+1 < len(args) {
			v, ok = args[i+1], true
		} else if !ok && !strings.HasPrefix(x, "--") {
			v, ok = strings.CutPrefix(x, "-p")
		}
		if n, err := strconv.Atoi(v); ok && err == nil {
			port = n // the last one counts, as for Odoo
		}
	}
	return port
}

// busy tells whether a program runs in the foreground of the terminal's shell.
func (t *Term) busy() bool {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", t.cmd.Process.Pid))
	f := strings.Fields(string(b[bytes.LastIndexByte(b, ')')+1:])) // state ppid pgrp session tty tpgid
	return len(f) > 5 && f[5] != f[2] && f[5] != "-1"
}
