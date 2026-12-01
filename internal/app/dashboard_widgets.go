package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/dashboard"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// dashboardWidgetDef registers one Space Dashboard widget type. Adding a new
// widget only requires adding an entry to dashboardWidgetCatalog.
type dashboardWidgetDef struct {
	kind        string
	title       string
	description string
	icon        *ui.SVG
	allowMulti  bool
	frameless   bool
	badge       func(a *App, dc *dashboardCtx, w space.DashboardWidget) string
	headerExtra func(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget)
	body        func(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32)
}

var dashboardWidgetCatalog = []dashboardWidgetDef{
	{
		kind:        space.WidgetPinned,
		title:       "置顶入口",
		description: "集中展示置顶文档与文件夹，支持拖拽置顶",
		icon:        iconPin,
		frameless:   true,
		badge: func(a *App, dc *dashboardCtx, w space.DashboardWidget) string {
			if len(dc.pins) > 0 {
				return fmt.Sprint(len(dc.pins))
			}
			return ""
		},
		headerExtra: renderPinnedWidgetHeaderExtra,
		body:        renderPinnedWidget,
	},
	{
		kind:        space.WidgetRecent,
		title:       "近期文件",
		description: "按最近打开时间排列，支持拖拽至置顶入口",
		icon:        iconClock,
		badge: func(a *App, dc *dashboardCtx, w space.DashboardWidget) string {
			if len(dc.recent) > 0 {
				return fmt.Sprint(len(dc.recent))
			}
			return ""
		},
		headerExtra: renderRecentWidgetHeaderExtra,
		body:        renderRecentWidget,
	},
	{
		kind:        space.WidgetTasks,
		title:       "待办事项",
		description: "汇总跨文档任务，支持直接勾选与定位原文档",
		icon:        iconCheckSquare,
		headerExtra: renderTasksWidgetHeaderExtra,
		body:        renderTasksWidget,
	},
	{
		kind:        space.WidgetActivity,
		title:       "写作活跃度",
		description: "近几个月文档更新与阅读节奏热力图",
		icon:        iconBarChart,
		headerExtra: renderActivityWidgetHeaderExtra,
		body:        renderActivityWidget,
	},
	{
		kind:        space.WidgetStats,
		title:       "统计数据",
		description: "文档总数、总字数、近期活跃与待办完成率",
		icon:        iconBarChart,
		body:        renderStatsWidget,
	},
	{
		kind:        space.WidgetNote,
		title:       "空间便签",
		description: "记录空间目标、备忘或临时想法（可添加多个）",
		icon:        iconStickyNote,
		allowMulti:  true,
		body:        renderNoteWidget,
	},
	{
		kind:        space.WidgetQuick,
		title:       "快捷入口",
		description: "一键新建文档、白板、数据库、今日笔记或提问",
		icon:        iconZap,
		body:        renderQuickWidget,
	},
}

func widgetDefOf(kind string) *dashboardWidgetDef {
	for i := range dashboardWidgetCatalog {
		if dashboardWidgetCatalog[i].kind == kind {
			return &dashboardWidgetCatalog[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// 1. Stats Widget (统计数据)
// ---------------------------------------------------------------------------

func renderStatsWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	dl := dc.dl
	st := dc.stats
	totalTasks := st.OpenTasks + st.DoneTasks
	taskVal := "0"
	taskSub := i18n.T("暂无待办")
	taskDone := false
	if totalTasks > 0 {
		pct := st.DoneTasks * 100 / totalTasks
		taskVal = fmt.Sprintf("%d%%", pct)
		taskSub = fmt.Sprintf(i18n.T("已完成 %d / %d"), st.DoneTasks, totalTasks)
		taskDone = st.OpenTasks == 0
	}

	docSub := fmt.Sprintf(i18n.T("%d 个文件夹"), st.Folders)
	wordSub := fmt.Sprintf(i18n.T("%d 篇正文文档"), st.MarkdownDocs)
	activeSub := i18n.T("近期活跃文档")

	type metric struct {
		key   string
		label string
		value string
		sub   string
		done  bool
	}
	metrics := []metric{
		{"docs", i18n.T("文档总数"), formatCount(st.TotalDocs), docSub, false},
		{"words", i18n.T("总字数"), formatCount(st.TotalWords), wordSub, false},
		{"active", i18n.T("近 7 天更新"), formatCount(st.Recent7Days), activeSub, false},
		{"tasks", i18n.T("待办进度"), taskVal, taskSub, taskDone},
	}

	cols := 4
	if width < 520 {
		cols = 2
	}
	ui.Column(c.Key("stats-grid")).Gap(0).Children(func() {
		for start := 0; start < len(metrics); start += cols {
			if start > 0 {
				ui.Box(c).Height(1).Background(dl.divider).Margin(8, 2, 8, 2)
			}
			ui.Row(c.Key(fmt.Sprintf("stats-row-%d", start))).AlignItems(ui.Stretch).Children(func() {
				for col := 0; col < cols; col++ {
					i := start + col
					if col > 0 {
						ui.Box(c).Width(1).Background(dl.divider).Margin(4, 14, 4, 14)
					}
					if i >= len(metrics) {
						ui.Box(c).Grow(1).MinWidth(0)
						continue
					}
					m := metrics[i]
					ui.Column(c.Key("metric-"+m.key)).Grow(1).MinWidth(0).Padding(4, 2).Gap(4).Children(func() {
						ui.Text(c, m.label).FontSize(11.5).FontWeight(500).TextColor(t.TextMuted).SingleLine().MinWidth(0)
						valInk := t.Text
						if m.done {
							valInk = dl.doneInk
						}
						ui.Text(c, m.value).FontSize(22).FontWeight(600).TextColor(valInk).SingleLine().MinWidth(0)
						ui.Text(c, m.sub).FontSize(11).TextColor(t.TextMuted.Alpha(0.85)).SingleLine().MinWidth(0)
					})
				}
			})
		}
	})
}

func formatCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1fw", float64(n)/10000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%d,%03d", n/1000, n%1000)
	}
	return fmt.Sprint(n)
}

