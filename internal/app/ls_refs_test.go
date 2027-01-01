package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const shaA, shaB = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"

func TestReadRefs(t *testing.T) {
	refs := []string{"refs/pull/12/head", "refs/heads/gone"}
	head := pkt("version 2") + pkt("ls-refs=unborn") + "0000"
	at, err := readRefs(strings.NewReader(head+pkt(shaA+" refs/pull/12/head")+pkt(shaB+" refs/pull/12/header")+"0000"), refs)
	if err != nil || len(at) != 1 || at[refs[0]] != shaA {
		t.Errorf("got %v %v", at, err)
	}
	if _, err := readRefs(strings.NewReader(pkt(shaA+" HEAD\x00multi_ack")+"0000"), refs); !errors.Is(err, errOldServer) {
		t.Errorf("old server: %v", err)
	}
	for _, s := range []string{"", "00", "zzzz", head, head + pkt(shaA+" refs/pull/12/head"), head + "0fffshort", "0003"} {
		if at, err := readRefs(strings.NewReader(s), refs); err == nil {
			t.Errorf("%q was taken as complete: %v", s, at)
		}
	}
	if _, err := readRefs(strings.NewReader(pkt("ERR not found")), refs); err == nil {
		t.Error("an error was taken as an answer")
	}
}

func TestLsRemote(t *testing.T) {
	l := newLab(t)
	l.pr(t, strings.Replace(lines, "three", "mine", 1), lines)
	up := gitHost + "odoo/odoo.git"
	refs := []string{"refs/heads/master", "refs/pull/1/head", "refs/pull/2/head", "refs/heads/mast"}
	at, err := lsRemote(up, refs)
	l.ok(err)
	old, err := lsRemoteAll(up, refs)
	l.ok(err)
	if len(at) != 2 || at[refs[0]] != old[refs[0]] || at[refs[1]] != old[refs[1]] {
		t.Errorf("%v, and git itself says %v", at, old)
	}
	if _, err := lsRemote(up+"-none", refs); err == nil {
		t.Error("a repository that is not there gave an answer")
	}
	// your git settings can use another address for GitHub
	l.git(l.root+"/community", "config", "--global", "url."+gitHost+".insteadOf", "git@github.com:")
	if at, err := lsRemote("git@github.com:odoo/odoo.git", refs); err != nil || len(at) != 2 {
		t.Errorf("with insteadOf: %v %v", at, err)
	}
}

func TestOffline(t *testing.T) {
	bin := stubs(t, map[string]string{"ssh": `echo "$@" > "$STUB/asked"; echo "ssh: Could not resolve hostname github.com: Temporary failure in name resolution" >&2; exit 255`})
	l := newLab(t)
	l.pr(t, strings.Replace(lines, "three", "mine", 1), lines)
	gitHost = "git@github.com:" // newLab puts it back
	l.a.checkNow(true)
	if l.a.pollErr != errOffline.Error() {
		t.Errorf("says %q", l.a.pollErr)
	}
	b, _ := os.ReadFile(filepath.Join(bin, "asked"))
	if !strings.Contains(string(b), "git-upload-pack 'odoo/odoo.git'") {
		t.Errorf("asked %q", b)
	}
	if _, err := runEnv(50*time.Millisecond, "", "", nil, "sleep", "5"); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Error(err)
	}
}
