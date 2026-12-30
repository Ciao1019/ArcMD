package prefs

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
