package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/dashboard"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

type dashboardFilter int

const (
	dashTodoOpen dashboardFilter = iota
	dashTodoDone
	dashTodoAll
)

const (
	dashboardRecentLimit = 6
	dashboardTaskLimit   = 8
	dashboardNoteSaveLag = 400 * time.Millisecond
)

// dashboardWidgetsCustomizable controls whether users can open the Widget
// Gallery, reorder widgets, or toggle individual widget visibility/span.
// While false, Space Dashboard keeps the underlying composable widget
// architecture intact and displays the curated high-frequency trio
// (Pinned, Recent Files, Tasks) with a distraction-free header.
var dashboardWidgetsCustomizable = false

// dashDocDrag is a recent document or pinned card dragged inside the Space
// Dashboard to pin or reorder it in the Pinned widget.
type dashDocDrag struct {
	space string
	rel   string
	title string
}

// dashWidgetDrag is a widget card dragged by its header to reorder the grid.
type dashWidgetDrag struct {
	space string
	id    string
	title string
}

// dashboardState caches scanned task/word summaries and interactive UI state
// for the active space's optional Widget-based Space Dashboard.
type dashboardState struct {
	spaceID       string
	gen           uint64
	scannedGen    uint64
	diskTasks     []dashboard.Task
	cache         map[string]map[string]dashboard.CacheEntry
	busy          bool
	again         bool
	filter        dashboardFilter
	showAllRecent bool
	showAllTasks  bool
	galleryOpen   bool
	galleryScroll ui.ScrollState
	query         string
	scroll        ui.ScrollState
	dragged       *dashDocDrag
	dragging      *dashDocDrag
	wDragged      *dashWidgetDrag
	wDragging     *dashWidgetDrag
	noteDrafts    map[string]string
	noteDirtyAt   time.Time
}

// dashboardCtx bundles the pre-aggregated per-frame data shared across every
// widget on the active Space Dashboard so no widget repeats scanning work.
type dashboardCtx struct {
	sp        *space.Space
	dl        dashboardLook
	now       time.Time
	pins      []dashboard.PinnedEntry
	recent    []*vault.Node
	tasks     []dashboard.Task
	openTasks int
	doneTasks int
	stats     dashboard.Stats
	activity  dashboard.ActivitySummary
}

// showingDashboard reports whether the main card currently displays the active
// space's optional Space Dashboard.
func (a *App) showingDashboard() bool {
	sp := a.state.ActiveSpace()
	return sp != nil && sp.Dashboard && a.doc == nil && a.split == nil && !(a.spaceForm.open && a.spaceForm.id == "")
}

// toggleSpaceDashboard enables or disables the optional Space Dashboard for sp.
// Enabling it on the active space opens the dashboard immediately.
func (a *App) toggleSpaceDashboard(sp *space.Space) {
	if sp == nil {
		return
	}
	sp.Dashboard = !sp.Dashboard
	a.saveState()
	if sp == a.state.ActiveSpace() {
		if sp.Dashboard {
			a.openDashboard()
		} else {
			a.dashboard.galleryOpen = false
			a.invalidateDashboard(sp.ID)
		}
	}
}

// openDashboard enables (if needed) and navigates to the active space's
// optional overview dashboard, recording the visit in navigation history.
func (a *App) openDashboard() {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return
	}
	if !sp.Dashboard {
		sp.Dashboard = true
		a.saveState()
	}
	a.showDashboard(true)
}

// showDashboard switches the active card to the active space's Space Dashboard.
func (a *App) showDashboard(recordHistory bool) bool {
	sp := a.state.ActiveSpace()
	if sp == nil || !sp.Dashboard {
		return false
	}
	if a.autosaveEnabled() {
		if !a.flush() {
			return false
		}
	} else {
		if !a.confirmLeaveDocs(a.leavingCurrentDoc(), func() { a.showDashboard(recordHistory) }) {
			return false
		}
	}
	if a.focus {
		a.focus = false
	}
	if a.split != nil {
		a.suspendSplit()
		a.session(sp.ID).splitShown = false
	}
	prev := a.doc
	a.syncOpen()
	a.doc = nil
	var prevSessionDoc *document
	if s := a.sessions[sp.ID]; s != nil && s.doc != nil {
		prevSessionDoc = s.doc
		s.doc = nil
	}
	a.retireClosedDocuments(prev, prevSessionDoc)
	if sp.LastOpen != "" {
		sp.LastOpen = ""
		a.saveState()
	}
	a.clearPicks("")
	if recordHistory {
		p := place{sp.ID, ""}
		if !(a.at < len(a.history) && a.history[a.at] == p) {
			if len(a.history) > 0 {
				a.history = a.history[:a.at+1]
			}
			a.history = append(a.history, p)
			a.at = len(a.history) - 1
		}
	}
	a.invalidateDashboard(sp.ID)
	return true
}

