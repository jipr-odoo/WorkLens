package app

import (
	"errors"
	"time"
)

// making is the review or task that is being made: the blinking card in the
// list on the left. After a failure it stays, so that you can try again.
type making struct {
	Kind   string `json:"kind"` // work or dev, the page it belongs to
	Name   string `json:"name"`
	Text   string `json:"text"` // what happens now
	Step   int    `json:"step"` // from 0
	Steps  int    `json:"steps"`
	At     int64  `json:"at"` // Unix milliseconds, so that the animation goes on after a new drawing
	StepAt int64  `json:"stepAt"`
	Error  string `json:"error"`

	run func(step func(string)) (string, error)
}

// make runs m.run in the background and shows its progress in the card. run
// calls made when the new one is there; what it does after that has no card.
func (a *App) make(m making) error {
	now := time.Now().UnixMilli()
	m.Text, m.Step, m.Error, m.At, m.StepAt = "Starting", -1, "", now, now
	p := &m
	a.mu.Lock()
	if a.jobs[""] != "" {
		a.mu.Unlock()
		return errors.New("WorkLens is still busy with something else; wait until it is done")
	}
	old := a.making
	a.making, a.makingJob = p, true
	a.mu.Unlock()
	err := a.job("", func(step func(string)) error {
		defer func() { a.mu.Lock(); a.makingJob = false; a.mu.Unlock() }()
		err := safely(func() error {
			_, err := p.run(func(s string) {
				a.mu.Lock()
				p.Text, p.Step, p.StepAt = s, min(p.Step+1, p.Steps-1), time.Now().UnixMilli()
				a.mu.Unlock()
				step(s)
			})
			return err
		})
		a.mu.Lock()
		here := a.making == p
		if here && err != nil {
			p.Error = plainErr(err)
		}
		a.mu.Unlock()
		if here && err != nil { // the card shows why
			a.send("notmade", p.Kind)
			return nil
		}
		return err
	})
	if err != nil {
		a.mu.Lock()
		a.making, a.makingJob = old, false
		a.mu.Unlock()
	}
	return err
}

// made takes the card away, because the new review or task is in the list now.
func (a *App) made(event, name string) {
	a.mu.Lock()
	a.making = nil
	a.mu.Unlock()
	a.send(event, name)
}

// makeAgain starts again with everything you entered the first time.
func (a *App) makeAgain() error {
	a.mu.Lock()
	m := a.making
	if m == nil || m.Error == "" {
		a.mu.Unlock()
		return errors.New("there is nothing to try again")
	}
	c := *m
	a.mu.Unlock()
	return a.make(c)
}

func (a *App) dropMaking() {
	a.mu.Lock()
	if a.making != nil && a.making.Error != "" {
		a.making = nil
	}
	a.mu.Unlock()
	a.changed()
}
