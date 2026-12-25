// worklens-box runs inside the bwrap sandbox. The sandbox has no network, so
// this opens local ports that lead, through sockets WorkLens put there, to the
// few places it allows. Then it runs the real command.
//
//	worklens-box 3128=/worklens/run/gate.sock 8070=/worklens/run/p8070.sock -- claude ...
package main

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	args := os.Args[1:]
	for len(args) > 0 && args[0] != "--" {
		port, sock, _ := strings.Cut(args[0], "=")
		l, err := net.Listen("tcp", "127.0.0.1:"+port)
		if err != nil {
			fmt.Fprintln(os.Stderr, "sandbox port:", err)
			os.Exit(1)
		}
		go serve(l, sock)
		args = args[1:]
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "nothing to run")
		os.Exit(2)
	}
	c := exec.Command(args[1], args[2:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	if err := c.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	go func() {
		for s := range sig {
			if s != syscall.SIGINT { // the terminal already sends Ctrl+C to the program itself
				_ = c.Process.Signal(s)
			}
		}
	}()
	if err := c.Wait(); err != nil {
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() >= 0 {
			os.Exit(e.ExitCode())
		}
		os.Exit(1)
	}
}

func serve(l net.Listener, sock string) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			u, err := net.Dial("unix", sock)
			if err != nil {
				return
			}
			defer u.Close()
			go func() { _, _ = io.Copy(u, c); _ = u.(*net.UnixConn).CloseWrite() }()
			_, _ = io.Copy(c, u)
		}()
	}
}
