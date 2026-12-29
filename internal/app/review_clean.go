package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Deleting what a review made: databases, outputs, conversations and git refs.

func (a *App) talks(name string) string { return filepath.Join(a.dir, "claude", name) }

// ownDBs are the databases that WorkLens created for a review, also those from
// before you changed the database name. One that another review uses is left out.
func (a *App) ownDBs(rev *Review) []string {
	l := slices.Clone(rev.OldDBs)
	if rev.BaseCreated {
		l = append(l, rev.DB+"_base")
	}
	if rev.DBCreated {
		l = append(l, rev.DB)
	}
	for _, r := range a.st.reviews() {
		if r.Name != rev.Name {
			l = slices.DeleteFunc(l, func(d string) bool { return d == r.DB || d == r.DB+"_base" })
		}
	}
	slices.Sort(l)
	return slices.Compact(l)
}

// dropReviewDBs deletes those databases with their filestores.
func (a *App) dropReviewDBs(name string) error {
	rev, err := a.st.review(name)
	if err != nil {
		return err
	}
	l := a.ownDBs(rev)
	if len(l) == 0 {
		return errors.New("WorkLens did not create this database, so it does not delete it")
	}
	a.stopServers(name)
	for _, db := range l {
		if err := a.dropDB(db); err != nil {
			return err
		}
		if err := a.st.editReview(name, func(r *Review) error {
			r.OldDBs = slices.DeleteFunc(r.OldDBs, func(d string) bool { return d == db })
			if db == r.DB {
				r.DBCreated, r.Installed = false, ""
			}
			if db == r.DB+"_base" {
				r.BaseCreated = false
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// dropRefs removes the private git refs that no other review needs. Git frees
// the space of their commits later, in its own clean up.
func (a *App) dropRefs(rev *Review) {
	for _, repo := range repoNames() {
		dir := a.mainRepo(repo)
		if !exists(dir) {
			continue
		}
		p, base := rev.PRs[repo], rev.baseOf(repo)
		usePR, useBase := false, false
		for _, r := range a.st.reviews() {
			if r.Name == rev.Name {
				continue
			}
			q := r.PRs[repo]
			usePR = usePR || p != nil && q != nil && q.Num == p.Num
			useBase = useBase || r.baseOf(repo) == base && (q != nil || isCore(repo) || r.Dev != nil && r.Dev.Bases[repo] != "")
		}
		if p != nil {
			_, _ = git(dir, "branch", "-D", "worklens/"+rev.Name)
			if !usePR {
				_, _ = git(dir, "update-ref", "-d", prRef(p.Num))
				_, _ = git(dir, "update-ref", "-d", incomingRef(p.Num))
			}
		}
		if rev.Dev != nil {
			_, _ = git(dir, "update-ref", "-d", devRef(rev.Dev.Branch))
		}
		if !useBase && (p != nil || isCore(repo) || rev.Dev != nil) {
			_, _ = git(dir, "update-ref", "-d", baseRef(base))
		}
	}
}

// deleteOutputs deletes one file from the Outputs tab, or all with file "".
func (a *App) deleteOutputs(name, file string) error {
	if _, err := a.st.review(name); err != nil {
		return err
	}
	_ = a.outputs(name)
	r, err := os.OpenRoot(a.outDir(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer r.Close()
	if file != "" {
		if file != filepath.Base(file) || file == "." || file == ".." {
			return errors.New("no such file")
		}
		return r.Remove(filepath.Join("outputs", file))
	}
	d, err := r.Open("outputs")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	es, err := d.ReadDir(-1)
	d.Close()
	for _, e := range es { // the folder itself stays, because an open Claude uses it
		if x := r.RemoveAll(filepath.Join("outputs", e.Name())); x != nil {
			err = x
		}
	}
	return err
}

func diskUse(p string) int64 {
	if !exists(p) {
		return 0
	}
	out, _ := run(time.Minute, "", "du", "-sk", "--", p)
	n, _ := strconv.ParseInt(strings.SplitN(out, "\t", 2)[0], 10, 64)
	return n << 10
}

// sizes tells how much space each part of a review takes, in bytes.
func (a *App) sizes(name string) (map[string]any, error) {
	rev, err := a.st.review(name)
	if err != nil {
		return nil, err
	}
	dbs := a.ownDBs(rev)
	var db int64
	for _, d := range dbs {
		db += diskUse(a.filestore(d))
		if dbRe.MatchString(d) {
			out, _ := run(waitShort, "", "psql", "-d", "postgres", "-Atc", "select pg_database_size(datname) from pg_database where datname = '"+d+"'")
			n, _ := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
			db += n
		}
	}
	return map[string]any{"dbs": dbs, "db": db, "code": diskUse(a.reviewDir(name)), "out": diskUse(a.outputs(name)), "talk": diskUse(a.talks(name))}, nil
}

// space tells how much every review and task takes, with the code of each
// repository on its own, and how much is free on the disk.
func (a *App) space() (map[string]any, error) {
	names := []string{}
	for _, r := range a.st.reviews() {
		names = append(names, r.Name)
	}
	all := map[string]any{}
	var mu sync.Mutex
	err := each(names, func(name string) error {
		z, err := a.sizes(name)
		if err != nil {
			return nil // it was removed meanwhile
		}
		repos, rest := map[string]int64{}, z["code"].(int64)
		for _, r := range repoNames() {
			if n := diskUse(a.wt(name, r)); n > 0 {
				repos[r] = n
				rest -= n
			}
		}
		if rest < 10<<20 { // only the folders themselves
			rest = 0
		}
		z["repos"], z["rest"] = repos, rest // rest: the base side of a UI review
		mu.Lock()
		all[name] = z
		mu.Unlock()
		return nil
	})
	var fs syscall.Statfs_t
	free := int64(0)
	if syscall.Statfs(a.st.settings().Root, &fs) == nil {
		free = int64(fs.Bavail) * fs.Bsize
	}
	return map[string]any{"space": all, "free": free}, err
}

// leftovers are folders of reviews that were removed before WorkLens deleted
// everything.
func (a *App) leftovers() []string {
	have, l := map[string]bool{}, []string{}
	for _, r := range a.st.reviews() {
		have[r.Name] = true
	}
	for _, sub := range []string{"claude", "out"} {
		es, _ := os.ReadDir(filepath.Join(a.dir, sub))
		for _, e := range es {
			if e.IsDir() && !have[e.Name()] {
				l = append(l, filepath.Join(sub, e.Name()))
			}
		}
	}
	return l
}

func (a *App) deleteLeftovers() error {
	for _, p := range a.leftovers() {
		if err := os.RemoveAll(filepath.Join(a.dir, p)); err != nil {
			return err
		}
	}
	return nil
}