// ---------------------------------------------------------------------------
// 2. Pinned Entries Widget (置顶入口)
// ---------------------------------------------------------------------------

// dashPinDrop accepts a dragged recent/pinned dashboard item from the same
// space, returning the dropped path if any.
func dashPinDrop(e ui.Element, spaceID string) (rel string, dropped bool) {
	if d, ok := ui.Drop[dashDocDrag](e); ok && d.space == spaceID && d.rel != "" {
		return d.rel, true
	}
	return "", false
}

// dashPinDragOver reports whether a pinnable dashboard item for spaceID is
// currently dragged over e.
func dashPinDragOver(e ui.Element, spaceID string) bool {
	if d, ok := ui.DragOver[dashDocDrag](e); ok && d.space == spaceID && d.rel != "" {
		return true
	}
	return false
}

func renderPinnedWidgetHeaderExtra(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget) {
	if a.dashboard.dragged == nil || a.dashboard.dragged.space != dc.sp.ID {
		return
	}
	ui.Box(c.Key("pin-drag-hint")).Padding(2, 8).Radius(99).Background(dc.dl.accentSoft).Children(func() {
		ui.Text(c, i18n.T("拖到此处置顶")).FontSize(11).FontWeight(500).TextColor(dc.dl.accent).NoWrap()
	})
}

// renderPinnedEmptyStrip renders the collapsed single-line dashed drop strip
// when the Pinned widget has no pinned items and layout editing is off.
func (a *App) renderPinnedEmptyStrip(c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, title string, idx, total int) {
	t := c.Theme()
	sp, dl := dc.sp, dc.dl
	dragging := a.dashboard.dragged != nil && a.dashboard.dragged.space == sp.ID

	strip := ui.Row(c.Key("dash-pins-empty")).Height(40).PaddingX(14).Radius(10).Gap(8).AlignItems(ui.Center).
		Label(i18n.T("拖到此处置顶")).Background(dl.emptyBg)
	overEmpty := dashPinDragOver(strip, sp.ID)
	border := dl.emptyDash
	if overEmpty {
		border = dl.accent
		strip.Background(dl.accentSoft)
	} else if dragging {
		border = dl.accent.Alpha(0.55)
	}
	strip.Draw(func(p *ui.Painter, r ui.Rect) {
		p.StrokeDashed(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: max(0, r.W-1), H: max(0, r.H-1)}, border, 10, 1.2)
	})
	stripHovered := strip.Hovered()
	strip.Children(func() {
		iconTint := t.TextMuted.Alpha(0.75)
		textTint := t.TextMuted
		msg := i18n.T("拖动近期文件到此处即可置顶")
		if overEmpty {
			iconTint = dl.accent
			textTint = dl.accent
			msg = i18n.T("松手即可置顶")
		} else if dragging {
			iconTint = dl.accent
			textTint = dl.accent
			msg = i18n.T("拖到此处置顶")
		}
		ui.Icon(c, iconPin).FontSize(13).TextColor(iconTint).Shrink(0)
		ui.Text(c, msg).FontSize(12.5).TextColor(textTint).SingleLine().MinWidth(0)
		if dashboardWidgetsCustomizable {
			ui.Spacer(c)
			a.dashboardWidgetMenuButton(c, sp, dl, w, title, idx, total, stripHovered)
		}
	})
	if rel, ok := dashPinDrop(strip, sp.ID); ok {
		a.pinIn(sp, rel, 0)
	}
}

func renderPinnedWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	sp, dl, pins := dc.sp, dc.dl, dc.pins
	dragging := a.dashboard.dragged != nil && a.dashboard.dragged.space == sp.ID

	body := ui.Column(c.Key("dash-pins-body")).Gap(10).Radius(10)
	sectionOver := dashPinDragOver(body, sp.ID)
	cardDropped := false

	body.Children(func() {
		cols := 3
		if width < 400 {
			cols = 1
		} else if width < 680 {
			cols = 2
		}
		for rowStart := 0; rowStart < len(pins); rowStart += cols {
			ui.Row(c.Key(fmt.Sprintf("dash-pin-row-%d", rowStart))).Gap(10).Children(func() {
				for col := 0; col < cols; col++ {
					idx := rowStart + col
					if idx >= len(pins) {
						ui.Box(c).Grow(1).MinWidth(0)
						continue
					}
					if a.dashboardPinnedCard(c, sp, dl, pins[idx], idx, dc.now) {
						cardDropped = true
					}
				}
			})
		}
		if dragging || sectionOver {
			slot := ui.Row(c.Key("dash-pins-drop-slot")).Height(40).PaddingX(14).Radius(10).Gap(7).Center().
				Label(i18n.T("拖到此处置顶"))
			overSlot := dashPinDragOver(slot, sp.ID) || sectionOver
			border := dl.accent.Alpha(0.55)
			if overSlot {
				border = dl.accent
				slot.Background(dl.accentSoft)
			}
			slot.Draw(func(p *ui.Painter, r ui.Rect) {
				p.StrokeDashed(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: max(0, r.W-1), H: max(0, r.H-1)}, border, 10, 1.2)
			})
			slot.Children(func() {
				ui.Icon(c, iconPin).FontSize(12.5).TextColor(dl.accent)
				lbl := i18n.T("拖到此处置顶")
				if overSlot {
					lbl = i18n.T("松手即可置顶")
				}
				ui.Text(c, lbl).FontSize(12.5).FontWeight(500).TextColor(dl.accent).NoWrap()
			})
			if rel, ok := dashPinDrop(slot, sp.ID); ok {
				a.pinIn(sp, rel, len(pins))
				cardDropped = true
			}
		}
	})
	if !cardDropped {
		if rel, ok := dashPinDrop(body, sp.ID); ok {
			a.pinIn(sp, rel, len(pins))
		}
	}
}

func (a *App) dashboardPinnedCard(c *ui.Context, sp *space.Space, dl dashboardLook, entry dashboard.PinnedEntry, index int, now time.Time) bool {
	t := c.Theme()
	n := entry.Node
	title := docName(n.Title())
	if n.Dir {
		title = n.Name
	}
	payload := dashDocDrag{space: sp.ID, rel: n.Path, title: n.Title()}
	card := ui.Row(c.Key("dash-pin:"+n.Path)).Grow(1).MinWidth(0).Height(56).Padding(0, 12).Gap(10).Radius(10).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(title).
		Background(dl.cardBg).Border(1, dl.cardBorder).Shadow(0, 1, 2, 0, dl.cardShadow).Drag(payload)
	if card.Dragging() {
		a.dashboard.dragging = &payload
		card.Opacity(0.42)
	}
	over := dashPinDragOver(card, sp.ID)
	if over {
		card.Background(dl.accentSoft).Border(1.5, dl.accent)
	} else if card.Hovered() {
		card.Background(dl.cardHover).Border(1, dl.cardHoverBorder)
	}
	dropped := false
	if rel, ok := dashPinDrop(card, sp.ID); ok {
		a.pinIn(sp, rel, index)
		dropped = true
	}
	card.Children(func() {
		if n.Dir {
			folderGlyph(c, a.look, false, false)
		} else {
			fileIcon(c, n.Path, n.Title(), 18)
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(t.Text).SingleLine().MinWidth(0)
			var meta string
			if n.Dir {
				meta = fmt.Sprintf(i18n.T("%d 篇文档"), entry.DocCount)
				if entry.Latest != "" {
					meta += " · " + docName(vault.Title(entry.Latest))
				}
			} else {
				var parts []string
				if dir := parentDir(n.Path); dir != "" {
					parts = append(parts, dir)
				}
				if !entry.Modified.IsZero() {
					parts = append(parts, strings.TrimSpace(ago(entry.Modified, now)))
				}
				meta = strings.Join(parts, " · ")
			}
			if meta != "" {
				ui.Text(c, meta).FontSize(11.5).TextColor(t.TextMuted).SingleLine().MinWidth(0)
			}
		})
		if !n.Dir && a.isOpen(sp, n.Path) {
			ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(dl.openDot).Tooltip(i18n.T("已在后台打开"))
		} else if n.Dir {
			ui.Icon(c, iconChevronRight).FontSize(13).TextColor(t.TextMuted.Alpha(0.7)).Shrink(0)
		}
	})
	card.ContextMenu(func(m *ui.Menu) {
		if n.Dir {
			if m.Item(i18n.T("在侧边栏展开")).Chosen() {
				sp.SetExpanded(n.Path, true)
				a.saveState()
			}
			if entry.Latest != "" {
				if m.Item(i18n.T("打开最新文档")).Chosen() {
					a.open(entry.Latest)
				}
			}
			if !sp.IsExternal() {
				if m.Item(i18n.T("新建文档")).Chosen() {
					a.newDoc(n.Path)
				}
			}
			m.Separator()
			if m.Item(i18n.T("取消置顶")).Chosen() {
				a.togglePin(sp, n.Path)
			}
			return
		}
		if m.Item(i18n.T("打开")).Chosen() {
			a.open(n.Path)
		}
		if m.Item(i18n.T("在新窗口中打开")).Chosen() {
			a.openInWindow(sp, n.Path)
		}
		m.Separator()
		if m.Item(i18n.T("取消置顶")).Chosen() {
			a.togglePin(sp, n.Path)
		}
	})
	if card.Clicked() {
		if n.Dir {
			sp.SetExpanded(n.Path, true)
			a.saveState()
			if entry.Latest != "" {
				a.open(entry.Latest)
			}
		} else {
			a.open(n.Path)
		}
	}
	return dropped
}

