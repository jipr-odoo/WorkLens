// WorkLens reviews Odoo pull requests and develops Odoo tasks in git worktrees.
// This file starts it; the program itself is in internal/app.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"worklens/internal/app"
)

//go:embed frontend
var frontend embed.FS

//go:embed all:extension
var extension embed.FS

//go:embed assets/worklens-box
var box []byte

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fatal(err)
	}
	dir := flag.String("data", filepath.Join(home, ".local/share/worklens"), "folder for WorkLens' own data")
	port := flag.Int("port", app.Port, "local port")
	headless := flag.Bool("headless", false, "no window: print the address and wait")
	flag.Parse()
	if *port == app.Port && app.AlreadyOpen(*dir) {
		return
	}
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port)) // before New, which empties the run folder
	if err != nil {
		fatal(fmt.Errorf("port %d is used by another program: %w", *port, err))
	}
	a, err := app.New(home, *dir, *port, app.Files{Frontend: folder(frontend, "frontend"), Extension: folder(extension, "extension"), Box: box})
	if err != nil {
		fatal(err)
	}
	// no limit on writing: the page keeps a connection open for updates and terminals
	srv := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	go a.Loop()
	if *headless {
		fmt.Println(a.StartURL())
		s := make(chan os.Signal, 1)
		signal.Notify(s, syscall.SIGINT, syscall.SIGTERM)
		<-s
	} else {
		window(a)
	}
	a.Shutdown()
}

func folder(f embed.FS, name string) fs.FS {
	d, err := fs.Sub(f, name)
	if err != nil {
		fatal(err)
	}
	return d
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "WorkLens:", err)
	os.Exit(1)
}