// dashboardWidgetRow is one horizontal row of the Bento grid: either a single
// full-width widget (span 2) or 1–2 half-width widgets (span 1).
type dashboardWidgetRow struct {
	full    bool
	widgets []space.DashboardWidget
}

// packDashboardRows packs ordered widgets into a 1-column or 2-column Bento grid.
func packDashboardRows(widgets []space.DashboardWidget, cols int) []dashboardWidgetRow {
	if cols <= 1 {
		rows := make([]dashboardWidgetRow, 0, len(widgets))
		for _, w := range widgets {
			rows = append(rows, dashboardWidgetRow{full: true, widgets: []space.DashboardWidget{w}})
		}
		return rows
	}
	var rows []dashboardWidgetRow
	var pending []space.DashboardWidget
	flush := func() {
		if len(pending) > 0 {
			rows = append(rows, dashboardWidgetRow{full: false, widgets: pending})
			pending = nil
		}
	}
	for _, w := range widgets {
		if w.EffectiveSpan() >= 2 {
			flush()
			rows = append(rows, dashboardWidgetRow{full: true, widgets: []space.DashboardWidget{w}})
			continue
		}
		pending = append(pending, w)
		if len(pending) == 2 {
			flush()
		}
	}
	flush()
	return rows
}

// dashboardView renders the active space's optional composable widget dashboard.
func (a *App) dashboardView(c *ui.Context, cardWidth float32) {
	sp := a.state.ActiveSpace()
	if sp == nil || a.treeErr != nil {
		a.emptyState(c)
		return
	}
	a.dashboard.dragged, a.dashboard.dragging = a.dashboard.dragging, nil
	a.dashboard.wDragged, a.dashboard.wDragging = a.dashboard.wDragging, nil
	if !a.dashboard.noteDirtyAt.IsZero() {
		if rem := dashboardNoteSaveLag - c.Now().Sub(a.dashboard.noteDirtyAt); rem > 0 {
			c.After(rem)
		} else {
			a.dashboard.noteDirtyAt = time.Time{}
			a.saveState()
		}
	}
	a.ensureDashboardData(sp)

	now := c.Now()
	pins := dashboard.PinnedEntries(sp, a.tree)
	recent := dashboard.RecentDocs(a.docs, sp.RecentOpened, 0)
	tasks, liveWords := a.dashboardLiveData(sp)
	openCount, doneCount := dashboard.CountTasks(tasks)
	stats := dashboard.ComputeStats(a.tree, a.docs, pins, tasks, a.dashboard.cache[sp.ID], liveWords, now)
	activity := dashboard.ComputeActivity(a.docs, sp.RecentOpened, stats, now, 52)

	dc := &dashboardCtx{
		sp:        sp,
		dl:        dashboardColors(a.paperDark, a.look),
		now:       now,
		pins:      pins,
		recent:    recent,
		tasks:     tasks,
		openTasks: openCount,
		doneTasks: doneCount,
		stats:     stats,
		activity:  activity,
	}

	padX := float32(36)
	if cardWidth < 600 {
		padX = 20
	}
	maxW := min(float32(960), max(280, cardWidth-2*padX))
	cols := 2
	if maxW < 780 {
		cols = 1
	}
	const gridGap = float32(16)

	var widgets []space.DashboardWidget
	if dashboardWidgetsCustomizable {
		widgets = slices.Clone(a.state.Widgets())
	} else {
		widgets = space.DefaultDashboardWidgets()
	}
	draggingDoc := a.dashboard.dragged != nil && a.dashboard.dragged.space == sp.ID
	if !dashboardWidgetsCustomizable && len(dc.pins) == 0 && !draggingDoc {
		widgets = slices.DeleteFunc(widgets, func(w space.DashboardWidget) bool {
			return w.Kind == space.WidgetPinned
		})
	}
	rows := packDashboardRows(widgets, cols)

	scroll := ui.Scroll(c.Key("dashboard-scroll:" + sp.ID)).Grow(1).MinHeight(0).Background(dc.dl.canvasBg).TrackScroll(&a.dashboard.scroll)
	scroll.Children(func() {
		ui.Column(c.Key("dashboard-wrap")).AlignItems(ui.Center).Padding(24, padX, 44, padX).Children(func() {
			ui.Column(c.Key("dashboard-body")).Width(maxW).Gap(16).Children(func() {
				a.dashboardHero(c, dc, maxW)
				a.dashboardFocusBar(c, dc, maxW)
				if len(widgets) == 0 {
					a.dashboardEmptyCanvas(c, dc)
					return
				}
				for _, row := range rows {
					if row.full || cols == 1 {
						w := row.widgets[0]
						a.dashboardWidgetCard(c, dc, w, widgets, maxW, false)
						continue
					}
					// Let a lone half-width widget expand across the row so there is no
					// unbalanced empty bottom-right gap.
					if len(row.widgets) == 1 {
						a.dashboardWidgetCard(c, dc, row.widgets[0], widgets, maxW, false)
						continue
					}
					w0Grow, w1Grow := float32(1), float32(1)
					if len(row.widgets) == 2 {
						k0, k1 := row.widgets[0].Kind, row.widgets[1].Kind
						if k0 == space.WidgetRecent && k1 == space.WidgetTasks {
							w0Grow, w1Grow = 9, 11
						} else if k0 == space.WidgetTasks && k1 == space.WidgetRecent {
							w0Grow, w1Grow = 11, 9
						}
					}
					totalGrow := w0Grow + w1Grow
					avail := max(0, maxW-gridGap)
					ui.Row(c.Key("dash-wrow:" + row.widgets[0].ID)).Gap(gridGap).AlignItems(ui.Stretch).Children(func() {
						for i, w := range row.widgets {
							g := w0Grow
							if i == 1 {
								g = w1Grow
							}
							cellW := avail * g / totalGrow
							ui.Column(c.Key("dash-wcol:" + w.ID)).Grow(g).MinWidth(0).Children(func() {
								a.dashboardWidgetCard(c, dc, w, widgets, cellW, true)
							})
						}
					})
				}
			})
		})
	})
	if d := a.dashboard.dragging; d != nil {
		a.dashboardDocDragGhost(c, dc.dl, *d)
	} else if wd := a.dashboard.wDragging; wd != nil {
		a.dashboardWidgetDragGhost(c, dc.dl, *wd)
	}
}

