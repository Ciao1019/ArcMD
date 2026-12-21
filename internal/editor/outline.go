package editor

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"weak"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/tex"
	"github.com/Ciao1019/ArcMD/internal/textlayout"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The outline presents a minimalist floating line-style TOC by default (left
// edge unless Options.OutlineRight is set): quiet horizontal tick lines scaled
// by heading level at rest that expand into a full translucent outline card on
// hover with a cubic-bezier transition. Readers can fold/unfold sub-headings
// inside the outline (reflected in the collapsed tick lines as well), fold or
// expand all levels from the header, or pin the outline open (pushing the page
// aside on wide panes and floating over narrow panes).

const (
	// outlineWidth is the default room the open outline takes; drag resize
	// clamps within [outlineMinWidth, outlineMaxWidth].
	outlineWidth    = 248
	outlineMinWidth = 160
	outlineMaxWidth = 400
	// outlineMinPage is the narrowest page the outline makes room beside;
	// narrower panes float it over the page. Once floated, widening waits
	// until outlineMinPage+width+2 so the outline coming back never makes the
	// page narrower than before it folded.
	outlineMinPage = 600
	// outlineRow is the standard height of an entry.
	outlineRow = 28
	// outlineAll is how many headings the outline builds every row for;
	// a longer one builds those in view and outlineSpare on either side.
	outlineAll   = 36
	outlineSpare = 12
	// outlineIndent is the standard step-in per heading level.
	outlineIndent = 12
	// outlineSlide is how long the page takes to slide over.
	outlineSlide = 220 * time.Millisecond
	// outlineFloatDuration is how long the floating TOC takes to reveal/hide.
	outlineFloatDuration = 220 * time.Millisecond
	// outlineHoverOpenDelay prevents accidental popups on quick pointer brushes
	// and lets an immediate click on the tick rail pin the outline directly.
	outlineHoverOpenDelay = 50 * time.Millisecond
	// outlineHoverCloseDelay absorbs brief edge grazes or tooltip overlaps so
	// moving to the top toolbar never jitters or collapses unexpectedly.
	outlineHoverCloseDelay = 120 * time.Millisecond
	// outlineCollapsedWidth is the width of the quiet tick-line rail at rest
	// (fits the longest active H1 tick of 44px plus horizontal padding).
	outlineCollapsedWidth float32 = 60
	// outlineRailInset is the horizontal distance from the viewport edge to the
	// tick-line rail, nudged cleanly into the page margin.
	outlineRailInset float32 = 18
	// outlinePadY is the symmetric top and bottom inset of the expanded/pinned TOC.
	outlinePadY float32 = 28
	// outlineFloatFadeWidth is the feathered inner-edge width built directly
	// inside the floating TOC panel's own box so the Enter animation compositor
	// layer never clips it (eliminating any hard-edge-to-feather pop-in flash).
	// When pinned beside a wide pane, fade width drops to 0.
	outlineFloatFadeWidth float32 = 24
	// outlineCompactLeftPadding and outlineCompactRightPadding are the minimum
	// page margins required to display the vertically-centered tick-line rail
	// without overlapping left edit controls (+ / grip / H+n) or right marks.
	// Below these thresholds (narrow/split/full-width views), the collapsed TOC
	// compacts into a quiet top-corner 3-line trigger icon.
	outlineCompactLeftPadding  float32 = 156
	outlineCompactRightPadding float32 = 108
	// outlineTickHeight and outlineTickPitch use even DIP metrics (2 / 12) so
	// every tick lands on identical physical pixel phase across 100%, 125%,
	// 150%, and 200% display scales (no alternating fat/thin lines).
	outlineTickHeight       float32 = 2
	outlineTickGap          float32 = 10
	outlineTickPitch        float32 = outlineTickHeight + outlineTickGap
	outlineTickActiveExtend float32 = 10
	// jumpDuration is how long a click on an entry scrolls for.
	jumpDuration = 320 * time.Millisecond
)

type outlineMetrics struct {
	row      float32
	fontSize float32
	indent   float32
	radius   float32
	barInset float32
}

func outlineMetricsFor(density string) outlineMetrics {
	switch density {
	case "compact":
		return outlineMetrics{row: 24, fontSize: 13, indent: 8, radius: 5, barInset: 4.5}
	case "comfortable":
		return outlineMetrics{row: 34, fontSize: 14.5, indent: 14, radius: 7, barInset: 7}
	default:
		return outlineMetrics{row: outlineRow, fontSize: 14, indent: outlineIndent, radius: 6, barInset: 6}
	}
}

func (e *Editor) outlineMetrics() outlineMetrics {
	if e.outlineState.metrics.row <= 0 {
		return outlineMetricsFor("")
	}
	return e.outlineState.metrics
}

func clampOutlineWidth(w float32) float32 {
	if math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) || w <= 0 {
		return outlineWidth
	}
	d := float32(math.Round(float64(w)))
	return min(outlineMaxWidth, max(outlineMinWidth, d))
}

type outlineMode int

const (
	outlineOff      outlineMode = iota // no outline: no headings, or no host
	outlineBeside                      // wide pane: pinning takes room beside the page
	outlineFloating                    // narrow pane: pinning floats over the page
)

type outlineState struct {
	open          bool // the host's pinned choice, for outlineBeside
	set           func(bool)
	setWidth      func(float32)
	right         bool
	width         float32
	room          float32
	metrics       outlineMetrics
	resizing      bool
	dragWidth     float32
	dragOrigin    float32
	dragDist      float32
	mode          outlineMode
	floating      bool    // narrow-pane pinned floating outline is showing
	hovered       bool    // pointer is hovering the unpinned floating TOC
	suppressHover bool    // ignore lingering pointer immediately after unpinning
	target        float32 // the room the outline is to take
	slide         outlineSlideState
	toggled       bool // the reader pinned or unpinned it since the last frame
	// buttonTop is where the outline header aligns beside the page title.
	buttonTop float32
	scrollMax float32
	jump      outlineJump
	// list is where the entries are scrolled; dragging is the heading
	// being dragged, whose row is built while it is out of view so that
	// the drag goes on (outlineRows).
	list scrollPosition

	dragging string

	// collapsed tracks heading IDs whose sub-levels are collapsed inside the
	// outline view only (without mutating the document's own fold state).
	collapsed   map[string]bool
	collapseRev uint64

	// tickAnim stores per-heading smooth width & active-tint interpolation for
	// the single-pass DPI-aligned tick rail painter.
	tickAnim   map[string]*outlineTickAnim
	tickAnimAt time.Time

	// shortActiveID remembers a heading clicked in the outline of a short
	// unscrollable document until the caret moves or the user clicks the page.
	shortActiveID string
	shortCaret    int
	shortClickSeq uint64

	headingsDoc   *document.Document
	headingsRev   uint64
	headingsKnown bool
	headingsHas   bool
	version       uint64
	digest        uint64
	hasDigest     bool
	mathCache     map[outlineMathKey]*outlineMathLayout
}

type outlineTickAnim struct {
	width  float32
	active float32
}

type outlineVisibleItem struct {
	rawIndex    int
	item        outlineItem
	hasChildren bool
	folded      bool
}

type outlineTreeSnapshot struct {
	visible        []outlineVisibleItem
	rawToVis       []int
	topLevel       int
	hasCollapsible bool
	anyCollapsed   bool
	allCollapsed   bool
}

type outlineMathKey struct {
	text     string
	weight   int
	mask     uint64
	row      float32
	fontSize float32
}

type outlineMathObj struct {
	index int
	box   tex.Box
	rect  ui.Rect
	scale float32
}

