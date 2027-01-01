package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
	"worklens/internal/gate"
)

// New skills that Claude writes from your description, and deleting skills.

// Draft is a skill that Claude wrote and you have not saved yet.
type Draft struct {
	Name string `json:"name"`
	What string `json:"what"` // what you asked for
	Text string `json:"text"`
}

const draftWait = 6 * time.Minute

const draftBox = ".skill" // stands in for the name of a review; reviews cannot start with a dot

func (a *App) draftFile() string { return filepath.Join(a.dir, "skill-draft.json") }

func (a *App) draft() *Draft {
	b, err := os.ReadFile(a.draftFile())
	d := &Draft{}
	if err != nil || json.Unmarshal(b, d) != nil {
		return nil
	}
	return d
}

func (a *App) dropDraft() error {
	if err := os.Remove(a.draftFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// freeSkill tells whether a new skill can have this name.
func (a *App) freeSkill(name string) error {
	if !nameRe.MatchString(name) {
		return errors.New("use letters, numbers and dashes for the skill name")
	}
	if _, err := a.skill(name); err == nil {
		return fmt.Errorf("there is already a skill named %s. Choose another name", name)
	}
	return nil
}

// draftSkill lets Claude write a skill. With a text, it changes that text.
func (a *App) draftSkill(name, what, text string) error {
	if what = strings.TrimSpace(what); what == "" {
		return errors.New("say what the skill should do")
	}
	if text == "" {
		if d := a.draft(); d != nil {
			return fmt.Errorf("save or discard the draft of %s first", d.Name)
		}
	}
	if err := a.freeSkill(name); err != nil {
		return err
	}
	if err := a.canClaude(); err != nil {
		return err
	}
	if !a.signedIn() {
		return errors.New("you are not signed in to Claude. Open Claude in a review, or run claude once in a terminal")
	}
	ctx, stop := context.WithTimeout(context.Background(), draftWait)
	err := a.job("", func(step func(string)) error {
		defer stop()
		a.mu.Lock()
		a.stopDraft = stop
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			a.stopDraft = nil
			a.mu.Unlock()
		}()
		step("Claude is writing the skill " + name)
		out, err := a.writeSkill(ctx, name, what, text)
		if errors.Is(ctx.Err(), context.Canceled) {
			a.toast("Stopped. No skill was made")
			return nil
		}
		if err != nil {
			return err
		}
		d := Draft{name, what, out}
		if old := a.draft(); text != "" && old != nil {
			d.What = old.What
		}
		b, _ := json.Marshal(d)
		if err := os.WriteFile(a.draftFile(), b, 0o600); err != nil {
			return err
		}
		a.send("skill", name)
		return nil
	})
	if err != nil {
		stop()
	}
	return err
}

func draftPrompt(name, what, text string) string {
	task := "Write a new Claude Code skill named " + name + ". What the user wants it to do:\n\n" + what
	if text != "" {
		task = "This is the draft of a Claude Code skill named " + name + ":\n\n<draft>\n" + text + "\n</draft>\n\nChange it as the user asks, and keep the rest as it is:\n\n" + what
	}
	return task + `

Write the complete skill to ./` + outName + `/SKILL.md with the Write tool. That one file is the whole skill, so do not refer to other files that you would have to make.
- Start with frontmatter between --- lines: name: ` + name + `, and a description of one to three sentences that says what the skill does and when to use it. Claude chooses skills by that description, so name the situations and words that should bring it up.
- Then clear steps in Markdown: what to look at, what to do, what the result looks like, and what to avoid. Be specific and short, and leave out what Claude knows anyway.
- You may read the user's other skills in ~/.claude/skills for their style. Do not invent commands, paths or rules that the user did not give; when something important is unknown, let the skill ask for it.
- The Odoo code is not available here, so do not look for it.
- You cannot ask the user anything now. Do not do the skill's work itself; only write the file.`
}

// writeSkill runs Claude once, without any repository.
func (a *App) writeSkill(ctx context.Context, name, what, text string) (string, error) {
	clean := func() {
		_ = os.RemoveAll(a.outDir(draftBox))
		a.dropTalks(draftBox)
		_ = os.RemoveAll(a.talks(draftBox))
	}
	clean()
	defer clean()
	gw, err := gate.Open(filepath.Join(a.dir, "run", "g"+randHex(4)), gate.ClaudeHosts, nil, nil)
	if err != nil {
		return "", err
	}
	defer gw.Close()
	c, done, err := a.claudeCmd(&Review{Name: draftBox}, gw, nil, false, []string{"claude", "-p", "--allowedTools", "Read", "Grep", "Glob",
		"Write(./" + outName + "/**)", "Edit(./" + outName + "/**)", "--", draftPrompt(name, what, text)})
	if err != nil {
		return "", err
	}
	defer done()
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.WaitDelay = 2 * time.Second
	var said strings.Builder
	c.Stdout, c.Stderr = &said, &said
	if err := c.Start(); err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, func() { _ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
	err = c.Wait()
	stop()
	if ctx.Err() != nil {
		return "", errors.New("Claude took too long and was stopped. Try again with a shorter description")
	}
	b, rerr := os.ReadFile(filepath.Join(a.outDir(draftBox), "SKILL.md"))
	if err != nil || rerr != nil {
		words := strings.TrimSpace(ansi.ReplaceAllString(said.String(), ""))
		if words == "" {
			words = "it gave no reason"
		}
		return "", errors.New("Claude did not write the skill: " + cut(words, 400))
	}
	return fixSkill(name, string(b))
}

var nameLine = regexp.MustCompile(`(?m)^name:.*$`)

// fixSkill makes sure that the skill has the name you chose.
func fixSkill(name, text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")) + "\n"
	at := nameLine.FindStringIndex(text)
	if frontmatterMissing(text) || at == nil {
		return "", errors.New("the skill needs first lines between --- with name and description, or Claude will not find it")
	}
	return text[:at[0]] + "name: " + name + text[at[1]:], nil
}

// plainSkill is the start of a skill that you write yourself.
func plainSkill(name, what string) string {
	return "---\nname: " + name + "\ndescription: >-\n  " + oneLine(what) + "\n---\n\n# " + name + "\n\n" + strings.TrimSpace(what) + "\n"
}

// saveNewSkill puts a new skill in ~/.claude/skills.
func (a *App) saveNewSkill(name, text string) error {
	if err := a.freeSkill(name); err != nil {
		return err
	}
	text, err := fixSkill(name, text)
	if err != nil {
		return err
	}
	dir := filepath.Join(a.home, ".claude/skills", name)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return fmt.Errorf("could not make the folder of the skill: %w", err)
	}
	return os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o644)
}

