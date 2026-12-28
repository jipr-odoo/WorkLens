package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The virtual env that is already on in every new terminal.

type Venv struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// isVenv tells whether a folder is a virtual env that a terminal can turn on.
func isVenv(dir string) bool {
	return exists(filepath.Join(dir, "bin/activate")) && exists(filepath.Join(dir, "bin/python"))
}

// venvs finds virtual envs in the home folder and the Odoo folder, at most two
// folders deep.
func (a *App) venvs(root string) []Venv {
	l := []Venv{}
	for _, top := range []string{a.home, root} {
		for _, in := range []string{"*", "*/*"} {
			found, _ := filepath.Glob(filepath.Join(top, in, "pyvenv.cfg"))
			for _, f := range found {
				dir := filepath.Dir(f)
				if isVenv(dir) && !slices.ContainsFunc(l, func(v Venv) bool { return v.Path == dir }) {
					l = append(l, Venv{dir, a.short(dir), venvVersion(f)})
				}
			}
		}
	}
	slices.SortFunc(l, func(x, y Venv) int { return strings.Compare(x.Path, y.Path) })
	return l
}

func venvVersion(file string) string {
	b, _ := os.ReadFile(file)
	for line := range strings.Lines(string(b)) {
		k, v, _ := strings.Cut(line, "=")
		if k = strings.TrimSpace(k); k == "version" || k == "version_info" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// readVenv reads the folder that you typed. The path of its activate file is
// fine too.
func readVenv(s string) (string, error) {
	if s = strings.TrimSpace(s); s == "" {
		return "", nil
	}
	if rest, ok := strings.CutPrefix(s, "~/"); ok {
		home, _ := os.UserHomeDir()
		s = filepath.Join(home, rest)
	}
	s = filepath.Clean(s)
	if strings.HasPrefix(filepath.Base(s), "activate") {
		s = filepath.Dir(filepath.Dir(s))
	}
	if !filepath.IsAbs(s) || !isVenv(s) {
		return "", errors.New("there is no virtual env in that folder")
	}
	return s, nil
}

// Each start file reads your own one first and then turns the virtual env on.
const bashStart = `[ -f ~/.bashrc ] && . ~/.bashrc
. "$WORKLENS_VENV/bin/activate"
unset WORKLENS_VENV
`

// zsh reads .zshenv first. It gets your own folder back there, so it reads your
// other files as always. The virtual env goes on just before the first prompt.
const zshStart = `if [ -n "$WORKLENS_ZDOTDIR" ]; then export ZDOTDIR="$WORKLENS_ZDOTDIR"; else unset ZDOTDIR; fi
unset WORKLENS_ZDOTDIR
[ -f "${ZDOTDIR:-$HOME}/.zshenv" ] && . "${ZDOTDIR:-$HOME}/.zshenv"
worklens_venv() {
  precmd_functions=(${precmd_functions:#worklens_venv})
  . "$WORKLENS_VENV/bin/activate"
  unset WORKLENS_VENV
  unfunction worklens_venv
}
precmd_functions+=(worklens_venv)
`

const fishStart = `source "$WORKLENS_VENV/bin/activate.fish"; set -e WORKLENS_VENV`

// shell opens your own shell in a folder, with the virtual env from Settings.
func (a *App) shell(dir string, env ...string) (*exec.Cmd, error) {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/bash"
	}
	c := exec.Command(sh)
	c.Dir = dir
	c.Env = append(append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor"), env...)
	venv := a.st.settings().Venv
	if venv == "" || !isVenv(venv) { // Settings tells when it is gone
		return c, nil
	}
	c.Env = append(c.Env, "WORKLENS_VENV="+venv)
	start := filepath.Join(a.dir, "shell")
	if err := os.MkdirAll(start, 0o700); err != nil {
		return nil, err
	}
	switch filepath.Base(sh) {
	case "bash":
		f := filepath.Join(start, "bashrc")
		c.Args = append(c.Args, "--rcfile", f)
		return c, os.WriteFile(f, []byte(bashStart), 0o600)
	case "zsh":
		c.Env = append(c.Env, "WORKLENS_ZDOTDIR="+os.Getenv("ZDOTDIR"), "ZDOTDIR="+start)
		return c, os.WriteFile(filepath.Join(start, ".zshenv"), []byte(zshStart), 0o600)
	case "fish":
		if exists(filepath.Join(venv, "bin/activate.fish")) {
			c.Args = append(c.Args, "-C", fishStart)
		}
	}
	return c, nil
}