type outlineMathLayout struct {
	layout  *textlayout.TextLayout
	objects []outlineMathObj
}

// outlineSlideState moves the outline's room from one width to another.
type outlineSlideState struct {
	from, to float32
	start    time.Time
}

// outlineJump scrolls the page to a heading picked in the outline.
type outlineJump struct {
	id             string
	from, to, last float32
	start          time.Time
}

// outlinePageTitleID returns the block ID of a lone document-title H1 (first
// block is H1 and no subsequent H1 exists) so outline folding operates on real
// sections rather than collapsing the entire outline under the page title.
func (e *Editor) outlinePageTitleID() string {
	if !e.Doc.HasPageTitle() || len(e.outline) == 0 {
		return ""
	}
	first := e.outline[0]
	if first.id != e.Doc.Blocks[0].ID || first.level > 1 {
		return ""
	}
	for _, it := range e.outline[1:] {
		if it.level <= first.level {
			return ""
		}
	}
	return first.id
}

// outlineTree computes the visible outline entries after applying per-heading
// outline fold state, together with a mapping from any raw heading index to
// its nearest visible ancestor so active highlights never disappear.
func (e *Editor) outlineTree() outlineTreeSnapshot {
	items := e.outline
	snap := outlineTreeSnapshot{
		rawToVis: make([]int, len(items)),
		topLevel: 6,
	}
	if len(items) == 0 {
		return snap
	}
	for _, it := range items {
		snap.topLevel = min(snap.topLevel, it.level)
	}
	pageTitleID := e.outlinePageTitleID()
	collapsed := e.outlineState.collapsed

	type foldFrame struct {
		level  int
		visIdx int
	}
	var stack []foldFrame
	collapsibleCount := 0
	collapsedCount := 0

	for i, it := range items {
		hasChildren := it.id != pageTitleID && i+1 < len(items) && items[i+1].level > it.level
		isFolded := hasChildren && collapsed[it.id]
		if hasChildren {
			collapsibleCount++
			if isFolded {
				collapsedCount++
			}
		}

		for len(stack) > 0 && it.level <= stack[len(stack)-1].level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			snap.rawToVis[i] = stack[len(stack)-1].visIdx
			continue
		}
		visIdx := len(snap.visible)
		snap.rawToVis[i] = visIdx
		snap.visible = append(snap.visible, outlineVisibleItem{
			rawIndex:    i,
			item:        it,
			hasChildren: hasChildren,
			folded:      isFolded,
		})
		if isFolded {
			stack = append(stack, foldFrame{level: it.level, visIdx: visIdx})
		}
	}
	snap.hasCollapsible = collapsibleCount > 0
	snap.anyCollapsed = collapsedCount > 0
	snap.allCollapsed = collapsibleCount > 0 && collapsedCount == collapsibleCount
	return snap
}

func (e *Editor) toggleOutlineHeadingFold(id string) {
	s := &e.outlineState
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	if s.collapsed[id] {
		delete(s.collapsed, id)
	} else {
		s.collapsed[id] = true
	}
	s.collapseRev++
	e.invalidate()
}

func (e *Editor) collapseAllOutlineHeadings() {
	s := &e.outlineState
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	pageTitleID := e.outlinePageTitleID()
	changed := false
	for i, it := range e.outline {
		if it.id != pageTitleID && i+1 < len(e.outline) && e.outline[i+1].level > it.level {
			if !s.collapsed[it.id] {
				s.collapsed[it.id] = true
				changed = true
			}
		}
	}
	if changed {
		s.collapseRev++
		e.invalidate()
	}
}

func (e *Editor) expandAllOutlineHeadings() {
	s := &e.outlineState
	if len(s.collapsed) == 0 {
		return
	}
	clear(s.collapsed)
	s.collapseRev++
	e.invalidate()
}

// hasHeadings reports whether the outline has more than the page title to
// list.
func (e *Editor) hasHeadings() bool {
	s := &e.outlineState
	rev := e.Revision()
	if s.headingsKnown && s.headingsDoc == e.Doc {
		if s.headingsRev == rev {
			return s.headingsHas
		}
		if change, ok := e.TextChangeSince(s.headingsRev); ok {
			if leaf, exists := e.Engine.LeafByID(change.ID); exists && leaf.Block.Kind != "heading" {
				s.headingsRev = rev
				return s.headingsHas
			}
		}
	}
	if s.headingsDoc != nil && s.headingsDoc != e.Doc {
		clear(s.collapsed)
		clear(s.tickAnim)
		s.tickAnimAt = time.Time{}
		s.hovered = false
		s.suppressHover = false
		s.shortActiveID = ""
		s.shortCaret = 0
		s.shortClickSeq = 0
	}
	has := false
	for i, b := range e.Doc.Blocks {
		if b.Kind == "heading" && b.VisibleText() != "" && !(i == 0 && b.Level <= 1) {
			has = true
			break
		}
	}
	s.headingsDoc, s.headingsRev, s.headingsKnown, s.headingsHas = e.Doc, rev, true, has
	return has
}

// hasBookmarks reports whether the outline has bookmarks to list.
func (e *Editor) hasBookmarks() bool {
	if len(e.bookmarks.marks) == 0 || e.bookmarks.toggle == nil {
		return false
	}
	for b := range BookmarkBlocks(e.Doc.Blocks) {
		if _, ok := e.bookmarks.marks[b.ID]; ok {
			return true
		}
	}
	return false
}

// outlineReserve settles the outline's mode for the pane width and returns
// the room it takes beside the page now, moving to it.
func (e *Editor) outlineReserve(o Options) float32 {
	s := &e.outlineState
	s.open, s.set, s.setWidth = o.Outline, o.SetOutline, o.SetOutlineWidth
	s.right = o.OutlineRight
	s.metrics = outlineMetricsFor(o.OutlineDensity)
	w := clampOutlineWidth(o.OutlineWidth)
	if s.resizing && s.set != nil && s.setWidth != nil && o.Outline {
		w = s.dragWidth
	}
	was := s.mode
	s.mode = outlineOff
	if s.set != nil && (e.hasHeadings() || e.hasBookmarks() || e.hasRelatedCards()) {
		s.mode = outlineFloating
		minPage := float32(outlineMinPage)
		unfolding := was == outlineFloating && s.open
		if unfolding {
			minPage = outlineMinPage + w + 2
		}
		if (!unfolding || !o.Resizing) && o.Width-w >= minPage {
			s.mode = outlineBeside
		}
	}
	if s.mode != outlineBeside || !s.open || s.setWidth == nil {
		s.resizing = false
	}
	s.width = w
	if s.mode != outlineFloating {
		s.floating = false
	}
	if was != s.mode {
		s.hovered = false
		s.suppressHover = false
	}
	if e.ready && was == outlineOff && s.mode == outlineBeside && s.open {
		// The first bookmark of a page without headings brings the outline
		// in under the reader's pointer: it slides, as when opened by hand.
		s.toggled = true
	}
	// Symmetric top/bottom padding keeps the outline balanced vertically.
	s.buttonTop = outlinePadY
	// When pinned beside a wide pane, reserve the outline's width so the
	// document stays symmetrically centered in the remaining space (equal
	// left and right margins) during both pinning and live divider dragging.
	s.target = 0
	if s.mode == outlineBeside && s.open {
		s.target = w
	}
	s.room = e.outlineRoom()
	return s.room
}

func (e *Editor) rightEdgeOffset(gutter float32) float32 {
	if e.minimap.room > 0 {
		return e.minimap.room
	}
	return gutter
}

