package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTaskNumber(t *testing.T) {
	for msg, want := range map[string]string{
		"[FIX] pos: x\n\ntask-4812345":                        "4812345",
		"x\n\nTask: 4812345":                                  "4812345",
		"x\n\nTask-ID: 4812345\nSigned-off-by: a":             "4812345",
		"x\n\ntask id 4812345":                                "4812345",
		"x\n\ntaskid #4812345":                                "4812345",
		"opw-4812345":                                         "4812345",
		"https://www.example.com/odoo/project/1/tasks/481":    "481",
		"see task-111111\n\ntask-222222":                      "222222",
		"task-57":                                             "57",
		"this task 3 times":                                   "",
		"task\n20261231":                                      "",
		"closes odoo/odoo#123456":                             "",
		"multitask-4812345 is not one":                        "",
		"Part-of: odoo/odoo#123456\nRelated: odoo/upgrade#99": "",
	} {
		if got := taskIn(msg); got != want {
			t.Errorf("%q gives %q, not %q", msg, got, want)
		}
	}
}

func TestTaskAddress(t *testing.T) {
	const base = "https://www.example.com/project/tasks/"
	for in, want := range map[string]string{
		"":                                "",
		base:                              base,
		base + "4812345":                  base,
		"www.example.com/project/tasks":   base,
		"https://www.example.com/web#id=": "https://www.example.com/web#id=",
	} {
		if got, err := checkTaskURL(" " + in); err != nil || got != want {
			t.Errorf("%q gives %q %v", in, got, err)
		}
	}
	for _, in := range []string{"javascript:alert(1)", "file:///etc/passwd", "http://www.example.com/", "https://", "https://a:b@example.com/", "https://example.com/a b"} {
		if got, err := checkTaskURL(in); err == nil {
			t.Errorf("%q was taken: %q", in, got)
		}
	}
	for _, c := range [][3]string{{"481", base, "481"}, {" #481 ", base, "481"}, {base + "7", "", base + "7"}, {base + "7", base, base + "7"}, {"", base, ""}} {
		if got, err := checkTask(c[0], c[1]); err != nil || got != c[2] {
			t.Errorf("%v gives %q %v", c, got, err)
		}
	}
	for _, c := range [][2]string{{"481", ""}, {"abc", base}, {"../x", base}, {"http://example.com/1", base}} {
		if got, err := checkTask(c[0], c[1]); err == nil {
			t.Errorf("%v was taken: %q", c, got)
		}
	}
}

func TestOpenTask(t *testing.T) {
	bin := stubs(t, map[string]string{"google-chrome": `echo "$1" >> "$STUB/opened"`})
	l := newLab(t)
	l.pr(t, strings.Replace(lines, "three", "mine", 1), lines)
	rev := func() *Review { r, err := l.a.st.review("r"); l.ok(err); return r }
	do := func(action, text string) error { _, err := l.a.do(action, req{Review: "r", Text: text}); return err }
	set := func(k string, v any) error {
		return l.a.st.edit(func(s *State) error { return setSettings(&s.Settings, map[string]any{k: v}) })
	}
	opened := ""
	want := func(u string) {
		t.Helper()
		l.ok(do("open-task", ""))
		opened += u + "\n"
		until(t, u, func() bool { b, _ := os.ReadFile(filepath.Join(bin, "opened")); return string(b) == opened })
	}
	if l.a.taskID(rev()) != "" || do("open-task", "") == nil {
		t.Error("there is no number yet")
	}
	// the PR gets a new commit with the number
	dir := l.a.wt("r", "community")
	l.write(dir+"/addons/pos/b.txt", "x")
	l.git(dir, "add", "-A")
	l.git(dir, "commit", "--quiet", "-m", "more\n\ntask-4812345")
	head := l.git(dir, "rev-parse", "HEAD")
	l.ok(l.a.st.editReview("r", func(r *Review) error { r.PRs["community"].Head = head; return nil }))
	if got := l.a.view(rev()).TaskID; got != "4812345" {
		t.Errorf("found %q", got)
	}
	if do("open-task", "") == nil || do("set-task", "12") == nil {
		t.Error("a number needs the address")
	}
	l.ok(do("set-task", "https://tasks.example.com/9"))
	want("https://tasks.example.com/9")
	l.ok(set("taskUrl", "https://www.example.com/tasks"))
	l.ok(do("set-task", "77"))
	want("https://www.example.com/tasks/77")
	l.ok(do("set-task", ""))
	want("https://www.example.com/tasks/4812345")

	l.ok(set("pins", map[string]any{"work": []any{"fetch", "pr", "bad"}}))
	l.ok(set("pins", map[string]any{"dev": []any{}}))
	if p := l.a.st.settings().Pins; !slices.Equal(p["work"], []string{"pr", "fetch"}) || p["dev"] == nil || len(p["dev"]) != 0 {
		t.Errorf("pins %v", p)
	}
	if set("pins", map[string]any{"other": []any{}}) == nil {
		t.Error("unknown page was taken")
	}
}

func TestCommentNumbers(t *testing.T) {
	c := func(id string) *Comment { return &Comment{ID: id, Status: "left"} }
	r := &Review{Comments: []*Comment{c("a"), c("b")}}
	r.fill()
	check := func(want ...int) {
		t.Helper()
		got := []int{}
		for _, x := range r.Comments {
			got = append(got, x.Num)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%v, not %v", got, want)
		}
	}
	check(1, 2)
	r.setComments([]*Comment{c("a"), c("new"), c("b")})
	check(1, 3, 2)
	r.setComments([]*Comment{c("a")})
	r.setComments([]*Comment{c("a"), c("later")}) // a number never comes back
	check(1, 4)
}
