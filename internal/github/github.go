// Package github is the only way WorkLens talks to GitHub's API.
package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Everything WorkLens asks GitHub's API goes through this file, and it can only
// read. The token is asked for with read permission only, and readOnly below
// refuses every other kind of request before it leaves the computer, whatever
// the token would allow.

// Only a test build changes this, when it is compiled.
var apiBase = "https://api.github.com"

type readOnly struct{}

func (readOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.URL.String(), apiBase+"/") {
		return nil, errors.New("refused: this is not GitHub's API")
	}
	if r.Method == http.MethodGet && r.Body == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	// GitHub gives the state of review comments only through GraphQL, which
	// uses POST for reading too. One fixed query is accepted.
	if r.Method == http.MethodPost && r.URL.Path == "/graphql" && r.Body != nil {
		b, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		var q map[string]json.RawMessage
		var text string
		if json.Unmarshal(b, &q) == nil && len(q) == 2 && q["variables"] != nil && json.Unmarshal(q["query"], &text) == nil && text == threadsQuery {
			c := r.Clone(r.Context())
			c.Body, c.ContentLength = io.NopCloser(bytes.NewReader(b)), int64(len(b))
			return http.DefaultTransport.RoundTrip(c)
		}
	}
	return nil, errors.New("refused: WorkLens only reads from GitHub")
}

var client = &http.Client{Timeout: 40 * time.Second, Transport: readOnly{}}

var (
	ErrNotFound = errors.New("not found")
	ErrToken    = errors.New("GitHub does not accept the token. It may be expired or deleted, so connect again in Settings")
)

const threadsQuery = `query($owner:String!,$name:String!,$n:Int!,$endCursor:String){repository(owner:$owner,name:$name){pullRequest(number:$n){reviewThreads(first:60,after:$endCursor){pageInfo{hasNextPage endCursor} nodes{id isResolved isOutdated path line originalLine comments(first:30){nodes{author{login} body url diffHunk}}}}}}}`

// Get reads one address of the API into a value.
func Get(token, path string, into any) error {
	_, err := send(token, http.MethodGet, path, nil, into)
	return err
}

// Threads reads one page of the review comments of a PR.
func Threads(token, owner, name string, pr int, cursor, into any) error {
	q, err := json.Marshal(map[string]any{"query": threadsQuery, "variables": map[string]any{"owner": owner, "name": name, "n": pr, "endCursor": cursor}})
	if err != nil {
		return err
	}
	_, err = send(token, http.MethodPost, "graphql", q, into)
	return err
}

func send(token, method, path string, body []byte, into any) (http.Header, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	r, err := http.NewRequest(method, apiBase+"/"+path, rd)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Accept", "application/vnd.github+json")
	r.Header.Set("User-Agent", "WorkLens")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := client.Do(r)
	if dial := (*net.OpError)(nil); errors.As(err, &dial) && dial.Op == "dial" { // it never reached GitHub, so once more
		time.Sleep(retryWait)
		if r.GetBody != nil {
			r.Body, _ = r.GetBody()
		}
		res, err = client.Do(r)
	}
	if err != nil {
		return nil, unreached(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case res.StatusCode == 401:
		return nil, ErrToken
	case res.StatusCode == 404:
		return nil, ErrNotFound
	case res.StatusCode == 429 || res.StatusCode == 403 && (res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""):
		if token == "" {
			return nil, errors.New("GitHub's hourly limit without sign-in is used up")
		}
		return nil, errors.New("GitHub's request limit is used up. Try again later")
	case res.StatusCode != 200:
		var m struct{ Message string }
		_ = json.Unmarshal(b, &m)
		return nil, fmt.Errorf("GitHub answered %s %s", res.Status, m.Message)
	}
	return res.Header, json.Unmarshal(b, into)
}

var retryWait = time.Second

// unreached says in plain words why there is no answer.
func unreached(err error) error {
	var dns *net.DNSError
	var dial *net.OpError
	var out net.Error
	switch {
	case errors.As(err, &dns):
		return fmt.Errorf("your computer could not look up the address of %s (DNS). Check your internet connection", dns.Name)
	case errors.As(err, &out) && out.Timeout():
		return errors.New("GitHub did not answer in time. Check your internet connection")
	case errors.As(err, &dial):
		return errors.New("GitHub could not be reached. Check your internet connection")
	}
	return err
}

// User is the owner of a token, and what the token may do.
type User struct {
	State  string            `json:"state"` // none, ok, or wait: there is a token, but GitHub has not answered yet
	Name   string            `json:"user"`
	Error  string            `json:"error"`
	Rights string            `json:"rights"` // see Who
	Scopes []string          `json:"scopes"`
	Access map[string]string `json:"access"`
}

// Who asks whose token this is, and what is known about its rights: "write"
// with the scopes, "unknown" when GitHub does not tell, or "" for read only.
func Who(t string) (User, error) {
	var u struct{ Login string }
	h, err := send(t, http.MethodGet, "user", nil, &u)
	if err != nil {
		return User{}, err
	}
	g := User{State: "ok", Name: u.Login}
	if _, told := h["X-Oauth-Scopes"]; !told {
		g.Rights = "unknown"
		return g, nil
	}
	for _, s := range strings.Split(h.Get("X-Oauth-Scopes"), ",") {
		if s = strings.TrimSpace(s); s != "" && !strings.HasPrefix(s, "read:") && s != "user:email" {
			g.Rights = "write"
			g.Scopes = append(g.Scopes, s)
		}
	}
	return g, nil
}

// TokenPage is GitHub's page for a new token, with the form already filled in.
func TokenPage(private bool) string {
	q := url.Values{"name": {"WorkLens read only"}, "description": {"Lets WorkLens read pull requests. No write access."}, "expires_in": {"90"}}
	if private {
		q.Set("target_name", "odoo")
		q.Set("pull_requests", "read")
	}
	return "https://github.com/settings/personal-access-tokens/new?" + q.Encode()
}