func (a *App) dashboardDocDragGhost(c *ui.Context, dl dashboardLook, d dashDocDrag) {
	t := c.Theme()
	px, py, inside := c.Root().PointerPosition()
	if !inside {
		return
	}
	ui.Overlay(c, func() {
		ghost := ui.Row(c.Key("dash-drag-ghost")).Absolute().Left(px+12).Top(py-18).
			Height(36).MaxWidth(240).PaddingX(11).Gap(8).Radius(9).AlignItems(ui.Center).
			IgnoreInput(true).Background(dl.cardBg).Border(1.5, dl.accent).
			Shadow(0, 6, 18, 0, black.Alpha(0.18))
		ghost.Children(func() {
			fileIcon(c, d.rel, d.title, 15)
			ui.Text(c, docName(d.title)).FontSize(13).FontWeight(500).TextColor(t.Text).SingleLine().MinWidth(0)
		})
	})
}

func (a *App) dashboardWidgetDragGhost(c *ui.Context, dl dashboardLook, d dashWidgetDrag) {
	t := c.Theme()
	px, py, inside := c.Root().PointerPosition()
	if !inside {
		return
	}
	ui.Overlay(c, func() {
		ghost := ui.Row(c.Key("dash-widget-ghost")).Absolute().Left(px+12).Top(py-18).
			Height(36).MaxWidth(220).PaddingX(12).Gap(8).Radius(9).AlignItems(ui.Center).
			IgnoreInput(true).Background(dl.cardBg).Border(1.5, dl.accent).
			Shadow(0, 6, 18, 0, black.Alpha(0.18))
		ghost.Children(func() {
			ui.Icon(c, iconDashboard).FontSize(14).TextColor(dl.accent)
			ui.Text(c, d.title).FontSize(13).FontWeight(600).TextColor(t.Text).SingleLine().MinWidth(0)
		})
	})
}

