package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Skills that use other skills. A skill says so with a path to their SKILL.md.

var usesRe = regexp.MustCompile(`([A-Za-z0-9_.-]+)/SKILL\.md`)

func skillUses(dir, name string) []string {
	b, _ := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	l := []string{}
	for _, m := range usesRe.FindAllStringSubmatch(string(b), -1) {
		if m[1] != name && nameRe.MatchString(m[1]) && !slices.Contains(l, m[1]) {
			l = append(l, m[1])
		}
	}
	return l
}

// usedBy gives every installed skill that this one uses, also through another one.
func usedBy(all []Skill, name string) []string {
	out := []string{}
	var walk func(string)
	walk = func(n string) {
		for _, s := range all {
			if s.Name != n {
				continue
			}
			for _, u := range s.Uses {
				if u != name && !slices.Contains(out, u) && slices.ContainsFunc(all, func(k Skill) bool { return k.Name == u && !k.UI }) {
					out = append(out, u)
					walk(u)
				}
			}
		}
	}
	walk(name)
	return out
}

// withUsed adds the skills that the chosen ones use.
func withUsed(all []Skill, sel []string) []string {
	out := slices.Clone(sel)
	for _, n := range sel {
		for _, u := range usedBy(all, n) {
			if !slices.Contains(out, u) {
				out = append(out, u)
			}
		}
	}
	return out
}

// splitUsed finds which of the chosen skills to start, because the others come
// with them, and which ones come along although you left them out.
func splitUsed(all []Skill, sel []string) (start, skip []string) {
	start, skip = []string{}, []string{}
	under := map[string]bool{}
	for _, n := range sel {
		if under[n] {
			continue
		}
		for _, u := range usedBy(all, n) {
			under[u] = true
			if !slices.Contains(sel, u) && !slices.Contains(skip, u) {
				skip = append(skip, u)
			}
		}
	}
	for _, n := range sel {
		if !under[n] {
			start = append(start, n)
		}
	}
	return start, skip
}

func skipWords(skip []string) string {
	if len(skip) == 0 {
		return ""
	}
	return " The user left these skills out, so do not use them, also where another skill points to them: " + strings.Join(skip, ", ") + "."
}

func (a *App) leftOut(rev *Review) string {
	_, skip := splitUsed(a.skills(), rev.Dev.Skills)
	return skipWords(skip)
}

// defaults are the skills that new reviews and tasks start with.
func (a *App) defaults() map[string][]string {
	s := a.st.settings()
	d := map[string][]string{"reviews": a.known(s.Reviews, nil), "coding": a.known(s.Coding, codingSkills), "checks": a.known(s.Checks, nil)}
	for _, k := range []string{"reviews", "checks"} {
		if len(d[k]) == 0 {
			d[k] = a.reviewSkill()
		}
	}
	return d
}

// addUsed runs once: reviews and tasks from before get the skills that theirs use,
// because a skill that is not ticked now means that Claude leaves it out.
func (a *App) addUsed() error {
	if a.st.settings().Set3 {
		return nil
	}
	all := a.skills()
	return a.st.edit(func(s *State) error {
		s.Settings.Set3 = true
		for _, r := range s.Reviews {
			r.Skills = withUsed(all, r.Skills)
			if r.Dev != nil {
				r.Dev.Skills, r.Dev.Checks = withUsed(all, r.Dev.Skills), withUsed(all, r.Dev.Checks)
			}
		}
		return nil
	})
}