func (e *Editor) findBoxRight() float32 {
	s := &e.outlineState
	right := float32(16) + e.minimap.room
	if s.right && s.mode != outlineOff {
		right = max(right+s.room, outlineCollapsedWidth+outlineRailInset+e.rightEdgeOffset(uiscroll.Gutter)+16)
	}
	return right
}

// outlineRoom is the room the outline takes now. Only the reader pinning
// or unpinning it slides the page; a pane growing or shrinking past where
// the outline fits beside the page, or another document, settles at once,
// rather than squeezing the page while it moves.
func (e *Editor) outlineRoom() float32 {
	c := ui.Current()
	s := &e.outlineState
	now := c.Now()
	at := func() float32 {
		t := float32(now.Sub(s.slide.start)) / float32(outlineSlide)
		if t >= 1 {
			return s.slide.to
		}
		t = 1 - (1-t)*(1-t)*(1-t)
		return s.slide.from + (s.slide.to-s.slide.from)*t
	}
	if s.target != s.slide.to {
		if s.toggled && !c.Preferences().ReduceMotion {
			s.slide = outlineSlideState{from: at(), to: s.target, start: now}
		} else {
			s.slide = outlineSlideState{from: s.target, to: s.target}
		}
	}
	s.toggled = false
	room := at()
	if room != s.slide.to {
		e.updateAfter(0)
	}
	return room
}

// OutlineOpen reports whether the outline is currently pinned open.
func (e *Editor) OutlineOpen() bool {
	s := &e.outlineState
	return s.mode == outlineBeside && s.open || s.mode == outlineFloating && s.floating
}

// ToggleOutline pins or unpins the outline: beside a wide page it is the
// reader's lasting pinned choice, over a narrow page it pins the floating card
// until dismissed or unpinned.
func (e *Editor) ToggleOutline() {
	s := &e.outlineState
	switch s.mode {
	case outlineBeside:
		if s.set != nil {
			next := !s.open
			s.set(next)
			s.open = next
			s.toggled = true
			if !next {
				s.hovered = false
				s.suppressHover = true
			} else {
				s.suppressHover = false
			}
		}
	case outlineFloating:
		s.floating = !s.floating
		if !s.floating {
			s.hovered = false
			s.suppressHover = true
		} else {
			s.suppressHover = false
		}
	}
	e.invalidate()
}

// jumpTo scrolls the page to y, easing out.
func (e *Editor) jumpTo(id string, y float32) {
	e.scrollGlide.active = false
	if e.outlineState.scrollMax <= 1 {
		e.outlineState.shortActiveID = id
		e.outlineState.shortCaret = e.Caret
		e.outlineState.shortClickSeq = e.clickSeq
		e.invalidate()
		return
	}
	c := ui.Current()
	e.outlineState.shortActiveID = ""
	to := min(max(0, y-24), e.outlineState.scrollMax)
	if c.Preferences().ReduceMotion {
		e.Scroll.SetY(to)
		return
	}
	e.outlineState.jump = outlineJump{id: id, from: e.Scroll.Y(), to: to, last: e.Scroll.Y(), start: c.Now()}
	e.startScrollLoop()
}

// stepJump moves a jump on; scrolling by hand stops it.
func (e *Editor) stepJump() {
	c := ui.Current()
	j := &e.outlineState.jump
	if j.id == "" {
		return
	}
	if d := e.Scroll.Y() - j.last; d > 1 || d < -1 {
		j.id = ""
		return
	}
	if hi, ok := e.handleIDs[j.id]; ok {
		h := *e.indexedHandle(hi)
		j.to = min(max(0, h.top-24), e.outlineState.scrollMax)
	}
	t := float32(c.Now().Sub(j.start)) / float32(jumpDuration)
	if t >= 1 {
		e.Scroll.SetY(j.to)
		j.id = ""
		return
	}
	t = 1 - (1-t)*(1-t)*(1-t)
	j.last = j.from + (j.to-j.from)*t
	e.Scroll.SetY(j.last)
}

// outlineToolbar renders the compact header controls: collapse-all, expand-all,
// and pin/unpin toggle.
func (e *Editor) outlineToolbar(pinned bool, tree outlineTreeSnapshot) {
	s := &e.outlineState
	align := style.Start
	if s.right {
		align = style.End
	}
	ui.Row().Key("outline-toolbar").Style(style.Height(28), style.Gap(4), style.Align(style.Center), style.Justify(align), style.NoShrink(true)).Children(func() {
		renderPin := func() {
			pinLabel := i18n.T("固定目录")
			pinTip := i18n.T("固定目录")
			if pinned {
				pinLabel = i18n.T("收起目录")
				pinTip = i18n.T("取消固定，收起为线条大纲")
			}
			pinBtn := ui.ButtonBase().Key("outline-pin").
				Style(style.Width(26), style.Height(26), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
				FocusRingOffset(-1.5).Label(pinLabel).Tooltip(pinTip).KeepFocus()
			pinHover := hoverSignal(pinBtn)
			if pinned {
				pinBtn.Style(style.Background(style.Palette.Accent.Alpha(.12)))
			}
			pinBtn.Style(style.Hover(style.Background(style.Palette.Text.Alpha(.08))))
			pinBtn.Children(func() {
				ui.Icon(iconOutlinePin).Style(style.FontSize(14), style.TextColor(func() style.Color {
					if pinned || pinHover.Get() {
						return style.Palette.Accent
					}
					return style.Palette.Text.Alpha(.62)
				}))
			})
			pinBtn.OnClick(func() {
				e.ToggleOutline()
			})
		}

		renderFoldControls := func() {
			if !tree.hasCollapsible {
				return
			}
			canFoldAll := !tree.allCollapsed
			foldBtn := ui.ButtonBase().Key("outline-fold-all").
				Style(style.Width(26), style.Height(26), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).
				FocusRingOffset(-1.5).Disabled(!canFoldAll).Label(i18n.T("全部折叠子层级")).Tooltip(i18n.T("全部折叠子层级")).KeepFocus()
			if canFoldAll {
				foldBtn.Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.Text.Alpha(.07))))
			}
			foldHover := hoverSignal(foldBtn)
			foldBtn.Children(func() {
				ui.Icon(iconFoldVertical).Style(style.FontSize(14), style.TextColor(func() style.Color {
					if !canFoldAll {
						return style.Palette.Text.Alpha(.25)
					}
					if foldHover.Get() {
						return style.Palette.Text.Alpha(.90)
					}
					return style.Palette.Text.Alpha(.60)
				}))
			})
			foldBtn.OnClick(func() {
				e.collapseAllOutlineHeadings()
			})

			canExpandAll := tree.anyCollapsed
			expandBtn := ui.ButtonBase().Key("outline-expand-all").
				Style(style.Width(26), style.Height(26), style.Radius(6), style.Align(style.Center), style.Justify(style.Center)).
				FocusRingOffset(-1.5).Disabled(!canExpandAll).Label(i18n.T("全部展开子层级")).Tooltip(i18n.T("全部展开子层级")).KeepFocus()
			if canExpandAll {
				expandBtn.Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.Text.Alpha(.07))))
			}
			expandHover := hoverSignal(expandBtn)
			expandBtn.Children(func() {
				ui.Icon(iconUnfoldVertical).Style(style.FontSize(14), style.TextColor(func() style.Color {
					if !canExpandAll {
						return style.Palette.Text.Alpha(.25)
					}
					if expandHover.Get() {
						return style.Palette.Text.Alpha(.90)
					}
					return style.Palette.Text.Alpha(.60)
				}))
			})
			expandBtn.OnClick(func() {
				e.expandAllOutlineHeadings()
			})
		}

		if s.right {
			renderFoldControls()
			renderPin()
		} else {
			renderPin()
			renderFoldControls()
		}
	})
}