// ---- deleting ----

// howToDelete tells what deleting a skill does: "folder" moves its folder away,
// "link" removes only the link, "clone" the link and the repository that
// WorkLens downloaded for it. Skills inside a checkout are not ours to delete.
func (a *App) howToDelete(s Skill) string {
	if !s.Linked || s.Repo != "" && s.Repo != "added" {
		return ""
	}
	i, err := os.Lstat(s.entry)
	switch {
	case err != nil:
		return ""
	case i.Mode()&os.ModeSymlink == 0:
		return "folder"
	case s.Repo == "added":
		return "clone"
	}
	return "link"
}

// deleteSkill removes a skill of yours. Files are not destroyed: they move to
// WorkLens' data folder, so a mistake can be undone by hand.
func (a *App) deleteSkill(name string) error {
	s, err := a.skill(name)
	if err != nil {
		return err
	}
	how := a.howToDelete(s)
	if how == "" {
		return fmt.Errorf("%s belongs to your %s checkout, so WorkLens does not delete it", name, s.Repo)
	}
	away := ""
	switch how {
	case "folder":
		away = s.entry
	case "clone":
		top := filepath.Join(a.dir, "skill-repos")
		rel, err := filepath.Rel(top, s.Path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return errors.New("the folder of this skill is not where it should be")
		}
		away = filepath.Join(top, strings.Split(rel, "/")[0])
	}
	if away != "" {
		bin := a.deletedSkills()
		if err := os.MkdirAll(bin, 0o700); err != nil {
			return err
		}
		if _, err := run(time.Minute, "", "mv", "-T", "--", away, filepath.Join(bin, name+"-"+time.Now().Format("20060102-150405.000"))); err != nil {
			return err
		}
	}
	if how != "folder" {
		if err := os.Remove(s.entry); err != nil {
			return err
		}
	}
	if _, err := a.skill(name); err == nil { // another one with this name takes its place
		return nil
	}
	return a.st.edit(func(st *State) error {
		for _, r := range st.Reviews {
			r.Skills = slices.DeleteFunc(slices.Clone(r.Skills), func(x string) bool { return x == name })
		}
		return nil
	})
}

func (a *App) deletedSkills() string { return filepath.Join(a.dir, "deleted-skills") }
