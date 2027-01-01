package app

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Other programs on the desktop: Chrome, notifications and the clipboard.

// icon is where build.sh or the package put it.
func (a *App) icon() string {
	p := ".local/share/icons/hicolor/256x256/apps/worklens.png"
	if f := filepath.Join(a.home, p); exists(f) {
		return f
	}
	return "/usr/share/icons/hicolor/256x256/apps/worklens.png"
}

// notify shows a notification. A click on it, or on one of its buttons, brings
// the window forward on a tab of that review or task; see goTo in the page.
func (a *App) notify(title, text, review, tab string, buttons ...string) {
	plain := []string{"-a", "WorkLens", "-i", a.icon()}
	args := append(slices.Clone(plain), "-A", "default=Open")
	for _, b := range buttons {
		args = append(args, "-A", "open="+b)
	}
	if a.notes == nil { // a test without the rest of the app
		return
	}
	ctx, stop := context.WithTimeout(a.notes, 2*time.Hour)
	go func() {
		defer stop()
		out, err := exec.CommandContext(ctx, "notify-send", append(args, "--", title, text)...).Output()
		if err != nil && ctx.Err() == nil { // an older one without clicks
			_ = exec.CommandContext(ctx, "notify-send", append(plain, "--", title, text)...).Run()
		}
		if s := strings.TrimSpace(string(out)); s == "default" || s == "open" {
			a.Show()
			a.send("goto", review+" "+tab)
		}
	}()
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

// showFile opens the folder of a file with the file selected.
func showFile(f string) error {
	u := url.URL{Scheme: "file", Path: f}
	if _, err := run(5*time.Second, "", "gdbus", "call", "--session", "--dest", "org.freedesktop.FileManager1", "--object-path", "/org/freedesktop/FileManager1",
		"--method", "org.freedesktop.FileManager1.ShowItems", "['"+strings.ReplaceAll(u.String(), "'", "%27")+"']", ""); err == nil {
		return nil
	}
	return spawn("", "xdg-open", filepath.Dir(f))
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

func copyText(t string) error { return copyAs("", []byte(t)) }

// copyAs puts something of this type on the clipboard; text when it is empty.
func copyAs(kind string, b []byte) error {
	bin, flag := []string{"xclip", "-selection", "clipboard"}, "-t"
	if os.Getenv("XDG_SESSION_TYPE") == "wayland" {
		if _, err := exec.LookPath("wl-copy"); err == nil {
			bin, flag = []string{"wl-copy"}, "--type"
		}
	}
	if kind != "" {
		bin = append(bin, flag, kind)
	}
	if _, err := exec.LookPath(bin[0]); err != nil {
		return errors.New("xclip is not installed. Install it with: sudo apt install xclip")
	}
	c := exec.Command(bin[0], bin[1:]...)
	c.Stdin = bytes.NewReader(b)
	return c.Run()
}
