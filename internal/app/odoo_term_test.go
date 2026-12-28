package app

import (
	"strings"
	"testing"
)

func TestServerCommands(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		is   bool
		port int
	}{
		{"/x/.venv/bin/python /c/odoo-bin -d a --http-port=8070", true, 8070},
		{"python3 odoo-bin -d a --http-port=8070 --http-port 9000", true, 9000},
		{"./odoo-bin -p 8071 -d a", true, 8071},
		{"./odoo-bin server -p8072", true, 8072},
		{"./odoo-bin", true, 8069},
		{"python3 odoo-bin shell -d a", false, 0},
		{"vim odoo-bin", false, 0},
		{"python3 other.py", false, 0},
	} {
		args := strings.Fields(c.cmd)
		if got := isServer(args); got != c.is {
			t.Errorf("isServer(%q) = %v", c.cmd, got)
		}
		if c.is && portIn(args) != c.port {
			t.Errorf("portIn(%q) = %d", c.cmd, portIn(args))
		}
	}
}