// outlineTickWidth returns the tick-line length for heading levels 1..6.
// Distinct lengths differentiate all six heading levels while keeping uniform
// 2px thickness; the active heading extends smoothly to the right by +10px.
func outlineTickWidth(level int, active bool) float32 {
	var base float32
	switch {
	case level <= 1:
		base = 34
	case level == 2:
		base = 28
	case level == 3:
		base = 23
	case level == 4:
		base = 18
	case level == 5:
		base = 13
	default:
		base = 9
	}
	if active {
		return base + outlineTickActiveExtend
	}
	return base
}

// spaceAccentColor returns the active Space's accent color (adjusted for dark
// paper legibility when needed), falling back to the document theme accent.
func (e *Editor) spaceAccentColor(dark bool) style.Color {
	if c := e.page.MenuAccent; c.A != 0 {
		if dark {
			return c.Mix(style.RGB(255, 255, 255), 0.24)
		}
		return c
	}
	return style.Palette.Accent
}

// outlineUseCompactTrigger reports whether the collapsed TOC should use the
// quiet top-corner 3-line trigger instead of the vertically-centered tick rail
// so it never overlaps left edit-mode buttons (+ / grip / H+n) in narrow,
// split-pane, wide-column, or full-width views. Computed against the full
// unpinned pane width so pinning beside the page never flips alignment mid-click.
func (e *Editor) outlineUseCompactTrigger() bool {
	if e.outlineState.mode == outlineFloating || e.laidPage.fullWidth {
		return true
	}
	fullW := e.width + e.outlineState.room
	if fullW <= 0 {
		if e.outlineState.right {
			return e.rightPadding < outlineCompactRightPadding
		}
		return e.padding < outlineCompactLeftPadding
	}
	col := e.column
	if col <= 0 {
		col = columnWidth(0)
	}
	centerPad := (fullW - col) / 2
	if e.outlineState.right {
		minRight := min(float32(46), max(24, fullW*0.12))
		return max(minRight, centerPad) < outlineCompactRightPadding
	}
	return max(float32(80), centerPad) < outlineCompactLeftPadding
}

