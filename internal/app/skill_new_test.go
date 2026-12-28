package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNewAndDeletedSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	st, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{st: st, dir: t.TempDir(), home: home, updates: map[string]bool{}}
	mk := func(dir, name string) {
		t.Helper()
		_ = os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: x\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mine, root := filepath.Join(home, ".claude/skills"), filepath.Join(home, "odoo")
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(mine, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.addSkill("new", "by-hand", "Check: the \"tours\"\n# of POS"); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.skill("by-hand"); s.Desc != `Check: the "tours" # of POS` || s.Delete != "folder" {
		t.Errorf("by-hand: %+v", s)
	}
	if a.addSkill("new", "by-hand", "again") == nil || a.addSkill("new", "../x", "y") == nil || a.addSkill("new", "empty", "") == nil {
		t.Error("a wrong new skill was made")
	}
	other, clone := filepath.Join(home, "kit/linked"), filepath.Join(a.dir, "skill-repos/cloned")
	mk(other, "linked")
	mk(filepath.Join(clone, "skills/cloned"), "cloned")
	mk(filepath.Join(root, "community/skills/shared"), "shared")
	link(other, "linked")
	link(filepath.Join(clone, "skills/cloned"), "cloned")
	link(filepath.Join(root, "community/skills/shared"), "shared")
	st.s.Reviews = []*Review{{Name: "r", Skills: []string{"by-hand", "shared", "linked"}}}
	for name, want := range map[string]string{"by-hand": "folder", "linked": "link", "cloned": "clone", "shared": ""} {
		s, err := a.skill(name)
		if err != nil || s.Delete != want {
			t.Errorf("%s: %q, %v", name, s.Delete, err)
		}
		if err := a.deleteSkill(name); (err == nil) != (want != "") {
			t.Errorf("delete %s: %v", name, err)
		}
		if _, err := a.skill(name); (err == nil) != (want == "") {
			t.Errorf("%s after deleting: %v", name, err)
		}
	}
	if !exists(filepath.Join(other, "SKILL.md")) || exists(clone) || !exists(filepath.Join(root, "community/skills/shared/SKILL.md")) {
		t.Error("the wrong files were removed")
	}
	if es, _ := os.ReadDir(a.deletedSkills()); len(es) != 2 {
		t.Errorf("kept %v", es)
	}
	if r, _ := st.review("r"); !slices.Equal(r.Skills, []string{"shared"}) {
		t.Errorf("still chosen: %v", r.Skills)
	}
}

func TestFixSkill(t *testing.T) {
	got, err := fixSkill("mine", "---\nname: other\ndescription: x\n---\nname: stays\n")
	if err != nil || got != "---\nname: mine\ndescription: x\n---\nname: stays\n" {
		t.Errorf("%q %v", got, err)
	}
	for _, s := range []string{"", "# no head", "---\nname: x\n---\n", "---\n  name: x\ndescription: y\n---\n"} {
		if _, err := fixSkill("mine", s); err == nil {
			t.Errorf("%q was accepted", s)
		}
	}
	if !strings.Contains(draftPrompt("n", "w", "old"), "<draft>\nold\n</draft>") {
		t.Error("the draft is not in the request")
	}
}