// ---------------------------------------------------------------------------
// 3. Recent Files Widget (近期文件)
// ---------------------------------------------------------------------------

func renderRecentWidgetHeaderExtra(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget) {
	limit := dashboardRecentLimit
	if w.Limit > 0 {
		limit = w.Limit
	}
	if len(dc.recent) <= limit {
		return
	}
	lbl := i18n.T("显示全部")
	if a.dashboard.showAllRecent {
		lbl = i18n.T("收起")
	}
	toggle := ui.Box(c.Key("dash-recent-more")).Padding(3, 8).Radius(6).Cursor(ui.CursorPointer).
		Focusable().Role(ui.RoleButton).Label(lbl)
	if toggle.Hovered() {
		toggle.Background(dc.dl.rowHover)
	}
	toggle.Children(func() { ui.Text(c, lbl).FontSize(11.5).TextColor(dc.dl.accent).NoWrap() })
	if toggle.Clicked() {
		a.dashboard.showAllRecent = !a.dashboard.showAllRecent
	}
}

func renderRecentWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	sp, dl, recent := dc.sp, dc.dl, dc.recent
	if len(recent) == 0 {
		ui.Column(c.Key("dash-recent-empty")).Padding(22, 12).Center().Gap(8).Children(func() {
			ui.Icon(c, iconFile).FontSize(22).TextColor(t.TextMuted.Alpha(0.5))
			if sp.IsExternal() {
				ui.Text(c, i18n.T("还没有打开外部文档")).FontSize(13).TextColor(t.TextMuted)
			} else {
				ui.Text(c, i18n.T("此空间暂无文档")).FontSize(13).TextColor(t.TextMuted)
				if dashSecondaryPill(c, "dash-recent-create", iconPlus, i18n.T("新建文档"), dl).Clicked() {
					a.newDoc("")
				}
			}
		})
		return
	}
	limit := dashboardRecentLimit
	if w.Limit > 0 {
		limit = w.Limit
	}
	shown := recent
	if !a.dashboard.showAllRecent && len(shown) > limit {
		shown = shown[:limit]
	}
	ui.Column(c.Key("dash-recent-list")).Gap(2).Children(func() {
		for _, n := range shown {
			a.dashboardRecentRow(c, sp, dl, n, dc.now)
		}
	})
}

