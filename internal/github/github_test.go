package github

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Nothing but reading may leave the computer.
func TestOnlyReads(t *testing.T) {
	got := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got++
		if r.URL.Path == "/away" {
			http.Redirect(w, r, "http://localhost:1/x", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer s.Close()
	old := apiBase
	apiBase = s.URL
	defer func() { apiBase = old }()
	send := func(method, path, body string) error {
		var b []byte
		if body != "" {
			b = []byte(body)
		}
		_, err := send("x", method, path, b, &struct{}{})
		return err
	}
	for _, c := range [][3]string{
		{"POST", "repos/odoo/odoo/pulls/1/reviews", `{"event":"COMMENT"}`}, {"POST", "repos/odoo/odoo/issues/1/comments", `{"body":"x"}`},
		{"PATCH", "repos/odoo/odoo/pulls/1", `{}`}, {"PUT", "repos/odoo/odoo/pulls/1/merge", ""}, {"DELETE", "repos/odoo/odoo/git/refs/x", ""}, {"POST", "user/repos", ""},
		{"POST", "graphql", `{"query":"mutation{addComment(input:{}){clientMutationId}}","variables":{}}`},
		{"POST", "graphql", `{"query":"mutation{x}"}`}, {"GET", "graphql", `{"query":"mutation{x}"}`},
	} {
		if err := send(c[0], c[1], c[2]); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s %s was not refused: %v", c[0], c[1], err)
		}
	}
	if got != 0 {
		t.Fatalf("%d refused requests still reached the server", got)
	}
	if err := send("GET", "user", ""); err != nil {
		t.Error(err)
	}
	if err := send("GET", "away", ""); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Error("followed a redirect to another server:", err)
	}
}

type flaky struct {
	fails, calls int
	err          error
}

func (f *flaky) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.calls++; f.calls <= f.fails {
		return nil, &net.OpError{Op: "dial", Err: f.err}
	}
	w := httptest.NewRecorder()
	_, _ = w.WriteString(`{"login":"sam"}`)
	return w.Result(), nil
}

// A network problem is tried once more and is never taken for a bad token.
func TestUnreached(t *testing.T) {
	old, wait := client, retryWait
	retryWait = 0
	defer func() { client, retryWait = old, wait }()
	dns := &net.DNSError{Err: "i/o timeout", Name: "api.github.com", IsTimeout: true}
	client = &http.Client{Transport: &flaky{fails: 1, err: dns}}
	if u, err := Who("x"); err != nil || u.Name != "sam" {
		t.Errorf("no second try: %v %v", u, err)
	}
	for _, c := range []struct {
		err  error
		want string
	}{{dns, "(DNS)"}, {errors.New("connection refused"), "could not be reached"}} {
		f := &flaky{fails: 9, err: c.err}
		client = &http.Client{Transport: f}
		if _, err := Who("x"); err == nil || errors.Is(err, ErrToken) || !strings.Contains(err.Error(), c.want) || f.calls != 2 {
			t.Errorf("got %v after %d calls", err, f.calls)
		}
	}
}
