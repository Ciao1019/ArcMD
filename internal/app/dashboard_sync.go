package app

import (
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/dashboard"
	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// invalidateDashboard marks cached dashboard task/stat data stale so the next
// dashboard frame refreshes incrementally.
func (a *App) invalidateDashboard(spaceID string) {
	if spaceID == "" || spaceID == a.dashboard.spaceID {
		a.dashboard.gen++
	}
}

// ensureDashboardData refreshes the space's cached task and word summaries when
// the active space or its files changed.
func (a *App) ensureDashboardData(sp *space.Space) {
	if sp == nil {
		return
	}
	d := &a.dashboard
	if d.spaceID != sp.ID {
		d.spaceID = sp.ID
		d.diskTasks = nil
		d.scannedGen = 0
		d.gen++
		d.showAllRecent = false
		d.showAllTasks = false
		d.query = ""
		d.scroll = ui.ScrollState{}
	}
	if d.scannedGen == d.gen || d.busy {
		if d.busy && d.scannedGen != d.gen {
			d.again = true
		}
		return
	}
	if d.cache == nil {
		d.cache = make(map[string]map[string]dashboard.CacheEntry)
	}
	targetID := sp.ID
	targetGen := d.gen
	rootDir := sp.Root
	var extFiles map[string]string
	if sp.IsExternal() {
		extFiles = maps.Clone(sp.ExternalFiles)
		if extFiles == nil {
			extFiles = map[string]string{}
		}
	}
	docsCopy := slices.Clone(a.docs)
	prevCache := maps.Clone(d.cache[targetID])
	d.busy = true
	finish := func(tasks []dashboard.Task, nextCache map[string]dashboard.CacheEntry) {
		d.busy = false
		if d.cache == nil {
			d.cache = make(map[string]map[string]dashboard.CacheEntry)
		}
		d.cache[targetID] = nextCache
		if d.spaceID == targetID {
			d.diskTasks = tasks
			d.scannedGen = targetGen
		}
		if d.again {
			d.again = false
			if active := a.state.ActiveSpace(); active != nil && active.Dashboard {
				a.ensureDashboardData(active)
			}
		}
	}
	post := a.asyncPost()
	if post == nil {
		tasks, nextCache := dashboard.ScanSpace(rootDir, extFiles, docsCopy, prevCache)
		finish(tasks, nextCache)
		return
	}
	go func() {
		tasks, nextCache := dashboard.ScanSpace(rootDir, extFiles, docsCopy, prevCache)
		post(func() { finish(tasks, nextCache) })
	}()
}

// dashboardLiveData overlays live edits (tasks and word counts) from any
// resident open documents belonging to sp.
func (a *App) dashboardLiveData(sp *space.Space) ([]dashboard.Task, map[string]int) {
	if sp == nil {
		return nil, nil
	}
	liveTasks := map[string][]dashboard.Task{}
	liveWords := map[string]int{}
	now := a.now
	if now.IsZero() {
		now = time.Now()
	}
	for _, doc := range a.residentDocuments() {
		if doc == nil || doc.space != sp || doc.loadErr != nil || !dashboard.IsTaskScannable(doc.rel) {
			continue
		}
		mod := now
		if n := vault.Find(a.tree, doc.rel); n != nil && !n.Modified.IsZero() && !doc.dirty() {
			mod = n.Modified
		}
		if doc.sourceHasPendingEdits() {
			liveTasks[doc.rel] = dashboard.ExtractMarkdownTasks(doc.rel, doc.preview, mod)
			liveWords[doc.rel] = dashboard.CountMarkdownWords(doc.preview)
		} else if committed := doc.committedForRead(); committed != nil {
			liveTasks[doc.rel] = dashboard.ExtractDocumentTasks(doc.rel, committed, mod)
			liveWords[doc.rel] = dashboard.CountWords(committed.PlainText())
		}
	}
	return dashboard.MergeLiveTasks(a.dashboard.diskTasks, liveTasks), liveWords
}

// toggleDashboardTask flips a task checkbox directly from the Space Dashboard,
// updating either the resident open editor or the file on disk.
func (a *App) toggleDashboardTask(sp *space.Space, task dashboard.Task) {
	if sp == nil {
		return
	}
	wantChecked := !task.Checked
	if res := a.residentDocument(sp.ID, task.Path); res != nil && res.loadErr == nil {
		if res.source && res.sourceInit {
			updated, ok := dashboard.ToggleMarkdownTask(res.preview, task.Line, task.TaskIndex, wantChecked)
			if !ok {
				a.invalidateDashboard(sp.ID)
				return
			}
			res.preview = updated
			res.noteSourceText()
			if a.autosaveEnabled() {
				_ = res.save()
			}
			a.invalidateDashboard(sp.ID)
			a.refreshSearch()
			return
		}
		if res.ed != nil {
			if blk := findTaskBlock(res.ed.Doc, task); blk != nil {
				if blk.Checked != wantChecked {
					res.ed.Engine.ToggleTask(blk.ID)
				}
				if a.autosaveEnabled() {
					_ = res.save()
				}
				a.invalidateDashboard(sp.ID)
				a.refreshSearch()
				return
			}
		}
	}
	raw, err := readFile(sp, task.Path)
	if err != nil {
		a.notify("更新待办失败。%v", err)
		a.invalidateDashboard(sp.ID)
		return
	}
	var updated string
	if strings.EqualFold(path.Ext(task.Path), ".arcmd") {
		doc, err := model.Decode(raw)
		if err != nil {
			a.notify("更新待办失败。%v", err)
			return
		}
		blk := findTaskBlock(doc, task)
		if blk == nil {
			a.invalidateDashboard(sp.ID)
			return
		}
		blk.Checked = wantChecked
		encoded, err := doc.Encode()
		if err != nil {
			a.notify("更新待办失败。%v", err)
			return
		}
		updated = encoded
	} else {
		var ok bool
		updated, ok = dashboard.ToggleMarkdownTask(raw, task.Line, task.TaskIndex, wantChecked)
		if !ok {
			a.invalidateDashboard(sp.ID)
			return
		}
	}
	if err := writeFile(sp, task.Path, updated); err != nil {
		a.notify("保存待办修改失败。%v", err)
		return
	}
	a.refreshTree()
	a.refreshSearch()
	a.invalidateDashboard(sp.ID)
}

// openDashboardTask opens task's document and scrolls/reveals the matching task block.
func (a *App) openDashboardTask(sp *space.Space, task dashboard.Task) {
	if sp == nil {
		return
	}
	a.openIn(sp, task.Path)
	if a.doc == nil || a.doc.space != sp || a.doc.rel != task.Path || a.doc.loadErr != nil {
		return
	}
	if a.doc.source || a.doc.ed == nil {
		return
	}
	if blk := findTaskBlock(a.doc.ed.Doc, task); blk != nil {
		a.doc.ed.RevealBlock(blk.ID)
	}
}

func findTaskBlock(doc *model.Document, task dashboard.Task) *model.Block {
	if doc == nil {
		return nil
	}
	var all []*model.Block
	var walk func([]*model.Block)
	walk = func(blocks []*model.Block) {
		for _, b := range blocks {
			if b == nil {
				continue
			}
			if b.Kind == "task" {
				all = append(all, b)
			}
			if len(b.Children) > 0 {
				walk(b.Children)
			}
		}
	}
	walk(doc.Blocks)
	if task.BlockID != "" {
		for _, b := range all {
			if b.ID == task.BlockID {
				return b
			}
		}
	}
	if task.TaskIndex >= 0 && task.TaskIndex < len(all) {
		return all[task.TaskIndex]
	}
	for _, b := range all {
		if strings.TrimSpace(b.Text()) == task.Text && b.Checked == task.Checked {
			return b
		}
	}
	for _, b := range all {
		if strings.TrimSpace(b.Text()) == task.Text {
			return b
		}
	}
	return nil
}