func (a *App) dashboardRecentRow(c *ui.Context, sp *space.Space, dl dashboardLook, n *vault.Node, now time.Time) {
	t := c.Theme()
	title := docName(n.Title())
	payload := dashDocDrag{space: sp.ID, rel: n.Path, title: n.Title()}
	row := ui.Row(c.Key("dash-rec:" + n.Path)).Height(38).PaddingX(8).Gap(9).Radius(8).
		AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(title).
		Drag(payload)
	if row.Dragging() {
		a.dashboard.dragging = &payload
		row.Opacity(0.42)
	} else if row.Hovered() {
		row.Background(dl.rowHover)
	}
	row.Children(func() {
		fileIcon(c, n.Path, n.Title(), 16)
		ui.Row(c).Grow(1).MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(t.Text).SingleLine().Shrink(1).MinWidth(0)
			if dir := parentDir(n.Path); dir != "" {
				ui.Text(c, "/ "+dir).FontSize(12).TextColor(t.TextMuted.Alpha(0.72)).SingleLine().Shrink(2).MinWidth(0)
			}
		})
		if sp.IsPinned(n.Path) {
			ui.Icon(c, iconPin).FontSize(11.5).TextColor(dl.accent.Alpha(0.75)).Shrink(0).Tooltip(i18n.T("已置顶"))
		}
		if openedAt := sp.OpenedAt(n.Path); !openedAt.IsZero() {
			ts := ago(openedAt, now)
			ui.Text(c, strings.TrimSpace(ts)).FontSize(11.5).TextColor(t.TextMuted).NoWrap().Shrink(0).
				Tooltip(i18n.T("打开于") + ts)
		} else if !n.Modified.IsZero() {
			ts := ago(n.Modified, now)
			ui.Text(c, strings.TrimSpace(ts)).FontSize(11.5).TextColor(t.TextMuted).NoWrap().Shrink(0).
				Tooltip(i18n.T("修改于") + ts)
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item(i18n.T("打开")).Chosen() {
			a.open(n.Path)
		}
		if m.Item(i18n.T("在新窗口中打开")).Chosen() {
			a.openInWindow(sp, n.Path)
		}
		m.Separator()
		pinLabel := i18n.T("置顶")
		if sp.IsPinned(n.Path) {
			pinLabel = i18n.T("取消置顶")
		}
		if m.Item(pinLabel).Chosen() {
			a.togglePin(sp, n.Path)
		}
		favLabel := i18n.T("添加到收藏")
		if a.state.IsFavorite(sp.ID, n.Path) {
			favLabel = i18n.T("从收藏中移除")
		}
		if m.Item(favLabel).Chosen() {
			a.toggleFavorite(sp, n.Path)
		}
	})
	if row.Clicked() {
		a.open(n.Path)
	}
}

// ---------------------------------------------------------------------------
// 4. Tasks Widget (待办事项)
// ---------------------------------------------------------------------------

func renderTasksWidgetHeaderExtra(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget) {
	t := c.Theme()
	dl := dc.dl
	openLabel := i18n.T("待办")
	if dc.openTasks > 0 {
		openLabel = fmt.Sprintf(i18n.T("待办 %d"), dc.openTasks)
	}
	ui.Row(c.Key("dash-todo-filters")).Gap(2).Padding(2, 2).Radius(7).Background(dl.pillBg).Children(func() {
		for _, tab := range []struct {
			f     dashboardFilter
			key   string
			label string
		}{
			{dashTodoOpen, "open", openLabel},
			{dashTodoDone, "done", i18n.T("已完成")},
			{dashTodoAll, "all", i18n.T("全部")},
		} {
			on := a.dashboard.filter == tab.f
			b := ui.Box(c.Key("dash-filter-"+tab.key)).Padding(3, 8).Radius(5).Cursor(ui.CursorPointer).
				Focusable().Role(ui.RoleTab).Label(tab.label).Selected(on)
			if on {
				b.Background(dl.pillActiveBg)
			} else if b.Hovered() {
				b.Background(dl.rowHover)
			}
			ink := t.TextMuted
			if on {
				ink = dl.pillActiveInk
			}
			b.Children(func() {
				txt := ui.Text(c, tab.label).FontSize(11.5).TextColor(ink).NoWrap()
				if on {
					txt.FontWeight(500)
				}
			})
			if b.Clicked() {
				a.dashboard.filter = tab.f
				a.dashboard.showAllTasks = false
			}
		}
	})
}

func renderTasksWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	sp, dl := dc.sp, dc.dl
	openCount, doneCount := dc.openTasks, dc.doneTasks
	total := openCount + doneCount

	ui.Column(c.Key("dash-todo-body")).Gap(8).Children(func() {
		if doneCount > 0 && openCount > 0 {
			ratio := float32(doneCount) / float32(total)
			ui.Row(c.Key("dash-todo-progress")).PaddingX(4).Gap(10).AlignItems(ui.Center).Children(func() {
				bar := ui.Box(c).Grow(1).MinWidth(0).Height(4).Radius(2)
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, dl.progressTrack, 2)
					pw := min(r.W, max(4, r.W*ratio))
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: pw, H: r.H}, dl.progressFill, 2)
				})
				ui.Text(c, fmt.Sprintf("%d/%d", doneCount, total)).FontSize(11).TextColor(t.TextMuted).NoWrap()
			})
		}

		var filtered []dashboard.Task
		for _, item := range dc.tasks {
			switch a.dashboard.filter {
			case dashTodoOpen:
				if !item.Checked {
					filtered = append(filtered, item)
				}
			case dashTodoDone:
				if item.Checked {
					filtered = append(filtered, item)
				}
			default:
				filtered = append(filtered, item)
			}
		}

		if len(filtered) == 0 {
			ui.Column(c.Key("dash-todo-empty")).Padding(20, 12).Center().Gap(6).Children(func() {
				icon := iconCheckSquare
				iconTint := t.TextMuted.Alpha(0.5)
				heading := i18n.T("暂无待办事项")
				note := i18n.T("在文档中输入 [] 加空格即可创建任务清单")
				if total > 0 && a.dashboard.filter == dashTodoOpen {
					icon = iconCheck
					iconTint = dl.doneInk
					heading = i18n.T("所有待办均已完成")
					note = fmt.Sprintf(i18n.T("共完成 %d 项任务"), doneCount)
				} else if a.dashboard.filter == dashTodoDone {
					heading = i18n.T("还没有已完成的待办")
					note = i18n.T("点击待办前的复选框即可直接勾选完成")
				}
				ui.Icon(c, icon).FontSize(22).TextColor(iconTint)
				ui.Text(c, heading).FontSize(13).FontWeight(500).TextColor(t.Text.Alpha(0.85))
				ui.Text(c, note).FontSize(12).TextColor(t.TextMuted).TextAlign(ui.Center)
			})
			return
		}

		limit := dashboardTaskLimit
		if w.Limit > 0 {
			limit = w.Limit
		}
		shown := filtered
		if !a.dashboard.showAllTasks && len(shown) > limit {
			shown = shown[:limit]
		}
		ui.Column(c.Key("dash-todo-list")).Gap(2).Children(func() {
			for _, item := range shown {
				a.dashboardTaskRow(c, sp, dl, item)
			}
		})
		if len(filtered) > limit {
			lbl := fmt.Sprintf(i18n.T("显示全部 (%d)"), len(filtered))
			if a.dashboard.showAllTasks {
				lbl = i18n.T("收起")
			}
			more := ui.Box(c.Key("dash-todo-more")).Padding(6, 10).Radius(7).Center().Cursor(ui.CursorPointer).
				Focusable().Role(ui.RoleButton).Label(lbl)
			if more.Hovered() {
				more.Background(dl.rowHover)
			}
			more.Children(func() { ui.Text(c, lbl).FontSize(12).TextColor(dl.accent).NoWrap() })
			if more.Clicked() {
				a.dashboard.showAllTasks = !a.dashboard.showAllTasks
			}
		}
	})
}

func (a *App) dashboardTaskRow(c *ui.Context, sp *space.Space, dl dashboardLook, item dashboard.Task) {
	t := c.Theme()
	rowKey := fmt.Sprintf("dash-task:%s:%d:%d", item.Path, item.Line, item.TaskIndex)
	row := ui.Row(c.Key(rowKey)).Height(38).PaddingX(8).Gap(9).Radius(8).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(dl.rowHover)
	}
	row.Children(func() {
		cbLabel := i18n.T("勾选完成：") + item.Text
		if item.Checked {
			cbLabel = i18n.T("取消完成：") + item.Text
		}
		cb := ui.Box(c.Key("cb")).Size(18, 18).Shrink(0).Radius(5).Center().Cursor(ui.CursorPointer).
			Focusable().Role(ui.RoleCheckBox).Checked(item.Checked).Label(cbLabel).Tooltip(cbLabel)
		hoveredCB := cb.Hovered()
		checked := item.Checked
		cb.Draw(func(p *ui.Painter, r ui.Rect) {
			box := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
			if checked {
				p.Fill(box, dl.checkBg, 4)
				return
			}
			border := dl.checkBorder
			if hoveredCB {
				border = dl.checkHover
			}
			p.Stroke(box, border, 4, 1.4)
		})
		if checked {
			cb.Children(func() {
				ui.Icon(c, iconCheck).FontSize(11).TextColor(dl.checkMark)
			})
		}
		if cb.Clicked() {
			a.toggleDashboardTask(sp, item)
		}

		body := ui.Row(c.Key("open")).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).
			Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(item.Text).Tooltip(item.Text)
		body.Children(func() {
			textColor := t.Text
			if item.Checked {
				textColor = t.TextMuted.Alpha(0.8)
			}
			txt := ui.Text(c, item.Text).FontSize(13).TextColor(textColor).SingleLine().Grow(1).MinWidth(0)
			if item.Checked {
				txt.DrawOver(func(p *ui.Painter, r ui.Rect) {
					y := r.Y + r.H/2
					p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, textColor.Alpha(0.65), 0)
				})
			}
			chip := ui.Row(c.Key("doc")).Padding(2, 7).Radius(6).Gap(4).AlignItems(ui.Center).Shrink(0).
				Background(dl.docChipBg).Tooltip(item.Path)
			if body.Hovered() {
				chip.Background(dl.docChipHover)
			}
			chip.Children(func() {
				ui.Text(c, docName(item.DocTitle)).FontSize(11).TextColor(t.TextMuted).NoWrap().MaxWidth(110).SingleLine()
			})
		})
		if body.Clicked() {
			a.openDashboardTask(sp, item)
		}
	})
}

