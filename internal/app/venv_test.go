package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every shell must open with the virtual env on and still read your own files.
func TestTerminalVenv(t *testing.T) {
	home := t.TempDir()
	venv := filepath.Join(home, "my envs", "it's")
	if out, err := exec.Command("python3", "-m", "venv", "--without-pip", venv).CombinedOutput(); err != nil {
		t.Skipf("no venv here: %s", out)
	}
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "") // so that it is put back after the test
	os.Unsetenv("ZDOTDIR")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	_ = os.MkdirAll(filepath.Join(home, ".config/fish"), 0o700)
	for f, s := range map[string]string{".bashrc": "export MINE=yes", ".zshrc": "export MINE=yes", ".config/fish/config.fish": "set -x MINE yes"} {
		if err := os.WriteFile(filepath.Join(home, f), []byte(s+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{st: st, dir: t.TempDir(), home: home, terms: &Terms{m: map[string]*Term{}}}
	if l := a.venvs(home); len(l) != 1 || l[0].Path != venv || l[0].Name != "~/my envs/it's" || !strings.HasPrefix(l[0].Version, "3.") {
		t.Errorf("found %v", l)
	}
	for _, sh := range []string{"bash", "zsh", "fish"} {
		path, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		for _, on := range []string{venv, ""} {
			t.Run(sh+map[bool]string{true: " without"}[on == ""], func(t *testing.T) {
				t.Setenv("SHELL", path)
				st.s.Settings.Venv = on
				c, err := a.shell(home)
				if err != nil {
					t.Fatal(err)
				}
				term, err := a.terms.start(t.Name(), c, nil)
				if err != nil {
					t.Fatal(err)
				}
				for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && !term.quiet(400*time.Millisecond); {
					time.Sleep(50 * time.Millisecond)
				}
				out := filepath.Join(t.TempDir(), "out")
				_, _ = term.f.WriteString("printenv VIRTUAL_ENV MINE > " + out + "; command -v python3 >> " + out + "; printenv WORKLENS_VENV ZDOTDIR >> " + out + "; exit\r")
				select {
				case <-term.done:
				case <-time.After(10 * time.Second):
					t.Fatal("the shell did not end")
				}
				b, _ := os.ReadFile(out)
				l := strings.Split(strings.TrimSpace(string(b)), "\n")
				if on != "" && (len(l) != 3 || l[0] != venv || l[1] != "yes" || l[2] != venv+"/bin/python3") {
					t.Errorf("got %q", l)
				}
				if on == "" && (len(l) != 2 || l[0] != "yes" || strings.HasPrefix(l[1], venv)) {
					t.Errorf("without a virtual env: %q", l)
				}
			})
		}
	}
}

func TestReadVenv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "env")
	_ = os.MkdirAll(filepath.Join(dir, "bin"), 0o700)
	for _, f := range []string{"activate", "python"} {
		_ = os.WriteFile(filepath.Join(dir, "bin", f), nil, 0o600)
	}
	for in, want := range map[string]string{"": "", dir: dir, " " + dir + "/ ": dir, "~/env": dir, "~/env/bin/activate.fish": dir} {
		if got, err := readVenv(in); err != nil || got != want {
			t.Errorf("readVenv(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"env", home, "~/nothing", "/"} {
		if got, err := readVenv(in); err == nil {
			t.Errorf("readVenv(%q) = %q", in, got)
		}
	}
}
