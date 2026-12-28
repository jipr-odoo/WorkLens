package gate

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

// The sandbox reaches only the listed hosts, and only over HTTPS.
func TestOnlyListedHosts(t *testing.T) {
	g, err := Open(filepath.Join(t.TempDir(), "g"), ClaudeHosts, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	for _, line := range []string{
		"CONNECT github.com:443", "CONNECT evilanthropic.com:443", "CONNECT claude.ai.evil.com:443",
		"CONNECT api.anthropic.com:80", "CONNECT 127.0.0.1:443", "GET http://api.anthropic.com/",
	} {
		c, err := net.Dial("unix", filepath.Join(g.Dir, "gate.sock"))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(c, "%s HTTP/1.1\r\nHost: api.anthropic.com\r\n\r\n", line)
		r, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil || r.StatusCode != http.StatusForbidden {
			t.Errorf("%s was not refused: %v %v", line, r, err)
		}
		c.Close()
	}
	for h, want := range map[string]bool{"api.anthropic.com": true, "claude.ai": true, "claude.com": false, "xclaude.ai": false} {
		if allowed(h, ClaudeHosts) != want {
			t.Errorf("%s: allowed is not %v", h, want)
		}
	}
}
