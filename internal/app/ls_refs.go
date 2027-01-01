package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Asking GitHub where a few branches and PRs are now. "git ls-remote" gets the
// names of all of them first, and odoo/odoo has more than 300,000. So this asks
// with git's own protocol (version 2), where the server sends only what begins
// with the given names. It only reads.

var slugPathRe = regexp.MustCompile(`^[\w.-]+/[\w.-]+\.git$`)

var errOldServer = errors.New("the server does not know version 2 of git's protocol")

// lsRemote asks a repository on GitHub which commits these refs are at. Refs
// that are not there are left out.
func lsRemote(url string, refs []string) (map[string]string, error) {
	if len(refs) == 0 {
		return map[string]string{}, nil
	}
	// your git settings can send this address somewhere else
	real, _ := git("", "ls-remote", "--get-url", url)
	path, github := strings.CutPrefix(url, "git@github.com:")
	var args []string
	switch {
	case real == url && github && slugPathRe.MatchString(path):
		args = []string{"ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=15", "-o", "SendEnv=GIT_PROTOCOL", "git@github.com", "git-upload-pack '" + path + "'"}
	case real == url && strings.HasPrefix(url, "/"): // a folder, in the tests
		args = append(slices.Clone(noHooks), "upload-pack", url)
	default:
		return lsRemoteAll(url, refs)
	}
	at, err := talkRefs(args, refs)
	if errors.Is(err, errOldServer) {
		return lsRemoteAll(url, refs)
	}
	return at, err
}

// talkRefs asks, and hangs up only after the whole answer: GitHub stops in the middle of it otherwise.
func talkRefs(args, refs []string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := command(ctx, "", []string{"GIT_PROTOCOL=version=2"}, args...)
	var said bytes.Buffer
	c.Stderr = &said
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	_, _ = io.WriteString(in, askRefs(refs)) // when this fails, the answer does too
	at, err := readRefs(bufio.NewReader(out), refs)
	if err == nil {
		_, _ = io.WriteString(in, "0000") // that was all
	}
	_ = in.Close()
	if err == nil || errors.Is(err, errOldServer) {
		cancel()
		_ = c.Wait()
		return at, err
	}
	if why := whyFailed(ctx, c.Wait(), args[0], "", said.String()); why != nil {
		err = why
	}
	return nil, err
}

func lsRemoteAll(url string, refs []string) (map[string]string, error) {
	out, err := gitFor(time.Minute, "", append([]string{"ls-remote", url}, refs...)...)
	at := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 2 && shaRe.MatchString(f[0]) {
			at[f[1]] = f[0]
		}
	}
	return at, err
}

// pkt is one line of the protocol: its length in 4 hex digits, and the text.
func pkt(s string) string {
	n := strconv.FormatInt(int64(len(s)+5), 16)
	return strings.Repeat("0", 4-len(n)) + n + s + "\n"
}

func askRefs(refs []string) string {
	var b strings.Builder
	b.WriteString(pkt("command=ls-refs") + "0001")
	for _, r := range refs {
		b.WriteString(pkt("ref-prefix " + r))
	}
	b.WriteString("0000")
	return b.String()
}

// readRefs reads what the server can do, up to the first 0000, and then the refs, up to the next.
func readRefs(r io.Reader, refs []string) (map[string]string, error) {
	want, at, part := map[string]bool{}, map[string]string{}, 0
	for _, x := range refs {
		want[x] = true
	}
	broken := errors.New("GitHub's answer was not complete. Try again")
	for first := true; part < 2; first = false {
		size := make([]byte, 4)
		if _, err := io.ReadFull(r, size); err != nil {
			return nil, broken
		}
		n, err := strconv.ParseUint(string(size), 16, 16)
		if err != nil || n == 3 {
			return nil, broken
		}
		if n < 4 { // 0000 ends a part
			if n == 0 {
				part++
			}
			continue
		}
		b := make([]byte, n-4)
		if _, err := io.ReadFull(r, b); err != nil {
			return nil, broken
		}
		l := strings.TrimSuffix(string(b), "\n")
		if first && l != "version 2" {
			return nil, errOldServer
		}
		if why, bad := strings.CutPrefix(l, "ERR "); bad {
			return nil, errors.New(why)
		}
		if f := strings.Fields(l); part == 1 && len(f) >= 2 && shaRe.MatchString(f[0]) && want[f[1]] { // other names can begin the same
			at[f[1]] = f[0]
		}
	}
	return at, nil
}
