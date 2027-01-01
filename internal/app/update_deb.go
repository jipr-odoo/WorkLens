package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A new version for WorkLens that was installed from the .deb file: it is
// downloaded from the release, checked, and installed by Ubuntu itself, which
// asks for your password. WorkLens never sees that password.

// Only a test build changes this, when it is compiled.
var debFrom = sourcePage + "/releases/download"

var packaged = "/usr/" // where the package puts the program

const debName = "worklens_amd64.deb"

var sumRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// downloads is your Downloads folder, whatever its name is in your language.
func (a *App) downloads() string {
	if d, err := run(5*time.Second, "", "xdg-user-dir", "DOWNLOAD"); err == nil {
		if d = strings.TrimSpace(d); filepath.IsAbs(d) && exists(d) {
			return d
		}
	}
	return filepath.Join(a.home, "Downloads")
}

func (a *App) installDeb(ctx context.Context, v string) error {
	dir := a.downloads()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file := filepath.Join(dir, "worklens_"+v+"_amd64.deb")
	from := debFrom + "/v" + v + "/" + debName
	a.upLog("Downloading " + from + "\n")
	part, err := os.CreateTemp(dir, ".worklens-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name()) // gone already when all went well
	defer part.Close()
	h := sha256.New()
	n, err := fetchTo(ctx, from, io.MultiWriter(part, h), 300<<20)
	if err != nil {
		return fmt.Errorf("could not download the new version: %w", err)
	}
	a.upLog(fmt.Sprintf("%.1f MB\n", float64(n)/1e6))

	a.upStep(1)
	var sum strings.Builder
	if _, err := fetchTo(ctx, from+".sha256", &sum, 4096); err != nil {
		return fmt.Errorf("could not download the checksum: %w", err)
	}
	want, _, _ := strings.Cut(strings.TrimSpace(sum.String()), " ")
	if got := hex.EncodeToString(h.Sum(nil)); !sumRe.MatchString(want) || got != want {
		return errors.New("the downloaded file is not complete or was changed, so it was not installed")
	}
	a.upLog("SHA-256 " + want + "\n")
	if err := part.Chmod(0o644); err != nil {
		return err
	}
	if err := part.Close(); err != nil {
		return err
	}
	if err := os.Rename(part.Name(), file); err != nil {
		return err
	}
	a.mu.Lock()
	a.up.File = file
	a.mu.Unlock()
	out, err := run(30*time.Second, "", "dpkg-deb", "--show", "--showformat", "${Package} ${Version}", file)
	if err != nil || strings.TrimSpace(out) != "worklens "+v {
		return fmt.Errorf("the file of release v%s is not WorkLens %s, so it was not installed", v, v)
	}

	a.upStep(2)
	a.upLog("$ pkexec apt-get install " + a.short(file) + "\n")
	c := exec.CommandContext(ctx, "pkexec", "apt-get", "-y", "-o", "DPkg::Lock::Timeout=60", "install", file)
	c.Dir = "/"
	c.WaitDelay = 2 * time.Second
	c.Stdout = upWriter{a}
	c.Stderr = c.Stdout
	if err := c.Run(); err != nil {
		var x *exec.ExitError
		switch {
		case ctx.Err() != nil:
			return errors.New("the installation was stopped")
		case errors.As(err, &x) && x.ExitCode() == 126:
			return errors.New("you closed the password window, so nothing was installed")
		case errors.Is(err, exec.ErrNotFound) || errors.As(err, &x) && x.ExitCode() == 127:
			return errors.New("Ubuntu could not ask for your password. Press Show the file and open it with a double click")
		}
		return errors.New("Ubuntu could not install it. The output says why")
	}
	if out, err := run(10*time.Second, "", a.exe, "--version"); err != nil || strings.TrimSpace(out) != v {
		return errors.New("it was installed, but the new program does not start")
	}
	_ = os.Remove(file)
	return nil
}

// fetchTo downloads a file of a release, at most max bytes.
func fetchTo(ctx context.Context, from string, to io.Writer, max int64) (int64, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return 0, err
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return 0, errors.New("it was stopped")
		}
		return 0, errors.New("GitHub cannot be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GitHub answered %s", res.Status)
	}
	n, err := io.Copy(to, io.LimitReader(res.Body, max+1))
	if err == nil && n > max {
		err = errors.New("the file is too large")
	}
	return n, err
}
