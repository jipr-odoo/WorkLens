package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSkillUses(t *testing.T) {
	l := newLab(t)
	a := l.a
	for n, text := range map[string]string{
		"my-review":   "| `../odoo-review/SKILL.md` | and pos/skills/odoo-pos/SKILL.md, my-review/SKILL.md, ../not-here/SKILL.md",
		"odoo-review": "`../odoo-guidelines/SKILL.md` `../odoo-security/SKILL.md` see odoo-git", "odoo-guidelines": "back to ../odoo-review/SKILL.md",
		"odoo-security": "x", "odoo-pos": "x", "odoo-git": "x",
	} {
		l.write(filepath.Join(a.home, ".claude/skills", n, "SKILL.md"), "---\nname: "+n+"\ndescription: d\n---\n"+text)
	}
	all := a.skills()
	same := func(got []string, want string) {
		t.Helper()
		if got = slices.Clone(got); strings.Join(got, " ") != want {
			t.Errorf("got %q, want %q", strings.Join(got, " "), want)
		}
	}
	mine := withUsed(all, []string{"my-review"})
	same(slices.Sorted(slices.Values(mine)), "my-review odoo-guidelines odoo-pos odoo-review odoo-security")
	start, skip := splitUsed(all, mine)
	same(start, "my-review")
	same(skip, "")
	start, skip = splitUsed(all, []string{"odoo-git", "odoo-review", "odoo-guidelines"}) // two that use each other
	same(start, "odoo-git odoo-review")
	same(skip, "odoo-security")
	if !strings.Contains(skipWords(skip), "odoo-security") || skipWords(nil) != "" {
		t.Error("skip words")
	}

	// from before: the ones that come along are added once
	l.ok(a.st.edit(func(s *State) error {
		s.Settings.Set3 = false
		s.Reviews = append(s.Reviews, &Review{Name: "old", Skills: []string{"odoo-review"}})
		return nil
	}))
	l.ok(a.addUsed())
	r, _ := a.st.review("old")
	same(r.Skills, "odoo-review odoo-guidelines odoo-security")
	l.ok(a.st.editReview("old", func(r *Review) error { r.Skills = []string{"odoo-review"}; return nil }))
	l.ok(a.addUsed())
	r, _ = a.st.review("old")
	same(r.Skills, "odoo-review")

	// defaults
	same(a.defaults()["reviews"], "my-review")
	l.ok(a.st.edit(func(s *State) error {
		return setSettings(&s.Settings, map[string]any{"defaults": map[string]any{"reviews": []any{"odoo-review", "gone"}, "coding": []any{}, "checks": []any{"odoo-security"}}})
	}))
	same(a.defaults()["reviews"], "odoo-review")
	same(a.defaults()["coding"], "")
	n := l.task(NewTask{Title: "T", Branch: "master-t", Base: "master", Spec: "x"}).name
	r, _ = a.st.review(n)
	same(r.Dev.Checks, "odoo-security")
	same(r.Dev.Skills, "")
	if err := setSettings(&Settings{}, map[string]any{"defaults": map[string]any{"reviews": []any{"../x"}}}); err == nil {
		t.Error("took a strange name")
	}

	// saving the same text does not touch the file
	f := filepath.Join(a.home, ".claude/skills/odoo-pos/SKILL.md")
	was, _ := os.Stat(f)
	l.ok(a.saveSkill("odoo-pos", l.read(f)))
	if now, _ := os.Stat(f); !now.ModTime().Equal(was.ModTime()) || exists(filepath.Join(a.dir, "skill-backups/odoo-pos.md")) {
		t.Error("an unchanged skill was written")
	}
}
