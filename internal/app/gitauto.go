package app

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/spacegit"
	"github.com/egoist/mygo/ui"
)

// gitAutoCommitTitle is the commit message of a scheduled auto-commit.
const gitAutoCommitTitle = "自动提交"

// gitAutoCommitChanged resets the schedule after the auto-commit preferences
// changed, and saves them.
func (a *App) gitAutoCommitChanged() {
	a.gitPanel.autoNext = time.Time{}
	a.savePrefs()
}

// gitAutoCommitTick runs scheduled auto-commits for every managed repository.
// It is called from maintainWindow, like the other background timers.
func (a *App) gitAutoCommitTick() {
	c := ui.Current()
	p := &a.gitPanel
	if a.prefs == nil || !a.prefs.GitAutoCommit {
		p.autoNext = time.Time{}
		return
	}
	every := time.Duration(a.prefs.EffectiveGitAutoCommitInterval()) * time.Minute
	now := c.Now()
	if p.autoNext.IsZero() {
		p.autoNext = now.Add(every)
	}
	if !now.Before(p.autoNext) {
		p.autoNext = now.Add(every)
		if !p.autoRunning {
			a.gitAutoCommitNow()
		}
	}
	if wait := p.autoNext.Sub(now); wait > 0 {
		a.wakeModelAfter(wait)
	}
}

// autoCommitRoots returns every distinct repository root that holds spaces,
// including the shared repository.
func (a *App) autoCommitRoots() []string {
	if a == nil || a.state == nil {
		return nil
	}
	seen := map[string]bool{}
	var roots []string
	add := func(root string) {
		if root == "" {
			return
		}
		root = filepath.Clean(root)
		if seen[root] {
			return
		}
		seen[root] = true
		roots = append(roots, root)
	}
	for _, sp := range a.state.Spaces {
		root, _ := a.gitPlaceOf(sp)
		add(root)
	}
	if a.gitPanel.way == gitShared {
		if main := a.gitMain(); main != "" && spacegit.IsRepo(main) {
			add(main)
		}
	}
	slices.Sort(roots)
	return roots
}

// gitAutoCommitNow saves open documents and commits pending changes in every
// managed repository. Repositories with a pending merge, another running
// operation, or nothing to commit are left alone.
func (a *App) gitAutoCommitNow() {
	p := &a.gitPanel
	if p.autoRunning || a.prefs == nil || !a.prefs.GitAutoCommit {
		return
	}
	p.ensure()
	active := a.gitRoot()
	var ready []string
	for _, root := range a.autoCommitRoots() {
		if !spacegit.IsRepo(root) || !spacegit.MergeSince(root).IsZero() || p.running[root] > 0 {
			continue
		}
		if root == active && ((p.busy != gitIdle && p.busy != gitReading) || p.reading != 0) {
			continue
		}
		if a.gitShares(root) {
			if _, err := os.Stat(filepath.Join(root, spacegit.SpacesManifestFile)); err == nil {
				_, _ = a.writeGitSpacesManifest()
			}
		}
		if !a.flushGitRoot(root) {
			continue
		}
		ready = append(ready, root)
	}
	if len(ready) == 0 {
		return
	}
	p.autoRunning = true
	title := i18n.T(gitAutoCommitTitle)
	a.inBackground(func() func() {
		var committed []string
		for _, root := range ready {
			snap, err := spacegit.Status(root)
			if err != nil || !snap.IsRepo || snap.PendingMerge != nil || len(snap.Changes) == 0 {
				continue
			}
			if _, err := spacegit.CommitAll(root, title, "", "", ""); err == nil {
				committed = append(committed, root)
			}
		}
		return func() {
			p.autoRunning = false
			if slices.Contains(committed, a.gitRoot()) {
				a.refreshGitState(p.open)
			}
			a.gitRest()
		}
	})
}
