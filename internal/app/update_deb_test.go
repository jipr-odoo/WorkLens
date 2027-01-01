package app

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestUpdateDeb(t *testing.T) {
	stubs(t, map[string]string{"xdg-user-dir": `echo "$STUB/dl"`, "pkexec": `echo "$@" > "$STUB/asked"; for f; do :; done; cp "$f" "$STUB/installed"; c=$(cat "$STUB/rc"); [ "$c" = 0 ] && printf '#!/bin/sh\necho 1.1.0\n' > "$STUB/worklens" && chmod +x "$STUB/worklens"; exit "$c"`})
	dir := os.Getenv("STUB")
	a, err := New(t.TempDir(), t.TempDir(), Port, Files{Extension: os.DirFS(t.TempDir()), Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	write := func(f, s string) {
		t.Helper()
		if err := os.WriteFile(f, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(dir+"/dl", 0o755)
	_ = os.MkdirAll(dir+"/p/DEBIAN", 0o755)
	pack := func(v string) []byte {
		write(dir+"/p/DEBIAN/control", "Package: worklens\nVersion: "+v+"\nArchitecture: all\nMaintainer: T <t@example.com>\nDescription: test\n")
		if out, err := exec.Command("dpkg-deb", "--root-owner-group", "--build", dir+"/p", dir+"/x.deb").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		b, _ := os.ReadFile(dir + "/x.deb")
		return b
	}
	var deb []byte
	sum := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.1.0/worklens_amd64.deb":
			_, _ = w.Write(deb)
		case "/v1.1.0/worklens_amd64.deb.sha256":
			fmt.Fprintln(w, sum+"  worklens_amd64.deb")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := debFrom
	debFrom = srv.URL
	defer func() { debFrom = old }()
	a.deb, a.exe = true, dir+"/worklens"
	if why, _ := a.byHand("1.1.0"); why != "" {
		t.Errorf("why %q", why)
	}
	try := func(v string, step int, words string) {
		t.Helper()
		if err := a.st.edit(func(s *State) error { s.Update.Last.Version = v; return nil }); err != nil {
			t.Fatal(err)
		}
		if err := a.startUpdate(); err != nil {
			t.Fatal(err)
		}
		until(t, "the update", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.stopUp == nil })
		if a.up.Step != step || !strings.Contains(a.up.Error, words) || words == "" && a.up.Error != "" {
			t.Errorf("step %d, %q; want step %d, %q", a.up.Step, a.up.Error, step, words)
		}
	}
	try("1.2.0", 0, "404")
	deb = pack("1.0.9")
	sum = fmt.Sprintf("%x", sha256.Sum256([]byte("other")))
	try("1.1.0", 1, "not complete or was changed")
	sum = fmt.Sprintf("%x", sha256.Sum256(deb))
	try("1.1.0", 1, "is not WorkLens 1.1.0")
	if exists(dir + "/asked") {
		t.Error("asked for the password for a wrong file")
	}
	deb = pack("1.1.0")
	sum = fmt.Sprintf("%x", sha256.Sum256(deb))
	write(dir+"/rc", "126")
	try("1.1.0", 2, "closed the password window")
	if a.up.File != dir+"/dl/worklens_1.1.0_amd64.deb" || !exists(a.up.File) {
		t.Errorf("file %q", a.up.File)
	}
	write(dir+"/rc", "100")
	try("1.1.0", 2, "could not install")
	write(dir+"/rc", "0")
	try("1.1.0", 3, "")
	asked, _ := os.ReadFile(dir + "/asked")
	if !strings.HasPrefix(string(asked), "apt-get -y") || !strings.HasSuffix(string(asked), "install "+dir+"/dl/worklens_1.1.0_amd64.deb\n") {
		t.Errorf("asked %q", asked)
	}
	if es, _ := os.ReadDir(dir + "/dl"); len(es) != 0 {
		t.Errorf("left %d files in Downloads", len(es))
	}
}
