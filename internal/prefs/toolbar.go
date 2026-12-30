package prefs

import (
	"fmt"
	"slices"
)

// These actions join the original writing tools in the unified toolbar.
// Keep the original picker and phone editor restricted to their own catalog.
const (
	ToolbarFormat           = "format"
	ToolbarReadOnly         = "read-only"
	ToolbarComments         = "comments"
	ToolbarQA               = "qa"
	ToolbarGit              = "git"
	ToolbarHistory          = "history"
	ToolbarPageDisplay      = "page-display"
	ToolbarPageWidth        = "page-width"
	ToolbarPageZoom         = "page-zoom"
	ToolbarFocus            = "focus"
	ToolbarOutline          = "outline"
	ToolbarMindMap          = "mind-map"
	ToolbarAddSplit         = "add-split"
	ToolbarHeadingNumbering = "heading-numbering"
	ToolbarListNumbering    = "list-numbering"
)

// IsDocumentToolbarItem accepts stored actions and repeatable separators.
// Whether an action can run depends on the document and the window.
func IsDocumentToolbarItem(id string) bool {
	switch id {
	case ToolbarFormat, ToolbarReadOnly, ToolbarComments, ToolbarQA,
		ToolbarGit, ToolbarHistory, ToolbarPageDisplay, ToolbarPageWidth,
		ToolbarPageZoom, ToolbarFocus, ToolbarOutline, ToolbarMindMap,
		ToolbarAddSplit, ToolbarHeadingNumbering, ToolbarListNumbering:
		return true
	}
	return IsValidToolbarItem(id)
}

const documentToolbarVersion = 1

func (p *Prefs) checkToolbarVersion() error {
	if p.ToolbarVersion < 0 || p.ToolbarVersion > documentToolbarVersion {
		return fmt.Errorf("prefs: unsupported toolbar version %d", p.ToolbarVersion)
	}
	return nil
}

// DefaultDocumentToolbar returns a fresh layout so callers can reorder it.
func DefaultDocumentToolbar() []string {
	return []string{ToolbarFormat, ToolbarReadOnly, ToolbarGit, ToolbarComments, ToolbarQA}
}

// LoadWithDocumentToolbar opts into the unified layout. Ordinary Load must
// remain read-only while the application still draws the fixed buttons.
func (s Store) LoadWithDocumentToolbar() (*Prefs, error) {
	return s.load(true)
}

// Only publish the new version after saving both fields. A failed write
// leaves the next load free to retry, even if the list itself did not change.
func (s Store) upgradeToolbar(p *Prefs) (*Prefs, error) {
	next := *p
	next.ToolbarItems = migrateToolbarItems(p.ToolbarItems)
	next.ToolbarVersion = documentToolbarVersion
	if err := s.Save(&next); err != nil {
		return nil, err
	}
	return &next, nil
}

func migrateToolbarItems(items []string) []string {
	items = normalizeToolbarItems(items, IsDocumentToolbarItem)
	defaults := DefaultDocumentToolbar()
	if !slices.ContainsFunc(items, func(id string) bool { return id != ToolbarSeparator }) {
		return defaults
	}
	// A trailing divider or an existing fixed button already separates
	// the writing tools from any remaining defaults.
	last := items[len(items)-1]
	missing := slices.DeleteFunc(slices.Clone(defaults), func(id string) bool {
		return slices.Contains(items, id)
	})
	if len(missing) > 0 && last != ToolbarSeparator && !slices.Contains(defaults, last) {
		items = append(items, ToolbarSeparator)
	}
	return append(items, missing...)
}
