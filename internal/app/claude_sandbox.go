package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"worklens/internal/gate"
)

// The sandbox that Claude runs in.

func (a *App) outDir(name string) string { return filepath.Join(a.dir, "out", name) }

const outName = "worklens-out" // how that folder is called inside the sandbox

// sandbox builds the bwrap command for Claude. Inside it:
//   - the PR worktrees stand in for ~/odoo/community, enterprise and upgrade,
//     read-only, so skills written for that layout review the PR as they are;
//   - your skills are there at their usual places, read-only;
//   - the rest of your home folder, SSH keys, GitHub login, databases, screen
//     and local network do not exist. A review reaches only its own Odoo server;
//   - the only writable places are temporary, except the output folder and the
//     part of ~/.claude where Claude renews its login.
//
// For a task of the Development page whose plan you approved, the worktrees are
// writable. Their git data never is, so Claude cannot commit or push.
func (a *App) sandbox(rev *Review, gw *gate.Gate, ports []int, withBase bool, claude []string) (*exec.Cmd, func(), error) {
	bw, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, nil, errors.New("bwrap is not installed, and WorkLens never runs Claude without it. Install it with: sudo apt install bubblewrap")
	}
	bin := filepath.Join(a.home, ".local/bin/claude")
	if !exists(bin) {
		return nil, nil, errors.New("Claude Code was not found in ~/.local/bin")
	}
	root, h := a.st.settings().Root, a.home
	args := []string{"--clearenv", "--unshare-all", "--die-with-parent", "--hostname", "worklens"}
	add := func(x ...string) { args = append(args, x...) }
	ro := func(src, dst string) {
		if exists(src) {
			add("--ro-bind", src, dst)
		}
	}
	env := map[string]string{
		"HOME": h, "USER": os.Getenv("USER"), "LOGNAME": os.Getenv("USER"), "PATH": h + "/.local/bin:/usr/local/bin:/usr/bin:/bin",
		"TERM": "xterm-256color", "COLORTERM": "truecolor", "LANG": "C.UTF-8", "SHELL": "/bin/bash", "TMPDIR": "/tmp",
		"DISABLE_AUTOUPDATER": "1", "GIT_OPTIONAL_LOCKS": "0",
		"HTTPS_PROXY": "http://127.0.0.1:3128", "HTTP_PROXY": "http://127.0.0.1:3128", "NO_PROXY": "localhost,127.0.0.1",
	}
	for k, v := range env {
		add("--setenv", k, v)
	}
	add("--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/sbin", "/sbin",
		"--symlink", "usr/lib", "/lib", "--symlink", "usr/lib64", "/lib64", "--ro-bind", "/etc", "/etc",
		"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--tmpfs", "/run", "--tmpfs", "/var", "--tmpfs", "/home", "--dir", h)

	private := a.talks(rev.Name)          // conversations and installed tools of this review only
	if rev.Dev == nil && len(ports) > 0 { // to try the screens: Chrome, the Python packages of Odoo, and room for tools
		for _, d := range []string{".local/share", ".cache"} {
			at := filepath.Join(private, "home", d)
			if err := os.MkdirAll(at, 0o700); err != nil {
				return nil, nil, err
			}
			add("--bind", at, filepath.Join(h, d))
		}
		ro("/opt/google/chrome", "/opt/google/chrome")
	}

	// Claude itself
	ro(filepath.Join(h, ".local/share/claude"), filepath.Join(h, ".local/share/claude"))
	ro(bin, bin)
	c := filepath.Join(h, ".claude")
	add("--bind", c, c)
	es, _ := os.ReadDir(c)
	for _, e := range es {
		p := filepath.Join(c, e.Name())
		switch e.Name() {
		case ".credentials.json", "cache", "projects", "history.jsonl", "skills":
		case "sessions", "session-env", "shell-snapshots", "file-history", "paste-cache", "backups", "telemetry", "ide", "downloads":
			add("--tmpfs", p)
		default: // settings, plugins, hooks, agents, CLAUDE.md...: usable, not changeable
			ro(p, p)
		}
	}
	if err := os.MkdirAll(filepath.Join(private, "projects"), 0o700); err != nil {
		return nil, nil, err
	}
	hist := filepath.Join(private, "history.jsonl")
	if f, err := os.OpenFile(hist, os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, nil, err
	} else {
		f.Close()
	}
	add("--bind", filepath.Join(private, "projects"), filepath.Join(c, "projects"), "--bind", hist, filepath.Join(c, "history.jsonl"))

	// skills, at the places you keep them
	add("--tmpfs", filepath.Join(c, "skills"))
	add("--dir", root)
	if rev.Dev == nil && len(ports) > 0 {
		envs := []string{filepath.Join(root, ".venv"), filepath.Dir(filepath.Dir(a.st.settings().Python))}
		for _, v := range slices.Compact(envs) {
			if isVenv(v) {
				ro(v, v)
			}
		}
	}
	links := [][2]string{}
	place := func(dir string) {
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			if real, err := filepath.EvalSymlinks(filepath.Join(dir, e.Name())); err == nil && e.Name()[0] != '.' && e.Name() != "synced" {
				links = append(links, [2]string{real, filepath.Join(dir, e.Name())})
			}
		}
	}
	place(filepath.Join(c, "skills"))
	place(filepath.Join(root, ".claude/skills"))
	have := map[string]bool{}
	for _, l := range links {
		have[filepath.Base(l[1])] = true
	}
	byReal := map[string]string{}
	for _, s := range a.skills() {
		if s.Copy {
			byReal[filepath.Join(root, s.Repo, "skills", filepath.Base(s.Path))] = s.Path
		}
		if !have[s.Name] {
			links = append(links, [2]string{s.Path, filepath.Join(c, "skills", s.Name)})
		}
	}
	for _, l := range links {
		src := l[0]
		if n := byReal[src]; n != "" {
			src = n
		}
		ro(src, l[1])
	}
	ro(filepath.Join(root, ".claude/settings.local.json"), filepath.Join(root, ".claude/settings.local.json"))
	ro(filepath.Join(root, "AGENTS.md"), filepath.Join(root, "AGENTS.md"))
	ro(filepath.Join(root, "CLAUDE.md"), filepath.Join(root, "CLAUDE.md"))
	for _, r := range a.skillRepos() {
		if r != "community" {
			ro(filepath.Join(root, r), filepath.Join(root, r))
		}
	}
	ro(filepath.Join(root, "upgrade-util"), filepath.Join(root, "upgrade-util"))

	// the PR worktrees; git data sits aside because .git is a file in a worktree
	tmp, err := os.MkdirTemp(filepath.Join(a.dir, "run"), "box-")
	if err != nil {
		return nil, nil, err
	}
	done := func() { _ = os.RemoveAll(tmp) }
	mount := func(wt, at, repo, tag string) error {
		b, err := os.ReadFile(filepath.Join(wt, ".git"))
		if err != nil {
			return err
		}
		id := filepath.Base(strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:")))
		gf := filepath.Join(tmp, tag+".git")
		if err := os.WriteFile(gf, []byte("gitdir: /worklens/git/"+repo+"/worktrees/"+id+"\n"), 0o644); err != nil {
			return err
		}
		how := "--ro-bind"
		if rev.Dev != nil && rev.Dev.Approved {
			how = "--bind"
		}
		add(how, wt, at, "--ro-bind", gf, filepath.Join(at, ".git"))
		return nil
	}
	for _, repo := range repoNames() {
		wt := a.wt(rev.Name, repo)
		if !exists(wt) {
			continue
		}
		add("--ro-bind", filepath.Join(a.mainRepo(repo), ".git"), "/worklens/git/"+repo)
		if err := mount(wt, filepath.Join(root, repo), repo, repo); err != nil {
			done()
			return nil, nil, err
		}
		if b := filepath.Join(a.reviewDir(rev.Name), "base", repo); withBase && exists(b) {
			if err := mount(b, filepath.Join(root, "base", repo), repo, "base-"+repo); err != nil {
				done()
				return nil, nil, err
			}
		}
	}
	// the PR must not be able to replace the skills that review it
	for _, r := range a.skillRepos() {
		if !exists(filepath.Join(a.wt(rev.Name, r), "skills")) {
			continue
		}
		src := filepath.Join(root, r, "skills")
		if c := filepath.Join(a.copies(), r); r == "community" && exists(filepath.Join(c, "odoo-review")) {
			src = c
		}
		ro(src, filepath.Join(root, r, "skills"))
	}
	out := a.outDir(rev.Name)
	if err := os.MkdirAll(a.outputs(rev.Name), 0o755); err != nil {
		done()
		return nil, nil, err
	}
	add("--bind", out, filepath.Join(root, outName))
	add("--ro-bind", gw.Dir, "/worklens/run", "--ro-bind", a.box, "/worklens/box")

	// Claude's account file goes in as a throwaway copy, without other projects
	acc, err := os.ReadFile(filepath.Join(h, ".claude.json"))
	if err != nil {
		done()
		return nil, nil, errors.New("Claude Code is not set up yet. Run claude once in a terminal and sign in")
	}
	var m map[string]any
	if err := json.Unmarshal(acc, &m); err != nil {
		done()
		return nil, nil, err
	}
	if ps, ok := m["projects"].(map[string]any); ok {
		m["projects"] = map[string]any{root: ps[root]}
		if ps[root] == nil {
			m["projects"] = map[string]any{}
		}
	}
	delete(m, "githubRepoPaths")
	acc, _ = json.Marshal(m)
	r, w, err := os.Pipe()
	if err != nil {
		done()
		return nil, nil, err
	}
	go func() { _, _ = w.Write(acc); w.Close() }()
	add("--perms", "0600", "--file", "3", filepath.Join(h, ".claude.json"))
	add("--chdir", root, "/worklens/box", "3128=/worklens/run/gate.sock")
	for _, p := range ports {
		add(fmt.Sprintf("%d=/worklens/run/p%d.sock", p, p))
	}
	add("--")
	args = append(args, claude...)
	cmd := exec.Command(bw, args...)
	cmd.ExtraFiles = []*os.File{r}
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	return cmd, func() { r.Close(); done() }, nil
}
