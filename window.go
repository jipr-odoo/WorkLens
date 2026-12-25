//go:build !headless

package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
	"worklens/internal/app"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed assets/icon.png
var icon []byte

func window(a *app.App) {
	w := application.New(application.Options{
		Name: "WorkLens", Description: "Review Odoo pull requests in worktrees", Icon: icon,
		Linux: application.LinuxOptions{ProgramName: "worklens", ApplicationID: "io.github.worklens.WorkLens"},
	})
	win := w.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "WorkLens", Width: 1440, Height: 900, MinWidth: 480, MinHeight: 500, URL: a.StartURL(),
		Linux: application.LinuxWindow{Icon: icon, WebviewGpuPolicy: application.WebviewGpuPolicyOnDemand},
	})
	// Sometimes the window comes up at its smallest size instead of the one asked
	// for, so check it during the first seconds and correct it.
	grow := func() {
		if w, h := win.Size(); w > 0 && (w < 600 || h < 520) {
			fmt.Fprintf(os.Stderr, "window came up at %dx%d, corrected\n", w, h)
			win.SetSize(1441, 901) // GTK ignores a size it believes it already has
			win.SetSize(1440, 900)
		}
	}
	win.OnWindowEvent(events.Linux.WindowLoadFinished, func(*application.WindowEvent) {
		go func() {
			for range 20 {
				grow()
				time.Sleep(200 * time.Millisecond)
			}
		}()
	})
	var sure atomic.Bool
	a.Quit = func() { sure.Store(true); w.Quit() }
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !sure.Load() && !a.MayClose() {
			e.Cancel()
		}
	})
	a.Show = func() { win.UnMinimise(); win.Show(); grow(); win.Focus() }
	s := make(chan os.Signal, 1)
	signal.Notify(s, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-s; a.Quit() }()
	if err := w.Run(); err != nil {
		a.Shutdown()
		fatal(err)
	}
}