func (a *App) dashboardHero(c *ui.Context, dc *dashboardCtx, maxW float32) {
	t := c.Theme()
	sp, dl := dc.sp, dc.dl
	compact := maxW < 620
	hero := ui.Column(c.Key("dash-hero")).Padding(4, 2, 2, 2).Gap(12)
	hero.Children(func() {
		topRow := func() {
			ui.Row(c.Key("dash-hero-id")).Grow(1).MinWidth(0).Gap(13).AlignItems(ui.Center).Children(func() {
				ui.Box(c.Key("dash-hero-icon")).Size(40, 40).Shrink(0).Radius(11).Center().
					Background(dl.iconBg).Border(1, dl.iconBorder).Children(func() {
					spaceGlyph(c, sp.Icon, sp.Symbol, sp.Name, 20, dl.accent)
				})
				ui.Column(c.Key("dash-hero-meta")).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, sp.Name).FontSize(22).FontWeight(600).TextColor(t.Text).SingleLine().MinWidth(0)
					var subText string
					if dashboardWidgetsCustomizable && a.state.HasWidgetKind(space.WidgetStats) {
						subText = i18n.T("空间概览")
					} else {
						subText = fmt.Sprintf(i18n.T("%d 篇文档 · %d 项待办"), dc.stats.TotalDocs, dc.openTasks)
					}
					sub := ui.Text(c, subText).FontSize(12.5).TextColor(t.TextMuted).SingleLine().MinWidth(0)
					if !sp.IsExternal() && sp.Root != "" {
						sub.Tooltip(sp.Root)
					}
				})
			})
		}
		actions := func() {
			ui.Row(c.Key("dash-hero-actions")).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if sp.IsExternal() {
					if dashPrimaryPill(c, "dash-open-ext", iconPlus, i18n.T("打开文件…"), dl).Clicked() {
						a.chooseExternalFiles()
					}
				} else {
					if dashPrimaryPill(c, "dash-new-doc", iconPlus, i18n.T("新建文档"), dl).Tooltip(a.withKey(i18n.T("新建文档"), "new-doc")).Clicked() {
						a.newDoc("")
					}
					if dashSecondaryPill(c, "dash-daily", iconCalendar, i18n.T("今日笔记"), dl).Tooltip(a.withKey(i18n.T("今日笔记"), "daily")).Clicked() {
						a.openDaily()
					}
				}

				if dashboardWidgetsCustomizable {
					customBtn := dashGhostPill(c, "dash-add-widget", iconSliders, i18n.T("自定义"), dl).
						Label(i18n.T("空间首页小组件")).Tooltip(i18n.T("添加或管理空间首页小组件"))
					if customBtn.Clicked() {
						a.openWidgetGallery()
					}
				}
			})
		}
		if compact {
			topRow()
			actions()
		} else {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				topRow()
				actions()
			})
		}
	})
}

