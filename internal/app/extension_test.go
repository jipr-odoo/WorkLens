package app

import (
	"testing"
	"time"
)

func TestTakeFill(t *testing.T) {
	const pr = "https://github.com/odoo/odoo/pull/88"
	line := &Fill{URL: pr + "/files", Items: []FillItem{{Path: "a.py", Line: 3}}, at: time.Now()}
	reply := &Fill{URL: pr, Items: []FillItem{{Reply: "discussion_r101"}}, at: time.Now()}
	a := &App{fills: map[string]*Fill{line.URL: line, reply.URL: reply}}
	for _, c := range []struct {
		page string
		want *Fill
	}{
		{pr + "8#discussion_r101", nil}, // another PR
		{pr + "#discussion_r101", reply},
		{pr + "#discussion_r101", nil}, // only once
		{pr + "/files#diff-1R3", line},
		{pr + "/files#diff-1R3", nil},
	} {
		if got := a.takeFill(c.page); got != c.want {
			t.Errorf("takeFill(%s) = %v", c.page, got)
		}
	}
}
