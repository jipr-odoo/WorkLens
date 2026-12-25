package app

import (
	"strings"
	"testing"
	"time"
)

// WorkLens never pushes, and never uses the gh program.
func TestRefusesPush(t *testing.T) {
	for _, c := range [][]string{{"gh", "api", "user"}, {"git", "push"}, {"git", "-C", "/", "push", "origin"}} {
		if _, err := run(time.Second, t.TempDir(), c...); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Error(c, "was not refused")
		}
	}
}
