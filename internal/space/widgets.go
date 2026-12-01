package space

import (
	"slices"
	"strings"
)

// Built-in Space Dashboard widget kinds.
const (
	WidgetStats    = "stats"
	WidgetPinned   = "pinned"
	WidgetRecent   = "recent"
	WidgetTasks    = "tasks"
	WidgetActivity = "activity"
	WidgetNote     = "note"
	WidgetQuick    = "quick"
)

// DashboardWidget is one configurable widget card on a space's Dashboard.
type DashboardWidget struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Span  int    `json:"span,omitempty"` // 1 = half width, 2 = full width; 0 uses kind default
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"` // widget-specific content (e.g. scratchpad note)
	Limit int    `json:"limit,omitempty"`
}

// DefaultWidgetSpan returns the default column span (1 or 2) for kind.
func DefaultWidgetSpan(kind string) int {
	switch kind {
	case WidgetStats, WidgetPinned, WidgetActivity:
		return 2
	default:
		return 1
	}
}

// WidgetAllowMultiple reports whether multiple instances of kind may be added.
func WidgetAllowMultiple(kind string) bool {
	return kind == WidgetNote
}

// EffectiveSpan returns the normalized column span (1 or 2) for w.
func (w DashboardWidget) EffectiveSpan() int {
	if w.Span == 1 || w.Span == 2 {
		return w.Span
	}
	return DefaultWidgetSpan(w.Kind)
}

// DefaultDashboardWidgets returns the balanced starter widget set for a space:
// Pinned (full-width, collapses to a slim strip when empty), Recent Files &
// Tasks (side-by-side equal-height on wide screens), and Activity Heatmap
// (full-width bottom visual anchor).
func DefaultDashboardWidgets() []DashboardWidget {
	return []DashboardWidget{
		{ID: WidgetPinned, Kind: WidgetPinned, Span: 2},
		{ID: WidgetRecent, Kind: WidgetRecent, Span: 1},
		{ID: WidgetTasks, Kind: WidgetTasks, Span: 1},
		{ID: WidgetActivity, Kind: WidgetActivity, Span: 2},
	}
}

// Widgets returns the synced dashboard widgets shared across all spaces,
// falling back to DefaultDashboardWidgets until customized.
func (st *State) Widgets() []DashboardWidget {
	if st == nil {
		return DefaultDashboardWidgets()
	}
	if !st.DashboardCustom && len(st.DashboardWidgets) == 0 {
		return DefaultDashboardWidgets()
	}
	return st.DashboardWidgets
}

// HasWidgetKind reports whether the synced dashboard currently has at least
// one widget of kind.
func (st *State) HasWidgetKind(kind string) bool {
	for _, w := range st.Widgets() {
		if w.Kind == kind {
			return true
		}
	}
	return false
}

func (st *State) materializeWidgets() {
	if !st.DashboardCustom && len(st.DashboardWidgets) == 0 {
		st.DashboardWidgets = DefaultDashboardWidgets()
	}
	st.DashboardCustom = true
}

// AddWidget appends a widget of kind to the synced dashboard layout. For
// single-instance kinds already present, it returns the existing widget.
func (st *State) AddWidget(kind string) (DashboardWidget, bool) {
	if st == nil || strings.TrimSpace(kind) == "" {
		return DashboardWidget{}, false
	}
	st.materializeWidgets()
	if !WidgetAllowMultiple(kind) {
		for _, w := range st.DashboardWidgets {
			if w.Kind == kind {
				return w, false
			}
		}
	}
	id := kind
	if WidgetAllowMultiple(kind) || slices.ContainsFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == id }) {
		id = kind + "-" + NewID()
	}
	w := DashboardWidget{
		ID:   id,
		Kind: kind,
		Span: DefaultWidgetSpan(kind),
	}
	st.DashboardWidgets = append(st.DashboardWidgets, w)
	return w, true
}

// RemoveWidget deletes the widget with id from the synced dashboard layout and
// cleans up any per-space note text stored under id.
func (st *State) RemoveWidget(id string) bool {
	if st == nil || id == "" {
		return false
	}
	st.materializeWidgets()
	i := slices.IndexFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == id })
	if i < 0 {
		return false
	}
	st.DashboardWidgets = slices.Delete(st.DashboardWidgets, i, i+1)
	for _, sp := range st.Spaces {
		delete(sp.DashboardNotes, id)
	}
	return true
}

// SetWidgetSpan sets the column span (1 or 2) of the widget with id across all
// spaces.
func (st *State) SetWidgetSpan(id string, span int) bool {
	if st == nil || (span != 1 && span != 2) {
		return false
	}
	st.materializeWidgets()
	i := slices.IndexFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == id })
	if i < 0 || st.DashboardWidgets[i].EffectiveSpan() == span {
		return false
	}
	st.DashboardWidgets[i].Span = span
	return true
}

// StepWidget moves the widget with id by delta (-1 up, +1 down) across all
// spaces.
func (st *State) StepWidget(id string, delta int) bool {
	if st == nil || delta == 0 {
		return false
	}
	st.materializeWidgets()
	i := slices.IndexFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == id })
	if i < 0 {
		return false
	}
	to := min(max(i+delta, 0), len(st.DashboardWidgets)-1)
	if to == i {
		return false
	}
	w := st.DashboardWidgets[i]
	st.DashboardWidgets = slices.Delete(st.DashboardWidgets, i, i+1)
	st.DashboardWidgets = slices.Insert(st.DashboardWidgets, to, w)
	return true
}

// MoveWidget moves the widget fromID to the slot of toID across all spaces.
func (st *State) MoveWidget(fromID, toID string) bool {
	if st == nil || fromID == "" || toID == "" || fromID == toID {
		return false
	}
	st.materializeWidgets()
	from := slices.IndexFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == fromID })
	to := slices.IndexFunc(st.DashboardWidgets, func(w DashboardWidget) bool { return w.ID == toID })
	if from < 0 || to < 0 || from == to {
		return false
	}
	w := st.DashboardWidgets[from]
	st.DashboardWidgets = slices.Delete(st.DashboardWidgets, from, from+1)
	if to > len(st.DashboardWidgets) {
		to = len(st.DashboardWidgets)
	}
	st.DashboardWidgets = slices.Insert(st.DashboardWidgets, to, w)
	return true
}

// ResetDashboardWidgets restores the default synced widget layout across all
// spaces.
func (st *State) ResetDashboardWidgets() {
	if st == nil {
		return
	}
	st.DashboardWidgets = nil
	st.DashboardCustom = false
}

// DashboardNote returns this space's note text for the given synced note
// widget ID.
func (s *Space) DashboardNote(widgetID string) string {
	if s == nil || widgetID == "" {
		return ""
	}
	return s.DashboardNotes[widgetID]
}

// SetDashboardNote stores this space's note text for the given synced note
// widget ID.
func (s *Space) SetDashboardNote(widgetID, text string) bool {
	if s == nil || widgetID == "" {
		return false
	}
	if s.DashboardNotes[widgetID] == text {
		return false
	}
	if text == "" {
		delete(s.DashboardNotes, widgetID)
		return true
	}
	if s.DashboardNotes == nil {
		s.DashboardNotes = map[string]string{}
	}
	s.DashboardNotes[widgetID] = text
	return true
}
