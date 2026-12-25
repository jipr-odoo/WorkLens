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

func runEnv(timeout time.Duration, dir, stdin string, env []string, args ...string) (string, error) {
	// WorkLens reads from GitHub and never writes to it
	if args[0] == "gh" || args[0] == "git" && slices.Contains(args, "push") {
		return "", errors.New("refused: WorkLens only reads from GitHub")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 2 * time.Second
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C.UTF-8",
		"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=15", "GH_PROMPT_DISABLED=1", "GIT_EDITOR=true")
	c.Env = append(c.Env, env...)
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	if ctx.Err() != nil {
		return out.String(), fmt.Errorf("%s took too long and was stopped", args[0])
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if len(msg) > 900 {
			msg = "..." + msg[len(msg)-900:]
		}
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(msg)
	}
	return out.String(), nil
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
