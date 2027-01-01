package app

import (
	"errors"
	"fmt"
	"time"
)

// setState keeps what GitHub says about the PR being open. A PR that is opened
// again starts over, so a later close warns again.
func (p *PR) setState(i prInfo) (justClosed bool) {
	justClosed = i.Closed && !p.Closed
	if !i.Closed || justClosed {
		p.ClosedOK = false
	}
	if i.Closed {
		p.Clash, p.ClashAt = nil, ""
	}
	p.Closed, p.Merged = i.Closed, i.Merged
	return justClosed
}

// checkClosed asks GitHub whether the PRs are still open. Unless you asked for
// it, it does so rarely, because the limit without a token is low.
func (a *App) checkClosed(now bool) error {
	wait := 10 * time.Minute
	if a.ghUser() == "" {
		wait = time.Hour
	}
	a.mu.Lock()
	skip := !now && time.Since(a.closedAt) < wait
	if !skip {
		a.closedAt = time.Now()
	}
	a.mu.Unlock()
	if skip {
		return nil
	}
	type key struct {
		repo string
		num  int
	}
	got := map[key]*prInfo{}
	var last error
	for _, r := range a.st.reviews() {
		for repo, p := range r.PRs {
			k := key{repo, p.Num}
			if _, ok := got[k]; !ok {
				got[k] = nil
				if i, err := a.prInfo(repo, p.Num); err == nil {
					got[k] = &i
				} else if !errors.Is(err, errNoAccess) {
					last = err
				}
			}
			i := got[k]
			if i == nil || i.Closed == p.Closed && i.Merged == p.Merged {
				continue
			}
			just := false
			_ = a.st.editReview(r.Name, func(x *Review) error {
				if q := x.PRs[repo]; q != nil && q.Num == p.Num {
					if just = q.setState(*i); just {
						x.ClosedSeen, x.ClosedTold = false, false
					}
				}
				return nil
			})
			if just {
				a.tellClosed(r.Name, repo, p.Num)
			}
		}
	}
	return last
}

func (a *App) tellClosed(name, repo string, num int) {
	a.notify("PR closed: "+name, fmt.Sprintf("%s #%d is closed on GitHub. You can remove this review to free the space.", repo, num), name, "")
}