// dashboardFocusBar renders a high-affordance interactive Search & Ask Space
// command bar directly beneath the hero header. Users can type directly and
// press Enter to search in the Command Palette, or click "问空间" to ask the
// space AI immediately.
func (a *App) dashboardFocusBar(c *ui.Context, dc *dashboardCtx, maxW float32) {
	t := c.Theme()
	sp, dl := dc.sp, dc.dl
	placeholder := fmt.Sprintf(i18n.T("搜索「%s」中的文档、内容，或直接输入提问…"), sp.Name)

	bar := ui.Row(c.Key("dash-focus-bar")).Height(48).Radius(13).Padding(0, 8, 0, 10).Gap(10).
		AlignItems(ui.Center).Background(dl.searchBg).Border(1.2, dl.searchBorder).
		Shadow(0, 3, 12, 0, dl.searchShadow)
	hovered := bar.Hovered()
	focused := false

	bar.Children(func() {
		// Prominent theme-tinted search glyph badge for clear input affordance.
		searchIcon := ui.Box(c.Key("dash-focus-icon")).Size(28, 28).Radius(8).Shrink(0).Center().
			Cursor(ui.CursorPointer).Background(dl.accentSoft).Tooltip(a.withKey(i18n.T("命令栏搜索"), "palette"))
		searchIcon.Children(func() {
			ui.Icon(c, iconSearch).FontSize(14.5).TextColor(dl.accent)
		})
		if searchIcon.Clicked() {
			a.openPaletteFromDashboard()
		}

		input := ui.TextInput(c.Key("dash-focus-input"), &a.dashboard.query).
			Grow(1).MinWidth(0).Height(34).Padding(0, 2).
			Background(ui.Transparent).Border(0, ui.Transparent).
			FontSize(13.5).TextColor(t.Text).
			Placeholder(placeholder).Label(placeholder)
		focused = input.Focused()
		if input.Submitted() {
			a.openPaletteFromDashboard()
		}

		if a.dashboard.query != "" {
			clr := ui.Box(c.Key("dash-focus-clear")).Size(22, 22).Radius(6).Shrink(0).Center().
				Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(i18n.T("清除"))
			if clr.Hovered() {
				clr.Background(dl.rowHover)
			}
			clr.Children(func() { ui.Icon(c, iconX).FontSize(12).TextColor(t.TextMuted) })
			if clr.Clicked() {
				a.dashboard.query = ""
			}
		} else if hk := a.firstKey("palette"); hk != "" {
			kbd := ui.Box(c.Key("dash-focus-kbd")).Padding(3, 7).Radius(6).Shrink(0).
				Cursor(ui.CursorPointer).Background(dl.pillBg).Border(1, dl.divider).
				Tooltip(a.withKey(i18n.T("命令栏搜索"), "palette"))
			if kbd.Hovered() {
				kbd.Background(dl.pillHover)
			}
			kbd.Children(func() {
				ui.Text(c, hk).FontSize(11).FontWeight(500).TextColor(t.TextMuted).NoWrap()
			})
			if kbd.Clicked() {
				a.openPalette()
			}
		}

		if maxW >= 420 {
			ui.Box(c).Size(1, 22).Background(dl.divider)
			askBtn := ui.Row(c.Key("dash-focus-ask")).Height(32).PaddingX(12).Gap(6).Radius(9).Shrink(0).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
				Label(i18n.T("问空间")).Tooltip(a.withKey(i18n.T("向当前空间提问"), "ask")).
				Background(dl.accentSoft).Border(1, dl.accent.Alpha(0.22))
			if askBtn.Hovered() {
				askBtn.Background(dl.accent.Alpha(0.18)).Border(1, dl.accent.Alpha(0.36))
			}
			askBtn.Children(func() {
				ui.Icon(c, iconAsk).FontSize(14).TextColor(dl.accent).Shrink(0)
				ui.Text(c, i18n.T("问空间")).FontSize(12.5).FontWeight(500).TextColor(dl.accent).NoWrap()
				if hk := a.firstKey("ask"); hk != "" && maxW >= 580 {
					ui.Text(c, hk).FontSize(10.5).TextColor(dl.accent.Alpha(0.72)).NoWrap()
				}
			})
			if askBtn.Clicked() {
				if q := strings.TrimSpace(a.dashboard.query); q != "" {
					a.dashboard.query = ""
					a.qa.open = true
					a.qa.focusInput = true
					a.qa.input = q
					a.askQA()
				} else {
					a.toggleQA()
				}
			}
		}
	})
	if focused {
		bar.Border(1.5, dl.searchFocusBorder)
	} else if hovered {
		bar.Border(1.2, dl.accent.Alpha(0.42))
	}
}

func (a *App) openPaletteFromDashboard() {
	q := strings.TrimSpace(a.dashboard.query)
	a.dashboard.query = ""
	a.openPalette()
	if q != "" {
		a.palette.query = q
	}
}

