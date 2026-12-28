// Package gate is the network gateway of the sandbox. Claude reaches only the
// hosts and local ports that it lists.
package gate

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Hosts Claude needs. A leading dot allows every subdomain.
var ClaudeHosts = []string{".anthropic.com", ".claude.com", "claude.ai", ".claude.ai"}

// Skills that try the screens also install their browser tools.
var UIHosts = []string{"pypi.org", "files.pythonhosted.org", "cdn.playwright.dev", "playwright.download.prss.microsoft.com"}

type Gate struct {
	Dir string
	ls  []net.Listener
}

// Open starts the gateway, as sockets in dir. Close stops it. For each port
// that the sandbox sees, at gives the port on this computer at that moment, or
// 0 when nothing may be reached there now.
func Open(dir string, hosts []string, ports []int, at func(int) int) (*Gate, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	g := &Gate{Dir: dir}
	listen := func(name string, f func(net.Conn)) error {
		p := filepath.Join(dir, name)
		_ = os.Remove(p)
		l, err := net.Listen("unix", p)
		if err != nil {
			return err
		}
		g.ls = append(g.ls, l)
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go f(c)
			}
		}()
		return nil
	}
	err := listen("gate.sock", func(c net.Conn) { proxy(c, hosts) })
	for _, p := range ports {
		if err == nil {
			err = listen(fmt.Sprintf("p%d.sock", p), func(c net.Conn) {
				to := at(p)
				if to == 0 {
					c.Close()
					return
				}
				u, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", to), 5*time.Second)
				if err != nil {
					c.Close()
					return
				}
				join(c, c, u)
			})
		}
	}
	if err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

func (g *Gate) Close() {
	for _, l := range g.ls {
		l.Close()
	}
	_ = os.RemoveAll(g.Dir)
}

func allowed(host string, hosts []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range hosts {
		if host == h || (h[0] == '.' && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// proxy accepts only "CONNECT host:443" to an allowed host.
func proxy(c net.Conn, hosts []string) {
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReader(c)
	req, err := http.ReadRequest(br)
	if err != nil {
		c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	host, port, err := net.SplitHostPort(req.Host)
	if req.Method != http.MethodConnect || err != nil || port != "443" || !allowed(host, hosts) {
		fmt.Fprint(c, "HTTP/1.1 403 Blocked by the WorkLens sandbox\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		c.Close()
		return
	}
	u, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 20*time.Second)
	if err != nil {
		fmt.Fprint(c, "HTTP/1.1 502 Not reachable\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		c.Close()
		return
	}
	fmt.Fprint(c, "HTTP/1.1 200 OK\r\n\r\n")
	join(c, br, u)
}

func join(c net.Conn, from io.Reader, u net.Conn) {
	defer c.Close()
	defer u.Close()
	go func() {
		_, _ = io.Copy(u, from)
		if t, ok := u.(*net.TCPConn); ok {
			_ = t.CloseWrite()
		}
	}()
	_, _ = io.Copy(c, u)
}