// ---------------------------------------------------------------------------
// 5. Activity Heatmap Widget (写作活跃度)
// ---------------------------------------------------------------------------

func renderActivityWidgetHeaderExtra(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget) {
	t := c.Theme()
	dl := dc.dl
	ui.Row(c.Key("dash-act-legend")).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T("少")).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.8)).NoWrap()
		for i, col := range dl.heat {
			ui.Box(c.Key(fmt.Sprintf("heat-lg-%d", i))).Size(9, 9).Radius(2.5).Background(col)
		}
		ui.Text(c, i18n.T("多")).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.8)).NoWrap()
	})
}

func renderActivityWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	dl := dc.dl
	act := dc.activity
	if act.Weeks == 0 || len(act.Days) == 0 {
		return
	}

	const (
		cell = float32(11)
		gap  = float32(3.5)
		step = cell + gap
		rows = 7
	)
	gridH := float32(rows)*cell + float32(rows-1)*gap
	wide := width >= 540
	sideW := float32(162)
	gridAvailW := width
	if wide {
		gridAvailW = max(140, width-sideW-28)
	}
	fitWeeks := min(act.Weeks, max(10, int((gridAvailW+gap)/step)))
	startWeek := act.Weeks - fitWeeks
	shownDays := act.Days[startWeek*7:]

	renderHeatmap := func() {
		ui.Column(c.Key("dash-act-grid-col")).Grow(1).MinWidth(0).Gap(5).Children(func() {
			// Month markers aligned above the first week of each new month.
			ui.Box(c.Key("dash-act-months")).Height(14).Children(func() {
				var lastMonth time.Month
				lastX := float32(-100)
				for wk := range fitWeeks {
					day := shownDays[wk*7].Day
					if wk == 0 || day.Month() != lastMonth {
						x := float32(wk) * step
						if x-lastX >= 34 {
							lbl := fmt.Sprintf(i18n.T("%d 月"), int(day.Month()))
							ui.Text(c, lbl).Absolute().Left(x).Top(0).FontSize(10.5).TextColor(t.TextMuted.Alpha(0.8)).NoWrap()
							lastX = x
						}
						lastMonth = day.Month()
					}
				}
			})
			canvas := ui.Box(c.Key("dash-act-canvas")).Height(gridH)
			canvas.Draw(func(p *ui.Painter, r ui.Rect) {
				for wk := range fitWeeks {
					x := r.X + float32(wk)*step
					if x+cell > r.X+r.W+1 {
						break
					}
					for d := range 7 {
						entry := shownDays[wk*7+d]
						if entry.Future {
							continue
						}
						y := r.Y + float32(d)*step
						cr := ui.Rect{X: x, Y: y, W: cell, H: cell}
						lvl := min(max(entry.Level, 0), 4)
						p.Fill(cr, dl.heat[lvl], 2.5)
						if entry.Today {
							p.Stroke(cr, dl.accent.Alpha(0.85), 2.5, 1.2)
						}
					}
				}
			})
		})
	}

	metricBlock := func(key, label, value string, pill string) {
		ui.Column(c.Key("act-m-" + key)).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, value).FontSize(15).FontWeight(600).TextColor(t.Text).SingleLine()
				if pill != "" {
					ui.Box(c).Padding(1, 6).Radius(99).Background(dl.accentSoft).Children(func() {
						ui.Text(c, pill).FontSize(10.5).FontWeight(500).TextColor(dl.accent).NoWrap()
					})
				}
			})
		})
	}

	streakPill := ""
	if act.StreakDays >= 2 {
		streakPill = fmt.Sprintf(i18n.T("连续 %d 天"), act.StreakDays)
	}

	if wide {
		ui.Row(c.Key("dash-act-wide")).Gap(14).AlignItems(ui.Stretch).Children(func() {
			renderHeatmap()
			ui.Box(c).Width(1).Background(dl.divider).Margin(4, 0, 4, 0)
			ui.Column(c.Key("dash-act-side")).Width(sideW).Shrink(0).Justify(ui.Center).Gap(10).Children(func() {
				ui.Row(c).Gap(14).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						metricBlock("week", i18n.T("本周更新"), fmt.Sprintf(i18n.T("%d 篇"), act.WeekUpdated), "")
					})
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						metricBlock("words", i18n.T("空间字数"), formatCount(act.TotalWords), "")
					})
				})
				metricBlock("days", i18n.T("活跃天数"), fmt.Sprintf(i18n.T("%d 天"), act.ActiveDays), streakPill)
			})
		})
		return
	}

	ui.Column(c.Key("dash-act-stack")).Gap(12).Children(func() {
		renderHeatmap()
		ui.Box(c).Height(1).Background(dl.divider)
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				metricBlock("week", i18n.T("本周更新"), fmt.Sprintf(i18n.T("%d 篇"), act.WeekUpdated), "")
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				metricBlock("words", i18n.T("空间字数"), formatCount(act.TotalWords), "")
			})
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				metricBlock("days", i18n.T("活跃天数"), fmt.Sprintf(i18n.T("%d 天"), act.ActiveDays), streakPill)
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 6. Space Note Widget (空间便签)
// ---------------------------------------------------------------------------

func renderNoteWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	dl := dc.dl
	sp := dc.sp
	key := sp.ID + ":" + w.ID
	if a.dashboard.noteDrafts == nil {
		a.dashboard.noteDrafts = make(map[string]string)
	}
	saved := sp.DashboardNote(w.ID)
	val, ok := a.dashboard.noteDrafts[key]
	if !ok {
		val = saved
	}
	area := ui.TextArea(c.Key("note-area:"+w.ID), &val).MinHeight(112).Padding(10, 12).Radius(9).
		FontSize(13).LineHeight(1.55).TextColor(t.Text).
		Background(dl.cardBg).Border(1, dl.cardBorder).
		Placeholder(i18n.T("记录本空间的目标、常用链接或随手备忘…")).Label(i18n.T("空间便签"))
	a.dashboard.noteDrafts[key] = val
	if val != saved {
		if sp.SetDashboardNote(w.ID, val) {
			a.dashboard.noteDirtyAt = c.Now()
			c.After(dashboardNoteSaveLag)
		}
	}
	if !area.Focused() && !a.dashboard.noteDirtyAt.IsZero() {
		a.dashboard.noteDirtyAt = time.Time{}
		a.saveState()
	}
}

// ---------------------------------------------------------------------------
// 7. Quick Actions Widget (快捷入口)
// ---------------------------------------------------------------------------

func renderQuickWidget(a *App, c *ui.Context, dc *dashboardCtx, w space.DashboardWidget, width float32) {
	t := c.Theme()
	sp, dl := dc.sp, dc.dl

	type quickItem struct {
		key   string
		icon  *ui.SVG
		label string
		hint  string
		run   func()
	}
	var items []quickItem
	if sp.IsExternal() {
		items = []quickItem{
			{"ext", iconPlus, i18n.T("打开文件…"), "", a.chooseExternalFiles},
			{"search", iconSearch, i18n.T("命令栏搜索"), a.keyLabel("palette"), a.openPalette},
			{"ask", iconAsk, i18n.T("向当前空间提问"), a.keyLabel("ask"), a.toggleQA},
		}
	} else {
		items = []quickItem{
			{"doc", iconFile, i18n.T("新建文档"), a.keyLabel("new-doc"), func() { a.newDoc("") }},
			{"daily", iconCalendar, i18n.T("今日笔记"), a.keyLabel("daily"), a.openDaily},
			{"board", iconWhiteboard, i18n.T("新建白板"), a.keyLabel("new-board"), func() { a.newWhiteboard("") }},
			{"db", iconDatabase, i18n.T("新建数据库"), a.keyLabel("new-database"), func() { a.newDatabase("") }},
			{"search", iconSearch, i18n.T("命令栏搜索"), a.keyLabel("palette"), a.openPalette},
			{"ask", iconAsk, i18n.T("向当前空间提问"), a.keyLabel("ask"), a.toggleQA},
		}
	}

	cols := 3
	if width < 480 {
		cols = 2
	}
	ui.Column(c.Key("quick-grid")).Gap(8).Children(func() {
		for start := 0; start < len(items); start += cols {
			ui.Row(c.Key(fmt.Sprintf("quick-row-%d", start))).Gap(8).Children(func() {
				for col := 0; col < cols; col++ {
					i := start + col
					if i >= len(items) {
						ui.Box(c).Grow(1).MinWidth(0)
						continue
					}
					it := items[i]
					btn := ui.Row(c.Key("q-" + it.key)).Grow(1).MinWidth(0).Height(42).PaddingX(11).Gap(9).Radius(9).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
						Label(it.label).Background(dl.pillBg)
					if btn.Hovered() {
						btn.Background(dl.pillHover)
					}
					btn.Children(func() {
						ui.Box(c).Size(26, 26).Shrink(0).Radius(7).Center().Background(dl.accentSoft).Children(func() {
							ui.Icon(c, it.icon).FontSize(13.5).TextColor(dl.accent)
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							ui.Text(c, it.label).FontSize(12.5).FontWeight(500).TextColor(t.Text).SingleLine().MinWidth(0)
							if it.hint != "" {
								ui.Text(c, it.hint).FontSize(10.5).TextColor(t.TextMuted).SingleLine().MinWidth(0)
							}
						})
					})
					if btn.Clicked() {
						it.run()
					}
				}
			})
		}
	})
}