func (a *App) dashboardEmptyCanvas(c *ui.Context, dc *dashboardCtx) {
	t := c.Theme()
	dl := dc.dl
	box := ui.Column(c.Key("dash-empty-canvas")).Padding(36, 20).Radius(14).Center().Gap(10).Background(dl.emptyBg)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.StrokeDashed(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: max(0, r.W-1), H: max(0, r.H-1)}, dl.emptyDash, 14, 1.2)
	})
	box.Children(func() {
		ui.Icon(c, iconDashboard).FontSize(26).TextColor(t.TextMuted.Alpha(0.55))
		ui.Text(c, i18n.T("还没有添加小组件")).FontSize(14).FontWeight(600).TextColor(t.Text.Alpha(0.85))
		ui.Text(c, i18n.T("可以自由组合置顶入口、近期文件、待办事项、统计数据、空间便签与快捷入口。")).
			FontSize(12.5).TextColor(t.TextMuted).TextAlign(ui.Center).MaxWidth(420)
		ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
			if dashPrimaryPill(c, "dash-empty-add", iconPlus, i18n.T("添加小组件"), dl).Clicked() {
				a.openWidgetGallery()
			}
			if dashSecondaryPill(c, "dash-empty-reset", iconRefresh, i18n.T("恢复默认小组件"), dl).Clicked() {
				a.state.ResetDashboardWidgets()
				a.saveState()
			}
		})
	})
}

// dashboardWidgetCard renders the shared Arc/Zen shell around any widget,
// providing unified header styling, widget drag-to-reorder, and consistent
// widget menus.
func (a *App) dashboardWidgetCard(c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, all []space.DashboardWidget, width float32, stretch bool) {
	def := widgetDefOf(w.Kind)
	if def == nil {
		return
	}
	t := c.Theme()
	sp, dl := dc.sp, dc.dl
	title := w.Title
	if title == "" {
		title = i18n.T(def.title)
	}
	idx := slices.IndexFunc(all, func(x space.DashboardWidget) bool { return x.ID == w.ID })

	frameless := def.frameless
	collapsedPins := frameless && w.Kind == space.WidgetPinned && len(dc.pins) == 0

	card := ui.Column(c.Key("dash-widget:" + w.ID))
	if stretch {
		card.Grow(1)
	}
	if frameless {
		card.Gap(10)
	} else {
		card.Radius(12).Background(dl.sectionBg).Border(1, dl.sectionBorder).
			Shadow(0, 1, 3, 0, dl.cardShadow).Padding(14, 16).Gap(10)
	}

	// Widget drag-to-reorder drop target sits on the outer card shell when
	// customization is enabled, separate from inner dashDocDrag targets.
	if dashboardWidgetsCustomizable {
		overWidget := false
		if wd, ok := ui.DragOver[dashWidgetDrag](card); ok && wd.space == sp.ID && wd.id != w.ID {
			overWidget = true
		}
		if wd, ok := ui.Drop[dashWidgetDrag](card); ok && wd.space == sp.ID && wd.id != w.ID {
			if a.state.MoveWidget(wd.id, w.ID) {
				a.saveState()
			}
		}
		if overWidget {
			if frameless {
				card.Radius(12).Border(1.5, dl.accent).Background(dl.accentSoft)
			} else {
				card.Border(1.5, dl.accent).Background(dl.sectionBg.Mix(dl.accent, 0.05))
			}
		}
		if a.dashboard.wDragged != nil && a.dashboard.wDragged.space == sp.ID && a.dashboard.wDragged.id == w.ID {
			card.Opacity(0.45)
		}
	}

	cardHovered := card.Hovered()
	card.Children(func() {
		if collapsedPins {
			a.renderPinnedEmptyStrip(c, dc, w, title, idx, len(all))
			return
		}
		hdr := ui.Row(c.Key("hdr")).Gap(7).PaddingX(2).AlignItems(ui.Center)
		if dashboardWidgetsCustomizable {
			payload := dashWidgetDrag{space: sp.ID, id: w.ID, title: title}
			hdr.Drag(payload)
			if hdr.Dragging() {
				a.dashboard.wDragging = &payload
			}
		}
		hdr.Children(func() {
			ui.Icon(c, def.icon).FontSize(13.5).TextColor(dl.accent).Shrink(0)
			ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine().MinWidth(0)
			if def.badge != nil {
				if text := def.badge(a, dc, w); text != "" {
					ui.Box(c).Padding(1, 7).Radius(99).Background(dl.pillBg).Shrink(0).Children(func() {
						ui.Text(c, text).FontSize(11).FontWeight(500).TextColor(t.TextMuted).NoWrap()
					})
				}
			}
			ui.Spacer(c)
			if def.headerExtra != nil {
				def.headerExtra(a, c, dc, w)
			}
			if dashboardWidgetsCustomizable {
				a.dashboardWidgetMenuButton(c, sp, dl, w, title, idx, len(all), cardHovered)
			}
		})
		bodyWidth := width
		if !frameless {
			bodyWidth = max(160, width-32)
		}
		def.body(a, c, dc, w, bodyWidth)
	})
}