// outlineView renders the unified minimalist line-style TOC and full-height
// outline panel. On wide margins it shows vertically-centered DPI-aligned tick
// lines; on narrow/split/tight margins it compacts into a top-corner 3-line
// trigger so left edit controls stay 100% unobstructed. Width changes during
// live divider drags update reactively without remounting or replaying Enter.
func (e *Editor) outlineView(_, paneWidth float32, layoutUpdate *ui.Signal[uint64], entries func()) {
	c := ui.Current()
	s := &e.outlineState
	if s.mode == outlineOff {
		s.resizing = false
		return
	}

	reduce := c.Preferences().ReduceMotion
	revealEase := ui.CubicBezier(0.16, 1, 0.3, 1)

	panelW := ui.NewMemo(func() float32 {
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		w := s.width
		if w <= 0 {
			w = outlineWidth
		}
		if s.mode == outlineFloating && paneWidth > 0 {
			w = min(w, max(float32(outlineMinWidth), paneWidth-32))
		}
		return w
	})
	pinned := ui.NewMemo(func() bool {
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		return e.OutlineOpen()
	})
	fadeW := ui.NewMemo(func() float32 {
		if s.mode == outlineBeside && pinned.Get() {
			return 0
		}
		return outlineFloatFadeWidth
	})
	boxW := func() float32 {
		return panelW.Get() + fadeW.Get()
	}
	compact := ui.NewMemo(func() bool {
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		return e.outlineUseCompactTrigger()
	})

	over := ui.NewSignal(s.hovered)
	shown := ui.NewMemo(func() bool {
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		return pinned.Get() || over.Get() || e.bookmarks.renaming != ""
	})

	var hoverGen uint64
	pointerIn := s.hovered
	ui.OnCleanup(func() {
		hoverGen++
		pointerIn = false
	})

	// Clear hover signal automatically when unpinned via button or shortcut.
	ui.Watch(pinned.Get, func(isPinned, wasPinned bool) {
		if wasPinned && !isPinned {
			hoverGen++
			pointerIn = false
			s.hovered = false
			over.Set(false)
		}
	})

	// PassThrough(true) leaves empty strips around the collapsed trigger
	// transparent to the editor, while tracking hover across both the trigger
	// and the full-height panel (which sets flagHovers via its own OnHover).
	nav := ui.Box().Key("outline-floating-toc").
		Style(style.Position(style.Absolute), style.Top(0), style.Width(boxW), style.Height(e.viewport)).
		PassThrough(true).
		Role(ui.RoleGroup).Label(i18n.T("文档大纲"))
	if s.right {
		nav.Style(style.Right(0))
	} else {
		nav.Style(style.Left(0))
	}
	nav.OnHover(func(in bool) {
		hoverGen++
		gen := hoverGen
		pointerIn = in
		if in {
			if s.suppressHover {
				return
			}
			if pinned.Peek() || over.Peek() {
				s.hovered = true
				over.Set(true)
				return
			}
			if reduce {
				s.hovered = true
				over.Set(true)
				return
			}
			c.After(outlineHoverOpenDelay, func() {
				if hoverGen == gen && pointerIn && !s.suppressHover {
					s.hovered = true
					over.Set(true)
				}
			})
			return
		}
		s.suppressHover = false
		if pinned.Peek() {
			s.hovered = false
			over.Set(false)
			return
		}
		if reduce {
			s.hovered = false
			over.Set(false)
			return
		}
		c.After(outlineHoverCloseDelay, func() {
			if hoverGen == gen && !pointerIn && !pinned.Peek() {
				s.hovered = false
				over.Set(false)
			}
		})
	})

	padRight, padLeft := float32(6), float32(14)
	originX := float32(0)
	closedShiftX := float32(-12)
	if s.right {
		padRight, padLeft = 10, 12
		originX = 1
		closedShiftX = 12
	}

	nav.Children(func() {
		// 1. Collapsed trigger: top-corner compact 3-line mini button on narrow /
		//    split / tight margins so left edit buttons (+ / grip / H+n) stay
		//    completely unobstructed; vertically-centered H1..H6 tick rail on
		//    wide margins.
		ui.DynamicOn(compact.Get, func(useCompact bool) {
			if useCompact {
				btn := ui.ButtonBase().Key("outline-ticks-compact").
					Style(
						style.Position(style.Absolute),
						style.Top(outlinePadY),
						style.Width(28),
						style.Height(28),
						style.Radius(6),
						style.Opacity(func() float32 {
							if shown.Get() {
								return 0
							}
							return 1
						}),
						style.Hover(style.Background(style.Palette.Text.Alpha(.07))),
						style.Cursor(style.CursorPointer),
					).
					PassThrough(func() bool { return shown.Get() }).
					FocusRingOffset(-1.5).Label(i18n.T("展开目录")).Tooltip(i18n.T("悬停查看大纲，点击固定")).KeepFocus()
				if s.right {
					btn.Style(style.Right(func() float32 {
						if layoutUpdate != nil {
							layoutUpdate.Get()
						}
						return 14 + e.rightEdgeOffset(uiscroll.Gutter)
					}))
				} else {
					btn.Style(style.Left(14))
				}
				if !reduce {
					btn.Style(ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
						Opacity:   true,
					}))
				}
				btnHover := hoverSignal(btn)
				btn.OnClick(func() {
					e.ToggleOutline()
				})
				btn.Draw(func(p *ui.Painter, r ui.Rect) {
					t := p.Theme()
					col := t.Text.Alpha(.48)
					if btnHover.Get() {
						col = e.spaceAccentColor(t.Dark)
					}
					// Draw 3 crisp DPI-aligned minimalist lines (16 / 12 / 8px)
					// echoing the wide-margin tick-line TOC aesthetic.
					widths := [3]float32{16, 12, 8}
					startY := float32(math.Round(float64(r.Y+(r.H-14)/2)/2) * 2)
					for i, w := range widths {
						y := startY + float32(i)*6
						x := r.X + 6
						if s.right {
							x = r.X + r.W - 6 - w
						}
						p.Fill(ui.Rect{X: x, Y: y, W: w, H: 2}, col, 1)
					}
				})
				return
			}

			railWrap := ui.Column().Key("outline-ticks-wrap").
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Bottom(0),
					style.Justify(style.Center),
				).PassThrough(true)
			if s.right {
				railWrap.Style(style.Right(func() float32 {
					if layoutUpdate != nil {
						layoutUpdate.Get()
					}
					return outlineRailInset + e.rightEdgeOffset(uiscroll.Gutter)
				}))
			} else {
				railWrap.Style(style.Left(outlineRailInset))
			}
			railWrap.Children(func() {
				const railPadY float32 = 14
				const railPadX float32 = 8
				maxTicksH := max(float32(120), e.viewport-outlinePadY*2)

				railHeight := func() float32 {
					if layoutUpdate != nil {
						layoutUpdate.Get()
					}
					n := len(e.outlineTree().visible)
					if n <= 0 {
						n = 1
					}
					maxTicks := max(1, int((maxTicksH-railPadY*2+outlineTickGap)/outlineTickPitch))
					shownCount := min(n, maxTicks)
					h := railPadY*2 + float32(shownCount)*outlineTickPitch - outlineTickGap
					return min(maxTicksH, max(float32(36), h))
				}

				rail := ui.ButtonBase().Key("outline-ticks").
					Style(
						style.Width(outlineCollapsedWidth),
						style.Height(railHeight),
						style.Opacity(func() float32 {
							if shown.Get() {
								return 0
							}
							return 1
						}),
						style.Cursor(style.CursorPointer),
					).
					PassThrough(func() bool { return shown.Get() }).
					FocusRingOffset(-1.5).Label(i18n.T("展开目录")).Tooltip(i18n.T("悬停查看大纲，点击固定")).KeepFocus()
				if !reduce {
					rail.Style(ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
						Opacity:   true,
					}))
				}
				rail.OnClick(func() {
					e.ToggleOutline()
				})
				// Repaint the tick rail smoothly whenever scroll or outline changes.
				ui.Effect(func() {
					e.Scroll.Y()
					if layoutUpdate != nil {
						layoutUpdate.Get()
					}
					rail.Repaint()
				})
				rail.Draw(func(p *ui.Painter, r ui.Rect) {
					tree := e.outlineTree()
					t := p.Theme()
					inactiveColor := t.Text.Alpha(.22)
					activeColor := e.spaceAccentColor(t.Dark)

					// Snap vertical origin to a 4-DIP boundary so every tick lands
					// on an exact integer physical pixel on 100%/125%/150%/175%/200% DPI.
					startY := float32(math.Round(float64(r.Y+railPadY)/4) * 4)
					if len(tree.visible) == 0 {
						w := float32(22)
						x := r.X + railPadX
						if s.right {
							x = r.X + r.W - railPadX - w
						}
						p.Fill(ui.Rect{X: x, Y: startY, W: w, H: outlineTickHeight}, inactiveColor, outlineTickHeight/2)
						return
					}

					rawAct := e.activeOutlineHeading()
					activeVis := 0
					if rawAct >= 0 && rawAct < len(tree.rawToVis) {
						activeVis = tree.rawToVis[rawAct]
					}
					maxTicks := max(1, int((r.H-railPadY*2+outlineTickGap)/outlineTickPitch))
					step := 1
					if len(tree.visible) > maxTicks {
						step = (len(tree.visible) + maxTicks - 1) / maxTicks
					}

					now := p.Now()
					dt := float32(0)
					if !s.tickAnimAt.IsZero() {
						elapsed := now.Sub(s.tickAnimAt)
						switch {
						case elapsed <= 0:
							dt = 0
						case elapsed > 100*time.Millisecond:
							// Coming out of idle: start smoothly with one 60Hz step
							// instead of lurching ~50% on frame 1.
							dt = 1.0 / 60.0
						case elapsed > 50*time.Millisecond:
							dt = 0.05
						default:
							dt = float32(elapsed.Seconds())
						}
					}
					s.tickAnimAt = now
					alpha := float32(1)
					if !reduce && !p.ReduceMotion() && dt > 0 {
						alpha = float32(1 - math.Exp(-float64(dt)/0.075))
					}
					if s.tickAnim == nil {
						s.tickAnim = make(map[string]*outlineTickAnim, len(tree.visible))
					} else if len(s.tickAnim) > len(tree.visible)*2+32 {
						keep := make(map[string]struct{}, len(tree.visible))
						for _, item := range tree.visible {
							keep[item.item.id] = struct{}{}
						}
						for id := range s.tickAnim {
							if _, ok := keep[id]; !ok {
								delete(s.tickAnim, id)
							}
						}
					}

					needMore := false
					rowIdx := 0
					for vi := 0; vi < len(tree.visible); vi += step {
						v := tree.visible[vi]
						lvl := max(1, min(6, v.item.level))
						isAct := activeVis >= vi && activeVis < vi+step
						targetW := outlineTickWidth(lvl, isAct)
						targetAct := float32(0)
						if isAct {
							targetAct = 1
						}

						st := s.tickAnim[v.item.id]
						if st == nil {
							st = &outlineTickAnim{width: targetW, active: targetAct}
							s.tickAnim[v.item.id] = st
						} else if reduce || p.ReduceMotion() {
							st.width = targetW
							st.active = targetAct
						} else {
							if abs32(st.width-targetW) > 0.08 {
								st.width += (targetW - st.width) * alpha
								needMore = true
							} else {
								st.width = targetW
							}
							if abs32(st.active-targetAct) > 0.008 {
								st.active += (targetAct - st.active) * alpha
								needMore = true
							} else {
								st.active = targetAct
							}
						}

						y := startY + float32(rowIdx)*outlineTickPitch
						x := r.X + railPadX
						if s.right {
							x = r.X + r.W - railPadX - st.width
						}
						col := inactiveColor
						if st.active >= 0.999 {
							col = activeColor
						} else if st.active > 0.001 {
							col = inactiveColor.Mix(activeColor, st.active)
						}
						p.Fill(ui.Rect{X: x, Y: y, W: st.width, H: outlineTickHeight}, col, outlineTickHeight/2)
						rowIdx++
					}
					if needMore {
						p.AnimationFrame()
					}
				})
			})
		})

		// 2. Borderless full-height outline panel. Mounted once when shown
		//    (hovered or pinned) and NEVER unmounted when toggling Pin or
		//    dragging the resize divider, so pinning and resizing are 100%
		//    flicker-free. When floating over the page, the 24px feathered edge
		//    lives inside panel's own box; when pinned beside the page, fadeW
		//    collapses to 0 so nothing overhangs the document margin.
		ui.Show(shown, func() {
			availH := max(float32(120), e.viewport-outlinePadY*2)
			maxScrollH := max(float32(60), availH-36)
			panel := ui.Column().Key("outline-float-panel").
				Style(
					style.Position(style.Absolute),
					style.Top(0),
					style.Width(boxW),
					style.Height(e.viewport),
					style.PaddingTop(outlinePadY),
					style.PaddingBottom(outlinePadY),
					style.Justify(func() style.Alignment {
						if compact.Get() {
							return style.Start
						}
						return style.Center
					}),
					style.Origin(originX, 0.5),
				).KeepFocus()
			if s.right {
				panel.Style(
					style.Right(0),
					style.PaddingRight(padRight),
					style.PaddingLeft(func() float32 { return padLeft + fadeW.Get() }),
				)
			} else {
				panel.Style(
					style.Left(0),
					style.PaddingLeft(padLeft),
					style.PaddingRight(func() float32 { return padRight + fadeW.Get() }),
				)
			}
			if !reduce {
				panel.Style(
					style.Enter(style.Opacity(0), style.X(closedShiftX), style.ScaleX(0.94)),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{Duration: outlineFloatDuration, Ease: revealEase},
						Pose:      true,
						Opacity:   true,
					}),
				)
			}
			// Keep the transparent feathered tail click-through while holding
			// rock-solid hover over every pixel of the actual panelW area.
			panel.HitTest(func(x, y float32, r ui.Rect) bool {
				fw := fadeW.Peek()
				pw := panelW.Peek()
				if s.right {
					return x >= r.X+fw && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
				}
				return x >= r.X && x <= r.X+pw && y >= r.Y && y <= r.Y+r.H
			})
			// Registering OnHover sets flagHovers on the entire panel box so
			// empty padding, toolbar gaps, and disabled icons never fall
			// through to the editor underneath and collapse the outline.
			panel.OnHover(func(bool) {})
			panel.OnPressOutside(func() {
				if s.mode == outlineFloating && s.floating {
					s.floating = false
					s.hovered = false
					over.Set(false)
					e.invalidate()
				}
			})
			panel.Draw(func(p *ui.Painter, r ui.Rect) {
				bg := p.Theme().Background
				fw := fadeW.Get()
				if fw <= 0 {
					p.Fill(r, bg, 0)
					return
				}
				if s.right {
					p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, ui.LinearGradient{From: bg, To: bg.Alpha(0), Angle: 270}, 0)
					p.Fill(ui.Rect{X: r.X + fw, Y: r.Y, W: r.W - fw, H: r.H}, bg, 0)
				} else {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W - fw, H: r.H}, bg, 0)
					p.FillGradient(ui.Rect{X: r.X + r.W - fw, Y: r.Y, W: fw, H: r.H}, ui.LinearGradient{From: bg, To: bg.Alpha(0), Angle: 90}, 0)
				}
			})
			panel.Children(func() {
				ui.Column().Key("outline-content-cluster").
					Style(style.MaxHeight(availH), style.MinHeight(0), style.Gap(8)).
					Children(func() {
						ui.DynamicOn(func() [3]uint64 {
							if layoutUpdate != nil {
								layoutUpdate.Get()
							}
							pFlag := uint64(0)
							if pinned.Get() {
								pFlag = 1
							}
							return [3]uint64{s.version, s.collapseRev, pFlag}
						}, func(st [3]uint64) {
							e.outlineToolbar(st[2] == 1, e.outlineTree())
						})
						var scroll ui.Element
						ui.Column().Key("outline-float-scroll-wrap").Style(style.MaxHeight(maxScrollH), style.MinHeight(0), style.Shrink(1)).Children(func() {
							scroll = ui.ScrollView().Key("outline-scroll").Style(style.MaxHeight(maxScrollH), style.MinHeight(0), style.Padding(2, uiscroll.Gutter, 2, 0))
							uiscroll.Attach(scroll, uiscroll.Options{Vertical: true, Track: s.list.Track()})
						})
						scroll.Children(entries)
					})
			})
		})
	})
}

