package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// run executes a command and returns stdout; the error carries the end of stderr.
func run(timeout time.Duration, dir string, args ...string) (string, error) {
	return runEnv(timeout, dir, "", nil, args...)
}

var errOffline = errors.New("no internet connection. Try again when you are online")

// what git and ssh say then
var offlineRe = regexp.MustCompile(`(?i)could not resolve host|temporary failure in name resolution|network is (unreachable|down)|no route to host`)

// during says what was going on, except when there is just no internet.
func during(err error, what string, more ...any) error {
	if errors.Is(err, errOffline) {
		return err
	}
	return fmt.Errorf(what+": %w", append(more, err)...)
}

func command(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 2 * time.Second
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C.UTF-8",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=15", "GH_PROMPT_DISABLED=1", "GIT_EDITOR=true")
	c.Env = append(c.Env, env...)
	return c
}

func runEnv(timeout time.Duration, dir, stdin string, env []string, args ...string) (string, error) {
	// WorkLens reads from GitHub and never writes to it
	if args[0] == "gh" || args[0] == "git" && slices.Contains(args, "push") {
		return "", errors.New("refused: WorkLens only reads from GitHub")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := command(ctx, dir, env, args...)
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	return out.String(), whyFailed(ctx, err, args[0], out.String(), errb.String())
}

// whyFailed makes one error of how a program ended and what it said.
func whyFailed(ctx context.Context, err error, name, out, said string) error {
	if ctx.Err() != nil && name == "ssh" {
		return errors.New("GitHub is too slow to answer now. Try again")
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s took too long and was stopped", name)
	}
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(said)
	if (name == "git" || name == "ssh") && offlineRe.MatchString(msg) {
		return errOffline
	}
	if msg == "" {
		msg = strings.TrimSpace(out)
	}
	if len(msg) > 900 {
		msg = "..." + msg[len(msg)-900:]
	}
	if msg == "" {
		msg = err.Error()
	}
	return errors.New(msg)
}

// noHooks: Odoo keeps git hooks inside its repository, so a PR or Claude could
// change them. Git run by WorkLens must not start such a program.
var noHooks = []string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}

func git(dir string, args ...string) (string, error) {
	return gitIn(dir, "", nil, args...)
}

// gitFor is git with a time limit of its own, for downloads.
func gitFor(limit time.Duration, dir string, args ...string) (string, error) {
	return runEnv(limit, dir, "", nil, append(slices.Clone(noHooks), args...)...)
}

func gitIn(dir, stdin string, env []string, args ...string) (string, error) {
	out, err := runEnv(10*time.Minute, dir, stdin, env, append(slices.Clone(noHooks), args...)...)
	return strings.TrimRight(out, "\n"), err
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
