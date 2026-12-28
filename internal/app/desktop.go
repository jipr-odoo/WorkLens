package app

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Other programs on the desktop: Chrome, notifications and the clipboard.

func (a *App) notifyCmd(title, text string, more ...string) *exec.Cmd {
	args := append([]string{"-a", "WorkLens", "-i", filepath.Join(a.home, ".local/share/icons/hicolor/256x256/apps/worklens.png")}, more...)
	return exec.Command("notify-send", append(args, "--", title, text)...)
}

func (a *App) notify(title, text string) {
	c := a.notifyCmd(title, text)
	if c.Start() == nil {
		go func() { _ = c.Wait() }()
	}
}

func openChrome(u string) error {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "https" && !(p.Scheme == "http" && p.Hostname() == "localhost")) {
		return errors.New("that link cannot be opened")
	}
	bin := "google-chrome"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "xdg-open"
	}
	return spawn("", bin, u)
}

func spawn(dir string, args ...string) error {
	c := exec.Command(args[0], args[1:]...)
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// clipboardText reads the clipboard for a terminal, because the window gives its
// page no key for that.
func clipboardText() (string, error) {
	args := []string{"xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-o"}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			args = []string{"wl-paste", "--no-newline", "--type", "text"}
		}
	}
	if _, err := exec.LookPath(args[0]); err != nil {
		return "", errors.New("xclip is not installed. Install it with: sudo apt install xclip")
	}
	t, _ := run(5*time.Second, "", args...) // an error means that there is no text
	if len(t) > 4<<20 {
		return "", errors.New("the text on the clipboard is too long for a terminal")
	}
	return t, nil
}

func copyText(t string) error {
	bin := []string{"xclip", "-selection", "clipboard"}
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		if _, err := exec.LookPath("wl-copy"); err == nil {
			bin = []string{"wl-copy"}
		}
	}
	c := exec.Command(bin[0], bin[1:]...)
	c.Stdin = strings.NewReader(t)
	return c.Run()
}
