package app

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/dbview"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

// loadShownDatabase is loadDatabaseFor for a page that only shows what d loads.
// A view can still be sorted and filtered there, but that stays there.
func (a *App) loadShownDatabase(d *document, target string) (*database.Store, dbview.Options, uint64, error) {
	store, opts, _, err := a.loadDatabaseFor(d, target)
	if err != nil {
		return nil, opts, 0, err
	}
	opts.ReadOnly, opts.OnChanged = true, nil
	store = a.ownStore(d, target, store)
	return store, opts, store.Revision(), nil
}

// ownStores are the databases on a page that only shows them, by what the page
// calls them.
type ownStores map[string]storeCopy

// storeCopy is a database as it was at a revision.
type storeCopy struct {
	*database.Store
	of  *database.Store
	rel string // its file
	at  uint64
}

// ownStore is a copy of the open database of, which the pages of d call target,
// for them alone. It is made again when the database changes.
func (a *App) ownStore(d *document, target string, of *database.Store) *database.Store {
	own, now := d.stores[target], of.Revision()
	if own.of != of || own.at != now {
		_, rel, _ := a.resolveDatabaseRef(d, target)
		own = storeCopy{of.Fork(), of, rel, now}
		if d.stores == nil {
			d.stores = ownStores{}
		}
		d.stores[target] = own
	}
	return own.Store
}

// watchStores has the pages in editors, which load their files with d, show the
// databases that they only show as they are now.
func (a *App) watchStores(d *document, editors func() []*editor.Editor) {
	ui.Watch(func() string {
		a.watchModel()
		changed := ""
		for _, target := range slices.Sorted(maps.Keys(d.stores)) {
			own := d.stores[target]
			if now := a.openStore(d.space, own.rel); now == nil {
				changed += own.rel + "\n"
			} else if at := now.Revision(); now != own.of || at != own.at {
				changed += fmt.Sprintln(own.rel, at)
			}
		}
		return changed
	}, func(changed, _ string) {
		if changed != "" {
			for _, ed := range editors() {
				ed.RefreshResources()
			}
		}
	})
}
