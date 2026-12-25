//go:build headless

package main

import (
	"errors"
	"worklens/internal/app"
)

func window(*app.App) { fatal(errors.New("this build has no window; use --headless")) }
