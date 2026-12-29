package app

import (
	"os"
	"strings"
	"testing"
)

var codeNow = map[string][]Line{"b": {{N: 7, T: "now"}}}

func status(r *Review) string {
	l := []string{}
	for _, f := range r.Findings {
		l = append(l, f.ID+":"+f.Status)
	}
	return strings.Join(l, " ")
}

func TestHistory(t *testing.T) {
	r := &Review{Runs: []Run{{}}, NewRun: true, Findings: []*Finding{
		{ID: "a", Repo: "community", Path: "x.py", Title: "Still there", Status: "open", Run: 1, Edited: true, Comment: "mine"},
		{ID: "b", Repo: "community", Path: "x.py", Title: "Fixed", Status: "posted", Run: 1},
		{ID: "c", Repo: "community", Path: "x.py", Title: "Unknown", Status: "open", Run: 1},
		{ID: "d", Repo: "community", Path: "x.py", Title: "Waits", Status: "posted", Run: 1},
		{ID: "e", Repo: "community", Path: "x.py", Title: "No", Status: "dismissed", Run: 1},
	}}
	fresh := func(more ...*Finding) []*Finding {
		return append([]*Finding{{ID: "a", Repo: "community", Path: "y.py", Title: "Other words", Status: "open", Comment: "claude"}}, more...)
	}
	n := settle(r, fresh(&Finding{ID: "made-up", Repo: "community", Path: "z.py", Title: "New one", Status: "open"}), []verdict{{ID: "b", State: "Solved", Why: "It is gone.", Line: 7}, {ID: "zz", State: "solved"}}, codeNow)
	if n != 1 || len(r.Runs) != 2 || r.NewRun {
		t.Fatalf("solved %d, runs %d", n, len(r.Runs))
	}
	id := r.Findings[1].ID
	if s := status(r); s != "a:open "+id+":open b:solved c:gone d:posted e:dismissed" || id == "made-up" {
		t.Fatal(s)
	}
	if a := r.Findings[0]; a.Comment != "mine" || a.Run != 1 || a.Title != "Other words" || r.Findings[1].Run != 2 {
		t.Errorf("kept %+v", a)
	}
	if b := r.Findings[2].Solved; b.Run != 2 || b.Was != "posted" || b.Text != "It is gone." || len(b.Now) != 1 {
		t.Errorf("solved %+v", b)
	}
	// you do not agree, and Claude writes the same review again
	if err := r.setStatus(r.Findings[3], "open"); err != nil {
		t.Fatal(err)
	}
	settle(r, fresh(), nil, codeNow)
	if s := status(r); s != "a:open b:solved c:open d:posted e:dismissed" || len(r.Runs) != 2 {
		t.Fatal(s) // the new one was taken back, so it is not history
	}
	// in the next review the solved one is back, and c is not found again
	r.NewRun = true
	settle(r, fresh(&Finding{Repo: "community", Path: "x.py", Title: "fixed", Status: "open"}), nil, codeNow)
	if s := status(r); s != "a:open b:open c:gone d:posted e:dismissed" || len(r.Runs) != 3 || r.Findings[1].Solved != nil {
		t.Fatal(s)
	}
	if err := r.setStatus(r.Findings[2], "solved"); err != nil || r.Findings[2].Status != "solved" {
		t.Error("could not mark as solved")
	}
	if r.setStatus(r.Findings[0], "solved") == nil || r.setStatus(r.Findings[0], "gone") == nil {
		t.Error("an open finding cannot become history by hand")
	}
}

func TestOldReviewGetsRuns(t *testing.T) {
	r := &Review{Findings: []*Finding{{ID: "a", Status: "open"}}}
	r.fill()
	if len(r.Runs) != 1 || r.Findings[0].Run != 1 {
		t.Errorf("runs %v, run %d", r.Runs, r.Findings[0].Run)
	}
	if n := (&Review{}); true {
		if n.fill(); len(n.Runs) != 0 {
			t.Error("a new review has no runs")
		}
	}
}

func TestTakeFindingsWithEarlier(t *testing.T) {
	l := newLab(t)
	l.name = "r"
	l.pr(t, "one\ntwo\nTHREE\nfour\nfive\nsix\nseven\neight\nnine\n", lines)
	l.ok(l.a.takeFindings("r", []byte(`[{"repo":"community","path":"addons/pos/a.txt","line":3,"title":"Capitals","comment":"c"},{"repo":"community","path":"addons/pos/a.txt","line":1,"title":"Two","comment":"c"}]`)))
	rev, _ := l.a.st.review("r")
	n, err := l.a.giveEarlier(rev)
	l.ok(err)
	b, err := os.ReadFile(l.a.outDir("r") + "/" + earlierFile)
	l.ok(err)
	if n != 2 || !strings.Contains(string(b), rev.Findings[0].ID) || !strings.Contains(earlierWords("~/odoo", n), "had 2 findings") {
		t.Fatalf("given %d: %s", n, b)
	}
	l.ok(l.a.st.editReview("r", func(r *Review) error { r.NewRun = true; return nil }))
	l.ok(l.a.takeFindings("r", []byte(`{"findings":[],"earlier":[{"id":"`+rev.Findings[0].ID+`","state":"solved","line":3,"why":"Fine now."},{"id":"`+rev.Findings[1].ID+`","state":"unsure"}]}`)))
	rev, _ = l.a.st.review("r")
	if f := rev.Findings[0]; f.Status != "solved" || f.Solved.Text != "Fine now." || len(f.Solved.Now) != 5 || rev.Findings[1].Status != "gone" {
		t.Errorf("%s, %+v", status(rev), f.Solved)
	}
}
