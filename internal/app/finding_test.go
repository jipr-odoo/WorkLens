package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func findingApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	st, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.s.Reviews = []*Review{{Name: "r", Findings: []*Finding{
		{ID: "a", Title: "Old title", Severity: "Minor", Comment: "old", Line: 5, StartLine: 3, Status: "open", Busy: "ask"},
		{ID: "b", Title: "Second one", Comment: "b", Line: 2, Status: "open", Busy: "proof"},
	}}}
	return &App{st: st, dir: t.TempDir(), terms: &Terms{m: map[string]*Term{}}, results: map[string]map[string]string{}}
}

func TestAnswerChangesOneFinding(t *testing.T) {
	a := findingApp(t)
	if err := a.takeAnswer("r", []byte(`[{"id":"a","answer":"You are right.","verdict":"change","comment":"new","severity":"Huge","start_line":9},{"id":"zz","answer":"x"}]`)); err != nil {
		t.Fatal(err)
	}
	r, _ := a.st.review("r")
	f, b := r.Findings[0], r.Findings[1]
	if f.Comment != "new" || f.Title != "Old title" || f.Severity != "Minor" || f.Line != 5 || f.StartLine != 0 || !f.Edited || f.Busy != "" || len(f.Talk) != 1 || f.Talk[0].Me {
		t.Errorf("changed to %+v", f)
	}
	if b.Comment != "b" || b.Busy != "proof" || len(b.Talk) != 0 {
		t.Errorf("the other finding changed: %+v", b)
	}
	if err := a.editFinding("r", "a", undoFinding); err != nil {
		t.Fatal(err)
	}
	r, _ = a.st.review("r")
	if f = r.Findings[0]; f.Comment != "old" || f.StartLine != 3 || f.Before != nil {
		t.Errorf("not undone: %+v", f)
	}
	_ = a.takeAnswer("r", []byte(`[{"id":"a","answer":"Not a problem.","verdict":"drop","comment":"ignored"}]`))
	r, _ = a.st.review("r")
	if f = r.Findings[0]; !f.Drop || f.Status != "open" || f.Comment != "old" || f.Before != nil {
		t.Errorf("drop did more than advise: %+v", f)
	}
}

func TestProof(t *testing.T) {
	a := findingApp(t)
	out := a.outputs("r")
	_ = os.MkdirAll(out, 0o755)
	secret := filepath.Join(t.TempDir(), "secret.png")
	_ = os.WriteFile(secret, []byte("s"), 0o600)
	_ = os.Symlink(secret, filepath.Join(out, "link.png"))
	for _, n := range []string{"one.png", "two.webm", "notes.txt"} {
		_ = os.WriteFile(filepath.Join(out, n), []byte("x"), 0o600)
	}
	if err := a.takeProof("r", []byte(`[{"id":"b","result":"not reproduced","note":"fine","files":["one.png","../outputs/two.webm","notes.txt","link.png","gone.png"]},{"title":"old  TITLE","result":"yes","files":[]}]`)); err != nil {
		t.Fatal(err)
	}
	r, _ := a.st.review("r")
	if p := r.Findings[1].Proof; p == nil || p.Result != "Not reproduced" || !slices.Equal(p.Files, []string{"one.png", "two.webm"}) || r.Findings[1].Busy != "" {
		t.Errorf("proof %+v", p)
	}
	if p := r.Findings[0].Proof; p == nil || p.Result != "Could not run" || r.Findings[0].Busy != "ask" {
		t.Errorf("by title: %+v", p)
	}
	a.notBusy("r")
	if r, _ = a.st.review("r"); r.Findings[0].Busy != "" {
		t.Error("still busy after Claude ended")
	}
	bin := stubs(t, map[string]string{"xclip": `printf '%s|' "$@" > "$STUB/args"; cat > "$STUB/in"`})
	_ = os.WriteFile(filepath.Join(out, "a b.gif"), []byte("gif"), 0o600)
	_ = os.WriteFile(filepath.Join(out, "x.bin"), []byte("x"), 0o600)
	for file, want := range map[string]string{"one.png": "image/png|x", "a b.gif": "text/uri-list|file://" + strings.ReplaceAll(out, " ", "%20") + "/a%20b.gif\r\n", "two.webm": "text/uri-list|file://" + out + "/two.webm\r\n", "notes.txt": "|x", "../outputs/one.png": "image/png|x"} {
		if err := a.copyOutput("r", file); err != nil {
			t.Errorf("%s: %v", file, err)
		}
		args, _ := os.ReadFile(bin + "/args")
		in, _ := os.ReadFile(bin + "/in")
		_, kind, _ := strings.Cut(string(args), "-t|")
		if kind = strings.TrimSuffix(kind, "|"); kind+"|"+string(in) != want {
			t.Errorf("%s: copied %q as %q", file, in, kind)
		}
	}
	for _, file := range []string{"link.png", "x.bin", "gone.png", "../../state.json"} {
		if a.copyOutput("r", file) == nil {
			t.Errorf("copied %s", file)
		}
	}
	s := showPrompt(&Review{Port: 8070, DB: "d"}, "b", "f.json", "video", "my-skill", "two\nlines")
	if !strings.HasPrefix(s, "/my-skill ") || strings.Contains(s, "\n") || !strings.Contains(s, "localhost:8070") {
		t.Errorf("message %q", s)
	}
}

// Claude reaches a server only while it is on, at the port it really has.
func TestServerAt(t *testing.T) {
	s := &Server{state: "stopped", port: 9145}
	a := &App{servers: map[string]*Server{"r/pr": s}}
	r := &Review{Name: "r", Port: 8070}
	if p := a.serverAt(r, 8070); p != 0 {
		t.Errorf("a stopped server is reached at %d", p)
	}
	s.state = "running"
	if p, b := a.serverAt(r, 8070), a.serverAt(r, 8570); p != 9145 || b != 0 {
		t.Errorf("reached at %d and %d", p, b)
	}
}

func TestLinesFor(t *testing.T) {
	all := []Line{{N: 1}, {N: 2}, {K: "d", O: 3}, {K: "a", N: 3}, {N: 4}, {N: 5}, {N: 6}, {N: 7}}
	for _, c := range []struct{ start, line, n int }{{0, 6, 4}, {5, 6, 6}, {0, 1, 1}, {0, 99, 0}} {
		if l := linesFor(all, c.start, c.line); len(l) != c.n {
			t.Errorf("%d-%d gives %d lines", c.start, c.line, len(l))
		}
	}
}