func (a *App) dashboardWidgetMenuButton(c *ui.Context, sp *space.Space, dl dashboardLook, w space.DashboardWidget, title string, idx, total int, cardHovered bool) {
	t := c.Theme()
	menuBtn := ui.Box(c.Key("wmenu")).Size(24, 24).Radius(6).Shrink(0).Center().Cursor(ui.CursorPointer).
		Focusable().Role(ui.RoleMenuButton).Label(i18n.T("小组件选项：") + title).Tooltip(i18n.T("小组件选项"))
	iconInk := t.TextMuted.Alpha(0.5)
	if menuBtn.Hovered() || menuBtn.Focused() {
		menuBtn.Background(dl.rowHover)
		iconInk = t.Text.Alpha(0.8)
	} else if cardHovered {
		iconInk = t.TextMuted.Alpha(0.85)
	}
	menuBtn.Children(func() { ui.Icon(c, iconEllipsis).FontSize(13).TextColor(iconInk) })
	menuBtn.PopoverMenuButton(func(m *ui.Menu) {
		a.dashboardWidgetMenu(m, sp, w, idx, total)
	})
}

func (a *App) dashboardWidgetMenu(m *ui.Menu, _ *space.Space, w space.DashboardWidget, idx, total int) {
	isFull := w.EffectiveSpan() >= 2
	if m.Item(i18n.T("占满整行（宽卡片）")).Radio(isFull).Chosen() {
		if a.state.SetWidgetSpan(w.ID, 2) {
			a.saveState()
		}
	}
	if m.Item(i18n.T("半宽卡片（双列并排）")).Radio(!isFull).Chosen() {
		if a.state.SetWidgetSpan(w.ID, 1) {
			a.saveState()
		}
	}
	m.Separator()
	if m.Item(i18n.T("上移")).Disabled(idx <= 0).Chosen() {
		if a.state.StepWidget(w.ID, -1) {
			a.saveState()
		}
	}
	if m.Item(i18n.T("下移")).Disabled(idx < 0 || idx >= total-1).Chosen() {
		if a.state.StepWidget(w.ID, 1) {
			a.saveState()
		}
	}
	m.Separator()
	if m.Item(i18n.T("移除小组件")).Chosen() {
		if a.state.RemoveWidget(w.ID) {
			a.saveState()
		}
	}
}

func dashPrimaryPill(c *ui.Context, key string, icon *ui.SVG, label string, dl dashboardLook) ui.Element {
	b := ui.Row(c.Key(key)).Height(32).PaddingX(12).Gap(6).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(label).Background(dl.accentBtnBg)
	if b.Hovered() {
		b.Background(dl.accentBtnHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(dl.accentBtnInk)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(dl.accentBtnInk).NoWrap()
	})
	return b
}

func dashSecondaryPill(c *ui.Context, key string, icon *ui.SVG, label string, dl dashboardLook) ui.Element {
	t := c.Theme()
	b := ui.Row(c.Key(key)).Height(32).PaddingX(11).Gap(6).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(label).
		Background(dl.cardBg).Border(1, dl.sectionBorder).Shadow(0, 1, 2, 0, dl.cardShadow)
	if b.Hovered() {
		b.Background(dl.cardHover).Border(1, dl.cardHoverBorder)
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(14).TextColor(t.Text.Alpha(0.72))
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(t.Text).NoWrap()
	})
	return b
}

func dashGhostPill(c *ui.Context, key string, icon *ui.SVG, label string, dl dashboardLook) ui.Element {
	t := c.Theme()
	b := ui.Row(c.Key(key)).Height(30).PaddingX(9).Gap(5).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(label)
	ink := t.TextMuted
	if b.Hovered() {
		b.Background(dl.rowHover)
		ink = t.Text
	}
	b.Children(func() {
		ui.Icon(c, icon).FontSize(13.5).TextColor(ink)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(ink).NoWrap()
	})
	return b
}