func (e *Editor) outlineResizeHandle(paneWidth, panelWidth func() float32) {
	s := &e.outlineState

	div := ui.Box().Key("outline-resize").Style(style.Position(style.Absolute), style.Top(0), style.Width(7), style.Height(e.viewport), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorResizeEW)).Focusable().Role(ui.RoleSplitter).
		Label(i18n.T("调整目录宽度")).Tooltip(i18n.T("拖动调整宽度；双击恢复默认"))

	offset := func() float32 { return max(0, panelWidth()-7) }
	if s.right {
		div.Style(style.Right(offset))
	} else {
		div.Style(style.Left(offset))
	}
	limit := func() float32 {
		w := paneWidth()
		if w <= 0 {
			return outlineMaxWidth
		}
		return min(outlineMaxWidth, max(float32(outlineMinWidth), float32(math.Floor(float64(w-outlineMinPage)))))
	}
	clamp := func(w float32) float32 {
		return min(limit(), max(float32(outlineMinWidth), float32(math.Round(float64(w)))))
	}
	var at float32
	div.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 && ev.Kind != ui.PointerCancel {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Clicks == 2 {
				s.resizing = false
				s.width = min(limit(), float32(outlineWidth))
				s.setWidth(outlineWidth)
				e.invalidate()
				return
			}
			s.resizing = true
			s.dragOrigin = s.width
			s.dragWidth = s.width
			at = ev.Window.X
		case ui.PointerMove:
			if s.resizing {
				delta := ev.Window.X - at
				if s.right {
					delta = -delta
				}
				s.dragWidth = clamp(s.dragOrigin + delta)
				e.updateAfter(0)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if s.resizing {
				s.resizing = false
				if ev.Kind == ui.PointerRelease {
					s.width = s.dragWidth
					s.setWidth(s.width)
				}
				e.invalidate()
			}
		}
	})
	step := func(delta float32) {
		if s.right {
			delta = -delta
		}
		next := clamp(s.width + delta)
		if next != s.width {
			s.width = next
			s.setWidth(next)
			e.updateAfter(0)
		}
	}
	div.OnShortcut(0, ui.KeyLeft, func() {
		step(-12)
	})
	div.OnShortcut(0, ui.KeyRight, func() {
		step(12)
	})
	div.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !(p.Hovered() || p.Pressed() || s.resizing || div.Focused()) {
			return
		}
		p.Fill(ui.Rect{X: r.X + (r.W-1)/2, Y: r.Y, W: 1, H: r.H}, style.Palette.Accent.Alpha(.45), 0)
		p.Fill(ui.Rect{X: r.X + (r.W-3)/2, Y: r.Y + (r.H-28)/2, W: 3, H: 28}, style.Palette.Accent.Alpha(.72), 1.5)
	})
}

// MyGo may retain a transition or drag source after its row unmounts.
// Its identity must stay stable without keeping a closed editor alive.
type outlinePillMatch struct{ ed weak.Pointer[Editor] }
type outlineBarMatch struct{ ed weak.Pointer[Editor] }

