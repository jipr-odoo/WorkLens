package app

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type Editor struct {
	Name  string `json:"name"`
	Cmd   string `json:"cmd"`
	Found bool   `json:"found"`
}

func editors() []Editor {
	l := []Editor{{"VS Code", "code", false}, {"VSCodium", "codium", false}, {"Sublime Text", "subl", false}, {"Cursor", "cursor", false}, {"PyCharm", "pycharm", false}, {"Zed", "zed", false}}
	for i := range l {
		_, err := exec.LookPath(l[i].Cmd)
		l[i].Found = err == nil
	}
	return l
}

// editorArgs opens a folder, and a file in it when one is given.
func editorArgs(s Settings, dir, file string, line int) ([]string, error) {
	cmd := []string{s.Editor}
	if s.Editor == "other" {
		if cmd = strings.Fields(s.EditorCmd); len(cmd) == 0 {
			return nil, errors.New("write the command of your editor in Settings first")
		}
	}
	if _, err := exec.LookPath(cmd[0]); err != nil {
		return nil, errors.New(cmd[0] + " was not found on this computer. Choose another editor in Settings > General")
	}
	if file == "" {
		return append(cmd, dir), nil
	}
	at := file
	if line > 0 {
		at += ":" + strconv.Itoa(line)
	}
	switch s.Editor {
	case "code", "codium", "cursor":
		return append(cmd, dir, "--goto", at), nil
	case "subl", "zed":
		return append(cmd, dir, at), nil
	case "pycharm":
		return append(cmd, "--line", strconv.Itoa(max(line, 1)), file), nil
	}
	return append(cmd, file), nil
}

func (a *App) openEditor(name, repo, file string, line int) error {
	set, dir := a.st.settings(), a.st.settings().Root
	if name != "" {
		if _, err := a.st.review(name); err != nil {
			return err
		}
		dir = a.reviewDir(name)
	}
	if file != "" {
		if !slices.Contains(a.trees(name), repo) || !filepath.IsLocal(file) {
			return errors.New("that file cannot be opened")
		}
		if file = filepath.Join(a.wt(name, repo), file); !exists(file) {
			return errors.New("that file is not in this folder any more")
		}
	}
	args, err := editorArgs(set, dir, file, line)
	if err != nil {
		return err
	}
	return spawn("", args...)
}
