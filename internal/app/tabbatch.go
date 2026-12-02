package app

import (
	"slices"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

type tabCloseScope int

const (
	closeOthers tabCloseScope = iota
	closeRight
	closeAll
)

type tabCloseCommand struct {
	label        string
	scope        tabCloseScope
	includeFixed bool
}

var tabCloseCommands = []tabCloseCommand{
	{"关闭其他标签", closeOthers, false},
	{"关闭右侧标签", closeRight, false},
	{"关闭所有未固定标签", closeAll, false},
	{"关闭其他标签（含固定标签）", closeOthers, true},
	{"关闭所有标签（含固定标签）", closeAll, true},
}

func (cmd tabCloseCommand) matches(tab tabEntry, index, anchor int) bool {
	if tab.fixed && !cmd.includeFixed {
		return false
	}
	switch cmd.scope {
	case closeOthers:
		return index != anchor
	case closeRight:
		return index > anchor
	default:
		return cmd.scope == closeAll
	}
}

func (a *App) tabBatchMenu(menu *ui.Menu, session *spaceSession, anchor int) func() {
	var action func()
	for index, cmd := range tabCloseCommands {
		if index == 0 || cmd.includeFixed != tabCloseCommands[index-1].includeFixed {
			menu.Separator()
		}
		enabled := false
		for pos, tab := range session.tabs {
			if cmd.matches(tab, pos, anchor) {
				enabled = true
				break
			}
		}
		item := menuItem(menu, nil, i18n.T(cmd.label))
		if item.Disabled(!enabled).Chosen() {
			ref := session.tabs[anchor].place
			action = func() { a.closeTabBatch(session, ref, cmd) }
		}
	}
	return action
}

func (a *App) closeTabBatch(session *spaceSession, anchor place, cmd tabCloseCommand) {
	index := session.tabIndex(anchor)
	if index < 0 {
		return
	}
	var targets []tabEntry
	var leaving []*document
	for pos, tab := range session.tabs {
		if cmd.matches(tab, pos, index) {
			targets = append(targets, tab)
			if tab.doc != nil && !a.tabHeldElsewhere(session, tab.doc) {
				leaving = append(leaving, tab.doc)
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	finish := func() {
		sp := a.state.ActiveSpace()
		if sp == nil || a.sessions[sp.ID] != session {
			return
		}
		a.finishTabBatch(session, targets)
	}
	if !a.confirmLeaveDocs(leaving, finish) {
		return
	}
	finish()
}

func (a *App) tabHeldElsewhere(current *spaceSession, doc *document) bool {
	for _, session := range a.sessions {
		if session != current && (session.doc == doc || slices.ContainsFunc(session.tabs, func(tab tabEntry) bool { return tab.doc == doc })) {
			return true
		}
	}
	return slices.ContainsFunc(a.windows, func(window *docWindow) bool { return window.doc == doc })
}

func (a *App) finishTabBatch(session *spaceSession, targets []tabEntry) {
	a.syncSplit()
	removed := make(map[place]bool, len(targets))
	for _, tab := range targets {
		ref := tab.place
		if tab.doc != nil {
			ref = place{tab.doc.space.ID, tab.doc.rel}
		}
		removed[ref] = true
	}
	var retired []*document
	session.tabs = slices.DeleteFunc(session.tabs, func(tab tabEntry) bool {
		if !removed[tab.place] {
			return false
		}
		retired = append(retired, tab.doc)
		return true
	})
	session.tabMRU = slices.DeleteFunc(session.tabMRU, func(ref place) bool { return removed[ref] })
	if session.activeTab != nil && removed[*session.activeTab] {
		session.activeTab = nil
	}
	wasRemoved := func(doc *document) bool { return doc != nil && removed[place{doc.space.ID, doc.rel}] }
	if wasRemoved(session.doc) {
		session.doc = nil
	}
	if group := session.split; group != nil {
		current := group.panes[group.active]
		before := len(group.panes)
		group.panes = slices.DeleteFunc(group.panes, func(pane *splitPane) bool { return wasRemoved(pane.doc) })
		if len(group.panes) < 2 || !slices.ContainsFunc(group.panes, func(pane *splitPane) bool { return pane.doc != nil }) {
			if a.split == group {
				a.split = nil
			}
			session.split, session.splitShown = nil, false
		} else if len(group.panes) != before {
			group.active = max(0, slices.Index(group.panes, current))
			for _, pane := range group.panes {
				pane.factor = 1 / float32(len(group.panes))
			}
			if a.split == group && current != group.panes[group.active] {
				a.split = nil
			}
		}
	}
	if wasRemoved(a.doc) || session.activeTab == nil {
		a.doc = nil
		if next, ok := session.nextTab(); ok {
			a.activateTab(next)
		}
	}
	a.retireClosedDocuments(retired...)
}