func (e *Editor) activeOutlineHeading() int {
	if len(e.outline) == 0 {
		return 0
	}
	if e.outlineState.jump.id != "" {
		// A jump marks where it goes at once, not each heading it passes.
		for i, item := range e.outline {
			if item.id == e.outlineState.jump.id {
				return i
			}
		}
	}
	scrollMax := e.outlineState.scrollMax
	// Short unscrollable documents: keep an outline-clicked heading active until
	// the caret moves, otherwise follow the caret's owning section.
	if scrollMax <= 1 {
		s := &e.outlineState
		if s.shortActiveID != "" {
			if e.Caret == s.shortCaret && e.clickSeq == s.shortClickSeq {
				for i, item := range e.outline {
					if item.id == s.shortActiveID {
						return i
					}
				}
			}
			s.shortActiveID = ""
		}
		if idx, ok := e.caretOutlineHeading(); ok {
			return idx
		}
		return 0
	}
	scrollY := e.Scroll.Y()
	const topAnchor float32 = 96
	probeY := scrollY + topAnchor
	// Near the bottom of a scrollable document, smoothly sweep the reading
	// probe downward across the final viewport so the trailing short headings
	// light up sequentially and scrolling all the way down reaches the last one.
	tailZone := min(scrollMax, max(float32(180), e.viewport*0.65))
	if tailZone > 0 && scrollY > scrollMax-tailZone {
		p := (scrollY - (scrollMax - tailZone)) / tailZone
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		lastY := e.indexedOutline(len(e.outline) - 1).y
		targetBottomY := max(scrollMax+topAnchor, lastY+4)
		probeY = scrollY + topAnchor + (targetBottomY-(scrollMax+topAnchor))*(p*p)
	}
	return max(0, sort.Search(len(e.outline), func(i int) bool { return e.indexedOutline(i).y > probeY })-1)
}

func (e *Editor) caretOutlineHeading() (int, bool) {
	if e.Doc == nil || len(e.outline) == 0 || e.Caret <= 0 {
		return 0, false
	}
	owner := e.Engine.LeafAt(e.Caret).Owner
	if owner == "" {
		return 0, false
	}
	lastHeadingID := ""
	found := false
	for _, b := range e.Doc.Blocks {
		if b.Kind == "heading" && b.VisibleText() != "" {
			lastHeadingID = b.ID
		}
		if b.ID == owner {
			found = true
			break
		}
	}
	if !found || lastHeadingID == "" {
		return 0, false
	}
	for i, item := range e.outline {
		if item.id == lastHeadingID {
			return i, true
		}
	}
	return 0, false
}

// outlineRows builds the visible collapsible heading rows followed by the
// bookmarks and related cards sections.
func (e *Editor) outlineRows(layoutUpdate *ui.Signal[uint64]) {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	m := e.outlineMetrics()
	title := ""
	if e.Doc.HasPageTitle() {
		title = e.Doc.Blocks[0].ID
	}
	owner := weak.Make(e)
	tree := e.outlineTree()
	visible := tree.visible
	top := tree.topLevel

	highlight := func() {
		slidingPill(outlinePillMatch{owner}, style.Palette.Accent.Alpha(0.08), m.radius)
		ui.Box().Key("active-bar").Style(style.Position(style.Absolute), style.Left(1), style.Top(m.barInset), style.Bottom(m.barInset), style.Width(2.5), style.Radius(1.5), style.Background(style.Palette.Accent), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Size: true, Colors: true, Shadow: true, Match: outlineBarMatch{owner}})).PassThrough(true)
	}
	active := ui.NewMemo(func() int {
		if layoutUpdate != nil {
			layoutUpdate.Get()
		}
		raw := e.activeOutlineHeading()
		if raw >= 0 && raw < len(tree.rawToVis) {
			return tree.rawToVis[raw]
		}
		return 0
	})

	s := &e.outlineState
	rowRange := func() [2]int {
		from, to := 0, len(visible)
		if len(visible) > outlineAll {
			y := max(0, min(s.list.Y(), s.list.MaxY()))
			from = min(len(visible), max(0, int(y/m.row)-outlineSpare))
			to = min(len(visible), from+int(e.viewport/m.row)+2*outlineSpare)
		}
		return [2]int{from, to}
	}

	dragAt := -1
	if s.dragging != "" {
		for vi, v := range visible {
			if v.item.id == s.dragging {
				dragAt = vi
				break
			}
		}
	}
	ui.DynamicOn(rowRange, func(span [2]int) {
		from, to := span[0], span[1]
		cursor := 0
		rows := func(a, z int) {
			if a >= z {
				return
			}
			if a > cursor {
				ui.Box().Key("outline-gap:" + strconv.Itoa(cursor)).Style(style.Height(float32(a-cursor) * m.row))
			}
			for vi := a; vi < z; vi++ {
				v := visible[vi]
				item := *e.indexedOutline(v.rawIndex)
				visIdx := vi
				rawIdx := v.rawIndex
				label := e.outlineHeadingLabel(item)
				leftPad := float32(4) + float32(min(max(0, item.level-top), 4))*m.indent

				row := ui.Row().Key("outline:"+item.id).
					Style(style.Height(m.row), style.Radius(m.radius), style.Padding(0, 6, 0, leftPad), style.Gap(2), style.Align(style.Center)).
					Style(style.Hover(style.Background(style.Palette.Text.Alpha(.05))))
				if item.id != title {
					id := item.id
					row.Drag(outlineDrag{id}).OnDragging(func(in bool) {
						ed := owner.Value()
						if ed == nil {
							return
						}
						if in {
							ed.outlineState.dragging = id
							row.Style(style.Opacity(.4))
						} else {
							ed.outlineState.dragging = ""
							row.Style(style.Opacity(1))
						}
					})
				}
				over := false
				row.OnDragOver(func(d outlineDrag, in bool) { over = in && d.id != item.id && item.id != title; row.Repaint() })
				row.OnDrop(func(d outlineDrag, _ ui.Point) {
					if d.id != item.id && item.id != title {
						e.Engine.MoveSection(d.id, item.id)
						e.sync()
						e.invalidate()
					}
				})
				row.Draw(func(p *ui.Painter, r ui.Rect) {
					if over {
						p.Fill(ui.Rect{X: r.X, Y: r.Y - 1, W: r.W, H: 2}, style.Palette.Accent, 1)
					}
				})
				row.Children(func() {
					ui.Show(func() bool { return active.Get() == visIdx }, highlight)
					// Leading fold/unfold chevron slot (16px fixed so sibling titles stay aligned).
					if v.hasChildren {
						id := item.id
						folded := v.folded
						foldTip := i18n.T("折叠子层级")
						foldGlyph := iconChevron
						if folded {
							foldTip = i18n.T("展开子层级")
							foldGlyph = iconChevronRight
						}
						chevron := ui.ButtonBase().Key("outline-fold:"+id).
							Style(style.Width(16), style.Height(16), style.Radius(4), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
							Style(style.Hover(style.Background(style.Palette.Text.Alpha(.08)))).
							FocusRingOffset(-1.5).Label(foldTip + " " + label).Tooltip(foldTip).KeepFocus()
						chHover := hoverSignal(chevron)
						chevron.Children(func() {
							ui.Icon(foldGlyph).Style(style.FontSize(12), style.TextColor(func() style.Color {
								if chHover.Get() {
									return style.Palette.Text.Alpha(.88)
								}
								return style.Palette.Text.Alpha(.48)
							}))
						})
						chevron.OnClick(func() {
							e.toggleOutlineHeadingFold(id)
						})
					} else {
						ui.Box().Key("outline-fold-sp:"+item.id).Style(style.Width(16), style.Height(16), style.NoShrink(true))
					}

					// Main clickable heading jump button.
					jumpBtn := ui.ButtonBase().Key("outline-jump:"+item.id).
						Style(style.Grow(1), style.MinWidth(0), style.Height(m.row), style.Radius(m.radius), style.Justify(style.Start), style.Align(style.Center), style.Cursor(style.CursorPointer)).
						FocusRingOffset(-1.5).Label(i18n.T("跳到 ") + label).Tooltip(label).KeepFocus()
					jumpBtn.Children(func() {
						if !strings.ContainsRune(item.text, '$') {
							ui.Text(label).Style(
								style.FontSize(m.fontSize),
								style.FontWeight(func() style.Weight {
									if active.Get() == visIdx {
										return style.Weight(e.page.HeadingFontWeight())
									}
									return 400
								}),
								style.TextColor(func() style.Color {
									if active.Get() == visIdx {
										return style.Palette.Accent
									}
									return style.Palette.Text.Alpha(.72)
								}),
								style.SingleLine(true),
								style.MinWidth(0),
								style.Shrink(1),
							)
							return
						}
						ui.DynamicOn(func() bool { return active.Get() == visIdx }, func(on bool) {
							color, weight := style.Palette.Text.Alpha(.72), 400
							if on {
								color, weight = style.Palette.Accent, e.page.HeadingFontWeight()
							}
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Start), style.Align(style.Center)).Children(func() {
								if om := e.outlineMathRow(item, weight); om != nil {
									ui.Box().Key("outline-math:"+item.id).Style(style.Height(m.row), style.MinWidth(0), style.Shrink(1), style.Grow(1)).
										Draw(func(p *ui.Painter, r ui.Rect) { e.paintOutlineMath(p, r, om, color, weight, t) })
								} else {
									ui.Text(label).Style(style.FontSize(m.fontSize), style.FontWeight(style.Weight(weight)), style.TextColor(color), style.SingleLine(true), style.MinWidth(0), style.Shrink(1))
								}
							})
						})
					})
					jumpBtn.OnClick(func() {
						y := item.y
						if rawIdx < len(e.outline) && e.outline[rawIdx].id == item.id {
							y = e.indexedOutline(rawIdx).y
						}
						e.jumpTo(item.id, y)
					})
				})
			}
			cursor = z
		}
		if dragAt >= 0 && dragAt < from {
			rows(dragAt, dragAt+1)
		}
		rows(from, to)
		if dragAt >= to {
			rows(dragAt, dragAt+1)
		}
		if cursor < len(visible) {
			ui.Box().Key("outline-gap:" + strconv.Itoa(cursor)).Style(style.Height(float32(len(visible)-cursor) * m.row))
		}
		// Below the last heading: the end of the document.
		end := ui.Box().Key("outline-end").Style(style.Height(12))
		over := false
		end.OnDragOver(func(_ outlineDrag, in bool) { over = in; end.Repaint() })
		end.OnDrop(func(d outlineDrag, _ ui.Point) { e.Engine.MoveSection(d.id, ""); e.sync(); e.invalidate() })
		end.Draw(func(p *ui.Painter, r ui.Rect) {
			if over {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: 2}, style.Palette.Accent, 1)
			}
		})
		e.bookmarkSection()
		e.relatedCardsSection()
	})
}

