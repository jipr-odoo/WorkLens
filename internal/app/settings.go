package app

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var endingRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,30}$`)

var bgRe = regexp.MustCompile(`^[a-z]{1,20}$`)

var colourRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func anys(v any) []any { l, _ := v.([]any); return l }

const maxEvery = 999 * 24 * 60 // minutes

// the buttons of a review and of a task that can be next to its title
var pinnable = map[string][]string{
	"work": {"pr", "task", "runbot", "fetch", "rebase", "dedit", "del"},
	"dev":  {"task", "runbot", "drebase", "dedit", "ddel"},
}

func setSettings(s *Settings, in map[string]any) error {
	for k, v := range in {
		str, _ := v.(string)
		num, _ := v.(float64)
		switch k {
		case "theme":
			if str != "light" && str != "dark" && str != "system" {
				return errors.New("unknown theme")
			}
			s.Theme = str
		case "accent":
			if !colourRe.MatchString(str) {
				return errors.New("unknown colour")
			}
			s.Accent = str
		case "bg":
			if !bgRe.MatchString(str) {
				return errors.New("unknown background")
			}
			s.Bg = str
		case "bgStr":
			s.BgStr = min(40, max(5, int(num)))
		case "pollMin":
			s.PollMin = min(maxEvery, max(0, int(num)))
		case "runbotMin":
			s.RunbotMin = min(maxEvery, max(0, int(num)))
		case "nav":
			l := []string{}
			for _, x := range anys(v) {
				l = append(l, fmt.Sprint(x))
			}
			if c := slices.Sorted(slices.Values(l)); !slices.Equal(c, []string{"dev", "skills", "work"}) {
				return errors.New("unknown page")
			}
			s.Nav = l
		case "taskUrl":
			u, err := checkTaskURL(str)
			if err != nil {
				return err
			}
			s.TaskURL = u
		case "pins":
			m, _ := v.(map[string]any)
			pins := maps.Clone(s.Pins)
			if pins == nil {
				pins = map[string][]string{}
			}
			for page, on := range m {
				all := pinnable[page]
				if all == nil {
					return errors.New("unknown page")
				}
				pins[page] = slices.DeleteFunc(slices.Clone(all), func(b string) bool { return !slices.Contains(anys(on), any(b)) })
			}
			s.Pins = pins
		case "editor":
			if str != "other" && !slices.ContainsFunc(editors(), func(e Editor) bool { return e.Cmd == str }) {
				return errors.New("unknown editor")
			}
			s.Editor = str
		case "editorCmd":
			s.EditorCmd = strings.TrimSpace(str)
		case "ending":
			if str = strings.Trim(strings.TrimSpace(str), "-"); str != "" && !endingRe.MatchString(str) {
				return errors.New("use only letters, numbers, dots, dashes and underscores for the ending")
			}
			s.Ending = str
		case "root":
			if !filepath.IsAbs(str) || !exists(filepath.Join(str, "community")) {
				return errors.New("that folder has no community checkout")
			}
			s.Root = filepath.Clean(str)
		case "venv":
			dir, err := readVenv(str)
			if err != nil {
				return err
			}
			s.Venv = dir
		case "defaults": // the skills that are chosen by themselves
			m, _ := v.(map[string]any)
			for k, to := range map[string]*[]string{"reviews": &s.Reviews, "coding": &s.Coding, "checks": &s.Checks} {
				if m[k] == nil {
					continue
				}
				l := []string{}
				for _, x := range anys(m[k]) {
					n := fmt.Sprint(x)
					if !nameRe.MatchString(n) {
						return errors.New("unknown skill")
					}
					l = append(l, n)
				}
				*to = l
			}
		case "python":
			if !filepath.IsAbs(str) || !exists(str) {
				return errors.New("there is no Python at that place")
			}
			s.Python = str
		}
	}
	return nil
}
