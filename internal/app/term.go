package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
)

const keepOutput = 400 << 10

// Term is one terminal. It keeps running when nobody looks at it, and replays
// its recent output when a view attaches.
type Term struct {
	mu     sync.Mutex
	f      *os.File
	cmd    *exec.Cmd
	buf    []byte
	views  map[chan []byte]bool
	done   chan struct{}
	exited bool
	last   time.Time           // of the last output
	sent   int64               // all output so far
	stop   time.Time           // of the last Ctrl+C or Ctrl+\ you pressed
	head   string              // for Claude: what was checked out when it started
	login  bool                // it is Claude's sign in
	bare   bool                // Claude runs without its sandbox
	words  func(string) string // changes the messages for a Claude outside the sandbox
}

type Terms struct {
	mu sync.Mutex
	m  map[string]*Term // review + "/" + kind
}

func (t *Terms) get(key string) *Term {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[key]
}

// openTerm is the terminal of the Claude that is open for a review, or nil.
func (a *App) openTerm(name string) *Term {
	if t := a.terms.get(name + "/claude"); t != nil && t.alive() {
		return t
	}
	return nil
}

func (a *App) stopClaude(name string) {
	if t := a.openTerm(name); t != nil {
		t.kill()
	}
}

// start runs cmd in a new terminal, replacing a finished one with the same key.
func (t *Terms) start(key string, cmd *exec.Cmd, onExit func()) (*Term, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if o := t.m[key]; o != nil && o.alive() {
		return nil, errors.New("that terminal is already open")
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 34, Cols: 120})
	if err != nil {
		return nil, err
	}
	n := &Term{f: f, cmd: cmd, views: map[chan []byte]bool{}, done: make(chan struct{})}
	t.m[key] = n
	go n.pump(onExit)
	return n, nil
}

func (t *Term) alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.exited
}

func (t *Term) pump(onExit func()) {
	b := make([]byte, 32<<10)
	for {
		n, err := t.f.Read(b)
		if n > 0 {
			t.emit(append([]byte(nil), b[:n]...))
		}
		if err != nil {
			break
		}
	}
	_ = t.cmd.Wait()
	t.emit([]byte("\r\n\x1b[2m[This terminal has ended]\x1b[0m\r\n"))
	t.mu.Lock()
	t.exited = true
	for v := range t.views {
		close(v)
		delete(t.views, v)
	}
	t.mu.Unlock()
	t.f.Close()
	close(t.done)
	if onExit != nil {
		onExit()
	}
}

func (t *Term) emit(b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last = time.Now()
	t.sent += int64(len(b))
	if t.buf = append(t.buf, b...); len(t.buf) > keepOutput {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-keepOutput:]...)
	}
	for v := range t.views {
		select {
		case v <- b:
		default: // a view that cannot keep up is dropped and reconnects
			close(v)
			delete(t.views, v)
		}
	}
}

func (t *Term) size() int64 { t.mu.Lock(); defer t.mu.Unlock(); return t.sent }

// since gives the output after a size, as far as it is still kept.
func (t *Term) since(size int64) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Clone(t.buf[max(0, len(t.buf)-int(t.sent-size)):])
}

func (t *Term) stoppedAfter(at time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stop.After(at)
}

// quiet tells whether the terminal has shown something and is done with it.
func (t *Term) quiet(d time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.last.IsZero() && time.Since(t.last) > d
}

func (t *Term) kill() {
	if !t.alive() {
		return
	}
	_ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGHUP)
	select {
	case <-t.done:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-t.done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (t *Terms) closeReview(name string) {
	t.closeIf(func(k string) bool { return strings.HasPrefix(k, name+"/") })
}

func (t *Terms) closeIf(f func(string) bool) {
	t.mu.Lock()
	var l []*Term
	for k, x := range t.m {
		if f(k) {
			l = append(l, x)
			delete(t.m, k)
		}
	}
	t.mu.Unlock()
	var wg sync.WaitGroup
	for _, x := range l {
		wg.Add(1)
		go func() { defer wg.Done(); x.kill() }()
	}
	wg.Wait()
}

func (a *App) wsTerm(w http.ResponseWriter, r *http.Request) {
	name, kind := r.URL.Query().Get("review"), r.URL.Query().Get("kind")
	rev, err := a.st.review(name)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	key := name + "/" + kind
	t := a.terms.get(key)
	if kind == "claude" {
		if t == nil {
			http.Error(w, "Claude has not been started", 404)
			return
		}
	} else if kind == "server" || kind == "server-base" {
		s, err := a.serverTerm(name, map[bool]string{true: "base", false: "pr"}[kind == "server-base"])
		if err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		t = s.term
	} else if t == nil || !t.alive() {
		if idx(kind) == len(repoNames()) || !exists(a.wt(rev.Name, kind)) {
			http.Error(w, "no such worktree", 404)
			return
		}
		c, err := a.shell(a.wt(rev.Name, kind))
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if t, err = a.terms.start(key, c, nil); err != nil {
			if t = a.terms.get(key); t == nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
	}
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == a.origin() }}
	c, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetReadLimit(4 << 20)
	v := make(chan []byte, 512)
	t.mu.Lock()
	past := append([]byte(nil), t.buf...)
	if t.exited {
		close(v)
	} else {
		t.views[v] = true
	}
	t.mu.Unlock()
	go func() {
		if len(past) > 0 {
			_ = c.WriteMessage(websocket.BinaryMessage, past)
		}
		for b := range v {
			_ = c.SetWriteDeadline(time.Now().Add(20 * time.Second))
			if c.WriteMessage(websocket.BinaryMessage, b) != nil {
				break
			}
		}
		_ = c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(1000, ""))
	}()
	for {
		mt, b, err := c.ReadMessage()
		if err != nil {
			break
		}
		if mt == websocket.TextMessage {
			var s struct{ Cols, Rows uint16 }
			if json.Unmarshal(b, &s) == nil && s.Cols > 1 && s.Rows > 1 {
				_ = pty.Setsize(t.f, &pty.Winsize{Rows: s.Rows, Cols: s.Cols})
			}
		} else {
			if bytes.ContainsAny(b, "\x03\x1c") {
				t.mu.Lock()
				t.stop = time.Now()
				t.mu.Unlock()
			}
			_, _ = t.f.Write(b)
		}
	}
	t.mu.Lock()
	if t.views[v] {
		delete(t.views, v)
		close(v)
	}
	t.mu.Unlock()
}