func (e *Editor) outlineMathRow(item outlineItem, weight int) *outlineMathLayout {
	if !strings.ContainsRune(item.text, '$') {
		return nil
	}
	m := e.outlineMetrics()
	leaf, hasLeaf := e.Engine.LeafByID(item.id)
	rawText := item.text
	if hasLeaf {
		rawText = leaf.Block.Text()
	}
	var all []inlineToken
	if hasLeaf {
		all = inlineTokensInBlock(leaf.Block, rawText)
	} else {
		all = inlineTokens(rawText)
	}
	if len(all) == 0 {
		return nil
	}
	var tokens []inlineToken
	var mask uint64
	cand := 0
	for _, tok := range all {
		if tok.note != "" {
			continue
		}
		allowed := true
		if hasLeaf {
			allowed = tokenAllowed(leaf.Block, document.Len(rawText[:tok.start]), document.Len(rawText[:tok.end]))
		}
		if allowed {
			tokens = append(tokens, tok)
			if cand < 64 {
				mask |= 1 << cand
			}
		}
		cand++
	}
	if len(tokens) == 0 {
		return nil
	}
	useCache := cand <= 64
	key := outlineMathKey{text: e.outlineHeadingLabel(item), weight: weight, mask: mask, row: m.row, fontSize: m.fontSize}
	if useCache {
		if cached, ok := e.outlineState.mathCache[key]; ok {
			return cached
		}
	}

	segmentText := func(a, z int) string {
		if hasLeaf && strings.Contains(rawText[a:z], document.InlineImagePlaceholder) {
			return document.RunsVisibleText(document.SliceRuns(leaf.Block.Runs, document.Len(rawText[:a]), document.Len(rawText[:z])))
		}
		return rawText[a:z]
	}

	font := textlayout.Font{Family: "system-ui", Size: m.fontSize, Weight: weight}
	mathFontSize := m.fontSize * 1.05
	maxMathH := m.row - 4

	var spans []ui.Span
	var objs []outlineMathObj
	pos, visIdx := 0, 0
	if number := e.layoutInputs.headingNumbers[item.id]; number != "" {
		prefix := number + " "
		spans = append(spans, ui.Span{Text: prefix})
		visIdx = len(prefix)
	}
	for _, tok := range tokens {
		box, err := tex.LayoutInline(tok.source, mathFontSize, e.mathMeasurer())
		if err != nil {
			continue
		}
		if tok.start > pos {
			seg := segmentText(pos, tok.start)
			spans = append(spans, ui.Span{Text: seg})
			visIdx += document.Len(seg)
		}
		scale := float32(1)
		if h := box.Ascent + box.Descent; h > maxMathH && h > 0 {
			scale = maxMathH / h
		}
		spans = append(spans, ui.Span{
			Text:          "\ufffc",
			ObjectWidth:   box.W*scale + 3,
			ObjectHeight:  box.Ascent * scale,
			ObjectDescent: box.Descent * scale,
		})
		objs = append(objs, outlineMathObj{index: visIdx, box: box, scale: scale})
		visIdx++
		pos = tok.end
	}
	var out *outlineMathLayout
	if len(objs) > 0 {
		if pos < len(rawText) {
			spans = append(spans, ui.Span{Text: segmentText(pos, len(rawText))})
		}

		tl := textlayout.ShapeRichText(spans, font.Style(), 0)
		for _, ro := range tl.Objects() {
			for i := range objs {
				if ro.Index == objs[i].index {
					objs[i].rect = ro.Rect
					break
				}
			}
		}
		out = &outlineMathLayout{layout: tl, objects: objs}
	}
	if useCache {
		if e.outlineState.mathCache == nil {
			e.outlineState.mathCache = map[outlineMathKey]*outlineMathLayout{}
		} else if len(e.outlineState.mathCache) >= 256 {
			clear(e.outlineState.mathCache)
		}
		e.outlineState.mathCache[key] = out
	}
	return out
}

func (e *Editor) paintOutlineMath(p *ui.Painter, r ui.Rect, om *outlineMathLayout, color style.Color, weight int, theme *ui.Theme) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	m := e.outlineMetrics()
	tw, th := om.layout.Size()
	y := r.Y + (r.H-th)/2
	clip := r

	var ellipsis *textlayout.TextLayout
	if tw > r.W {
		ellipsis = textlayout.ShapeText("…", style.Of(style.Font("system-ui"), style.FontSize(m.fontSize), style.FontWeight(weight)), 0)
		ew, _ := ellipsis.Size()
		clip.W = max(0, r.W-ew-2)
	}
	p.Clip(clip, 0, func() {
		om.layout.Draw(p, r.X, y, color)
		ft := *theme
		ft.Text = color
		for _, o := range om.objects {
			e.paintFormulaScaled(p, o.box, r.X+o.rect.X+1.5, y+o.rect.Y+o.box.Ascent*o.scale, o.scale, &ft)
		}
	})
	if ellipsis != nil {
		ew, eh := ellipsis.Size()
		p.Clip(r, 0, func() {
			ellipsis.Draw(p, r.X+r.W-ew, r.Y+(r.H-eh)/2, color)
		})
	}
}
