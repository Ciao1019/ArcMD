package editor

import (
	"fmt"
	"math"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/mindmap"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MindMapStructureOption describes one selectable mind-map structure supplied
// by an enabled ui:mindmap plugin.
type MindMapStructureOption struct {
	ID        string
	Category  string // "mindmap", "logic", "org", "timeline"
	Title     string
	Layout    mindmap.LayoutKind
	NodeShape mindmap.NodeShape
	Connector mindmap.ConnectorStyle
}

// MindMapThemeOption describes one selectable mind-map palette/theme supplied
// by an enabled ui:mindmap plugin.
type MindMapThemeOption struct {
	ID            string
	Name          string
	Mode          string // "auto", "light", "dark"
	MatchSpace    bool
	Theme         *mindmap.Theme
	PreviewBg     mygostyle.Color
	HasPreviewBg  bool
	PreviewRoot   mygostyle.Color
	HasPreviewRt  bool
	PreviewColors []mygostyle.Color
}

// MindMapSpacingOption describes one spacing density option supplied by an
// enabled ui:mindmap plugin.
type MindMapSpacingOption struct {
	ID     string
	Label  string
	ScaleX float32
	ScaleY float32
}

// MindMapStudio holds plugin-contributed native Mind Map Studio extensions.
// When nil, ArcMD renders its minimal built-in mind map without floating popovers.
type MindMapStudio struct {
	PluginID     string
	PluginName   string
	FloatingDock bool
	QuickActions bool

	Structures []MindMapStructureOption
	Themes     []MindMapThemeOption
	Spacings   []MindMapSpacingOption

	ActiveStructure string
	ActiveTheme     string
	ActiveSpacing   string
	Monochrome      bool
	LineWidth       string // "thin", "normal", "thick"
	RememberByDoc   bool

	OnSelectStructure func(id string)
	OnSelectTheme     func(id string)
	OnSelectSpacing   func(id string)
	OnToggleMono      func(on bool)
	OnSelectLineWidth func(id string)
	OnToggleRemember  func(on bool)
	OnResetLayout     func()
}

type studioPopoverKind uint8

const (
	studioPopoverNone studioPopoverKind = iota
	studioPopoverStructure
	studioPopoverTheme
	studioPopoverZoom
)

// SetStudio attaches (or clears) the active plugin-provided Mind Map Studio extension.
func (m *MindMap) SetStudio(st *MindMapStudio) {
	m.studio = st
	if st == nil {
		m.studioPopover = studioPopoverNone
		m.studioQuickOpen = false
	}
	m.refresh()
}

// CloseStudioPopover dismisses any open floating Studio popover.
func (m *MindMap) CloseStudioPopover() bool {
	if m.studioPopover == studioPopoverNone {
		return false
	}
	m.studioPopover = studioPopoverNone
	m.studioQuickOpen = false
	return true
}

func (m *MindMap) activeStudioStructure(bothSides bool) (mindmap.LayoutKind, mindmap.NodeShape, mindmap.ConnectorStyle) {
	if m.studio != nil && len(m.studio.Structures) > 0 {
		for _, st := range m.studio.Structures {
			if st.ID == m.studio.ActiveStructure {
				return st.Layout, st.NodeShape, st.Connector
			}
		}
		first := m.studio.Structures[0]
		return first.Layout, first.NodeShape, first.Connector
	}
	if bothSides {
		return mindmap.LayoutMindMap, mindmap.ShapeDefault, mindmap.ConnectorCurve
	}
	return mindmap.LayoutLogicRight, mindmap.ShapeDefault, mindmap.ConnectorCurve
}

func (m *MindMap) activeStudioTheme() *mindmap.Theme {
	if m.studio == nil || len(m.studio.Themes) == 0 {
		return nil
	}
	for _, th := range m.studio.Themes {
		if th.ID == m.studio.ActiveTheme {
			if th.MatchSpace {
				return nil
			}
			return th.Theme
		}
	}
	return nil
}

func (m *MindMap) activeStudioSpacing() (sx, sy float32) {
	if m.studio == nil || len(m.studio.Spacings) == 0 {
		return 1, 1
	}
	for _, sp := range m.studio.Spacings {
		if sp.ID == m.studio.ActiveSpacing {
			sx, sy = sp.ScaleX, sp.ScaleY
			if sx <= 0 {
				sx = 1
			}
			if sy <= 0 {
				sy = 1
			}
			return sx, sy
		}
	}
	return 1, 1
}

// resolvedMindMapOptions merges plugin-contributed structure, theme and spacing
// settings into mindmap.Options.
func (m *MindMap) resolvedMindMapOptions(base mindmap.Options, bothSides bool) mindmap.Options {
	layout, shape, conn := m.activeStudioStructure(bothSides)
	sx, sy := m.activeStudioSpacing()
	base.BothSides = layout == mindmap.LayoutMindMap
	base.Layout = layout
	base.NodeShape = shape
	base.Connector = conn
	base.SpacingX = sx
	base.SpacingY = sy
	if m.studio != nil {
		base.Monochrome = m.studio.Monochrome
		switch m.studio.LineWidth {
		case "thin":
			base.LineWidth = 0.72
		case "thick":
			base.LineWidth = 1.45
		default:
			base.LineWidth = 1.0
		}
	}
	base.MapTheme = m.activeStudioTheme()
	if m.searchOpen && len(m.searchMatches) > 0 {
		hl := make(map[string]bool, len(m.searchMatches))
		for _, id := range m.searchMatches {
			hl[id] = true
		}
		base.Highlights = hl
	}
	return base
}

// bodyOptions returns an Options copy whose Theme and Page colors match the
// active custom Mind Map theme so rich nodes (lists, paragraphs, code, tables)
// stay legible even when a dark mind-map theme is used on a light window or vice versa.
func (m *MindMap) bodyOptions(o Options) Options {
	mt := m.activeStudioTheme()
	if mt == nil || o.Theme == nil {
		return o
	}
	derived := *o.Theme
	if mt.HasCanvasBg {
		derived.Background = mt.CanvasBg
		lum := 0.299*float32(mt.CanvasBg.R) + 0.587*float32(mt.CanvasBg.G) + 0.114*float32(mt.CanvasBg.B)
		derived.Dark = lum < 128
	}
	if mt.HasSurface {
		derived.Surface = mt.Surface
	}
	if mt.HasBorder {
		derived.Border = mt.Border
	}
	if mt.HasText {
		derived.Text = mt.Text
	}
	if mt.HasTextMuted {
		derived.TextMuted = mt.TextMuted
	}
	if mt.HasAccent {
		derived.Accent = mt.Accent
	}
	o.Theme = &derived
	if mt.HasAccent {
		o.Page.Marker = mt.Accent
	}
	if mt.HasText {
		o.Page.CodeText = mt.Text
		o.Page.InlineText = mt.Text
	}
	if mt.HasTextMuted {
		o.Page.Caption = mt.TextMuted
	}
	if mt.HasBorder {
		o.Page.CodeBorder = mt.Border
		o.Page.TableLine = mt.Border
	}
	return o
}

func studioAccentColor(t *ui.Theme, page Page) mygostyle.Color {
	if page.MenuAccent.A > 0 {
		return page.MenuAccent
	}
	return t.Accent
}

func studioPanelColors(t *ui.Theme, page Page) (bg, border, shadow, cardBg, cardHover mygostyle.Color) {
	if t.Dark {
		bg = t.Background.Mix(t.Text, 0.065).Alpha(0.96)
		border = t.Text.Alpha(0.13)
		shadow = mygostyle.RGBA(0, 0, 0, 0.42)
		cardBg = t.Text.Alpha(0.05)
		cardHover = t.Text.Alpha(0.10)
		return
	}
	bg = t.Background.Alpha(0.96)
	border = t.Text.Alpha(0.10)
	shadow = t.Text.Alpha(0.12)
	cardBg = t.Background
	cardHover = t.Text.Alpha(0.045)
	return
}

// studioOverlay renders the Arc-styled floating right-side dock (zoom %,
// structure picker, theme/palette picker) and its anchored glass popovers.
func (m *MindMap) studioOverlay(t *ui.Theme, page Page, viewItems []mindmap.Item, viewH float32) {
	st := m.studio
	if st == nil {
		return
	}
	if !st.FloatingDock && m.studioPopover == studioPopoverNone {
		return
	}
	accent := studioAccentColor(t, page)
	panelBg, panelBorder, panelShadow, cardBg, cardHover := studioPanelColors(t, page)
	popRight := float32(12)
	popTop := float32(8)

	if st.FloatingDock {
		popRight = 68
		popTop = 12
		// Right-hand floating vertical dock matching the reference layout:
		// [ 100% ] -> [ Structure ] -> [ Palette ]
		dock := ui.Column().Key("map-studio-dock").Style(
			mygostyle.Position(mygostyle.Absolute),
			mygostyle.Right(12),
			mygostyle.Top(12),
			mygostyle.Width(48),
			mygostyle.Padding(4),
			mygostyle.Gap(4),
			mygostyle.Align(mygostyle.Center),
			mygostyle.Background(panelBg),
			mygostyle.BorderWidth(1),
			mygostyle.BorderColor(panelBorder),
			mygostyle.Radius(12),
			mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: panelShadow}),
		)
		dock.Children(func() {
			pct := fmt.Sprintf("%d%%", int(math.Round(float64(m.zoom*100))))
			zoomActive := m.studioPopover == studioPopoverZoom
			zoomBtn := ui.ButtonBase().Key("studio-dock-zoom").Style(
				mygostyle.Width(40),
				mygostyle.Height(34),
				mygostyle.Radius(8),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Justify(mygostyle.Center),
				mygostyle.Cursor(mygostyle.CursorPointer),
			).Label(i18n.T("缩放与视图")).Tooltip(i18n.T("缩放与快捷视图")).KeepFocus()
			if zoomActive {
				zoomBtn.Style(mygostyle.Background(t.Text.Alpha(0.08)))
			} else {
				zoomBtn.Style(mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
			}
			zoomBtn.Children(func() {
				ui.Text(pct).Style(
					mygostyle.FontSize(11.5),
					mygostyle.FontWeight(500),
					mygostyle.TextColor(t.Text.Alpha(0.86)),
					mygostyle.NoWrap(true),
				)
			})
			zoomBtn.OnClick(func() {
				if m.studioPopover == studioPopoverZoom {
					m.studioPopover = studioPopoverNone
				} else {
					m.studioPopover = studioPopoverZoom
				}
				m.refresh()
			})

			dockIconBtn := func(key string, icon *ui.SVG, label string, active bool, toggle studioPopoverKind) {
				b := ui.ButtonBase().Key(key).Style(
					mygostyle.Width(40),
					mygostyle.Height(36),
					mygostyle.Radius(8),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(label).Tooltip(label).KeepFocus()
				icCol := t.Text.Alpha(0.76)
				if active {
					if t.Dark {
						b.Style(mygostyle.Background(accent.Alpha(0.24)))
					} else {
						b.Style(mygostyle.Background(accent.Alpha(0.12)))
					}
					icCol = accent
				} else {
					b.Style(mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
				}
				b.Children(func() {
					ui.Icon(icon).Style(mygostyle.FontSize(17), mygostyle.TextColor(icCol))
				})
				b.OnClick(func() {
					if m.studioPopover == toggle {
						m.studioPopover = studioPopoverNone
					} else {
						m.studioPopover = toggle
					}
					m.refresh()
				})
			}

			if len(st.Structures) > 0 {
				dockIconBtn("studio-dock-structure", iconMapStructure, i18n.T("导图结构"), m.studioPopover == studioPopoverStructure, studioPopoverStructure)
			}
			if len(st.Themes) > 0 || len(st.Spacings) > 0 {
				dockIconBtn("studio-dock-theme", iconPalette, i18n.T("主题配色"), m.studioPopover == studioPopoverTheme, studioPopoverTheme)
			}
			// XMind-style quick node search button
			sb := ui.ButtonBase().Key("studio-dock-search").Style(
				mygostyle.Width(40),
				mygostyle.Height(36),
				mygostyle.Radius(8),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Justify(mygostyle.Center),
				mygostyle.Cursor(mygostyle.CursorPointer),
			).Label(i18n.T("搜索导图节点")).Tooltip(i18n.T("搜索导图节点")).KeepFocus()
			sic := t.Text.Alpha(0.76)
			if m.searchOpen {
				if t.Dark {
					sb.Style(mygostyle.Background(accent.Alpha(0.24)))
				} else {
					sb.Style(mygostyle.Background(accent.Alpha(0.12)))
				}
				sic = accent
			} else {
				sb.Style(mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
			}
			sb.Children(func() {
				ui.Icon(iconSearch).Style(mygostyle.FontSize(16), mygostyle.TextColor(sic))
			})
			sb.OnClick(func() {
				m.toggleSearch()
				m.refresh()
			})
		})
	}

	maxPopH := float32(820)
	if viewH > 120 {
		maxPopH = min(maxPopH, viewH-24)
	}

	switch m.studioPopover {
	case studioPopoverStructure:
		m.studioStructurePopover(t, st, accent, panelBg, panelBorder, panelShadow, cardBg, cardHover, viewItems, popRight, popTop, maxPopH)
	case studioPopoverTheme:
		m.studioThemePopover(t, st, accent, panelBg, panelBorder, panelShadow, cardBg, cardHover, popRight, popTop, maxPopH)
	case studioPopoverZoom:
		m.studioZoomPopover(t, st, accent, panelBg, panelBorder, panelShadow, viewItems, popRight, popTop)
	}
}

func (m *MindMap) studioStructurePopover(
	t *ui.Theme,
	st *MindMapStudio,
	accent, panelBg, panelBorder, panelShadow, cardBg, cardHover mygostyle.Color,
	viewItems []mindmap.Item,
	popRight, popTop, maxPopH float32,
) {
	panel := ui.Column().Key("map-studio-structure-popover").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Right(popRight),
		mygostyle.Top(popTop),
		mygostyle.Width(268),
		mygostyle.MaxHeight(maxPopH),
		mygostyle.Background(panelBg),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(panelBorder),
		mygostyle.Radius(14),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: 0, Color: panelShadow}),
		mygostyle.Overflow(mygostyle.Clip),
	)
	panel.Children(func() {
		// Header: "结构" + "···" quick actions toggle
		ui.Row().Style(
			mygostyle.Padding(12, 12, 8, 14),
			mygostyle.Align(mygostyle.Center),
		).Children(func() {
			ui.Text(i18n.T("结构")).Style(
				mygostyle.Grow(1),
				mygostyle.FontSize(14),
				mygostyle.FontWeight(600),
				mygostyle.TextColor(t.Text),
			)
			if st.QuickActions {
				moreBtn := ui.ButtonBase().Key("studio-structure-more").Style(
					mygostyle.Width(26),
					mygostyle.Height(26),
					mygostyle.Radius(7),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(i18n.T("更多导图快捷操作")).Tooltip(i18n.T("层级展开、间距与布局记忆")).KeepFocus()
				if m.studioQuickOpen {
					moreBtn.Style(mygostyle.Background(accent.Alpha(0.14)))
				} else {
					moreBtn.Style(mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
				}
				moreBtn.Children(func() {
					col := t.TextMuted
					if m.studioQuickOpen {
						col = accent
					}
					ui.Icon(iconMoreHorizontal).Style(mygostyle.FontSize(15), mygostyle.TextColor(col))
				})
				moreBtn.OnClick(func() {
					m.studioQuickOpen = !m.studioQuickOpen
					m.refresh()
				})
			}
		})

		// Optional inline quick-actions drawer toggled by "···"
		if st.QuickActions && m.studioQuickOpen {
			m.studioQuickActionsStrip(t, st, accent, viewItems)
		}

		// Scrollable structure grid organized into the 4 categories from the screenshot
		ui.ScrollView().Key("studio-structure-scroll").Style(
			mygostyle.Grow(1),
			mygostyle.MinHeight(0),
			mygostyle.Overflow(mygostyle.Scroll),
		).Children(func() {
			ui.Column().Style(
				mygostyle.Padding(2, 12, 12, 12),
				mygostyle.Gap(8),
			).Children(func() {
				categories := []struct {
					key   string
					label string
				}{
					{"mindmap", i18n.T("思维导图")},
					{"logic", i18n.T("逻辑图")},
					{"org", i18n.T("组织结构图")},
					{"timeline", i18n.T("时间轴")},
					{"fishbone", i18n.T("鱼骨图")},
					{"tree", i18n.T("树状图")},
				}
				activeID := st.ActiveStructure
				if activeID == "" && len(st.Structures) > 0 {
					activeID = st.Structures[0].ID
				}
				for _, cat := range categories {
					var group []MindMapStructureOption
					for _, opt := range st.Structures {
						if opt.Category == cat.key {
							group = append(group, opt)
						}
					}
					if len(group) == 0 {
						continue
					}
					ui.Column().Key("cat-" + cat.key).Style(mygostyle.Gap(5)).Children(func() {
						ui.Text(cat.label).Style(
							mygostyle.FontSize(11.5),
							mygostyle.FontWeight(500),
							mygostyle.TextColor(t.TextMuted),
							mygostyle.Padding(1, 2, 0, 2),
						)
						for rowStart := 0; rowStart < len(group); rowStart += 3 {
							rowEnd := min(rowStart+3, len(group))
							ui.Row().Key(fmt.Sprintf("cat-%s-row-%d", cat.key, rowStart)).Style(mygostyle.Gap(6)).Children(func() {
								for _, item := range group[rowStart:rowEnd] {
									opt := item
									selected := opt.ID == activeID
									tile := ui.ButtonBase().Key("struct-"+opt.ID).Style(
										mygostyle.Width(76),
										mygostyle.Height(40),
										mygostyle.Radius(8),
										mygostyle.Cursor(mygostyle.CursorPointer),
									).Label(opt.Title).Tooltip(opt.Title).AccessSelected(selected).KeepFocus()
									if selected {
										fill := accent.Alpha(0.11)
										if t.Dark {
											fill = accent.Alpha(0.22)
										}
										tile.Style(
											mygostyle.Background(fill),
											mygostyle.BorderWidth(1.5),
											mygostyle.BorderColor(accent.Alpha(0.92)),
										)
									} else {
										tile.Style(
											mygostyle.Background(cardBg),
											mygostyle.BorderWidth(1),
											mygostyle.BorderColor(t.Border.Alpha(0.65)),
											mygostyle.Hover(
												mygostyle.Background(cardHover),
												mygostyle.BorderColor(t.Text.Alpha(0.20)),
											),
										)
									}
									tile.Draw(func(p *ui.Painter, r ui.Rect) {
										rootCol := t.Text.Alpha(0.84)
										leafCol := t.Text.Alpha(0.26)
										lineCol := t.Text.Alpha(0.58)
										if selected {
											rootCol = accent
											leafCol = accent.Alpha(0.42)
											lineCol = accent.Alpha(0.85)
										}
										mindmap.DrawStructureThumb(p, r, opt.Layout, opt.NodeShape, opt.Connector, rootCol, leafCol, lineCol)
									})
									tile.OnClick(func() {
										if st.OnSelectStructure != nil {
											st.OnSelectStructure(opt.ID)
										}
										m.autoFit = true
										m.fitRequested = true
										m.locatePending = true
										m.refresh()
									})
								}
							})
						}
					})
				}
			})
		})
	})
}

func (m *MindMap) studioQuickActionsStrip(t *ui.Theme, st *MindMapStudio, accent mygostyle.Color, viewItems []mindmap.Item) {
	stripBg := t.Text.Alpha(0.035)
	if t.Dark {
		stripBg = t.Text.Alpha(0.055)
	}
	ui.Column().Key("studio-quick-actions").Style(
		mygostyle.Margin(0, 12, 8, 12),
		mygostyle.Padding(8, 10),
		mygostyle.Gap(8),
		mygostyle.Radius(10),
		mygostyle.Background(stripBg),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(t.Border.Alpha(0.55)),
	).Children(func() {
		// Depth quick buttons: 1层 / 2层 / 3层 / 全部
		ui.Column().Style(mygostyle.Gap(4)).Children(func() {
			ui.Text(i18n.T("展开层级")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))
			ui.Row().Style(mygostyle.Gap(4)).Children(func() {
				depths := []struct {
					label string
					depth int
				}{
					{i18n.T("1层"), 1},
					{i18n.T("2层"), 2},
					{i18n.T("3层"), 3},
					{i18n.T("4层"), 4},
					{i18n.T("全部"), 0},
				}
				for _, d := range depths {
					dd := d
					b := ui.ButtonBase().Key(fmt.Sprintf("quick-depth-%d", dd.depth)).Style(
						mygostyle.Grow(1),
						mygostyle.Height(24),
						mygostyle.Radius(6),
						mygostyle.Align(mygostyle.Center),
						mygostyle.Justify(mygostyle.Center),
						mygostyle.Background(t.Background.Alpha(0.7)),
						mygostyle.BorderWidth(1),
						mygostyle.BorderColor(t.Border.Alpha(0.5)),
						mygostyle.Hover(mygostyle.Background(accent.Alpha(0.12)), mygostyle.BorderColor(accent.Alpha(0.45))),
						mygostyle.Cursor(mygostyle.CursorPointer),
					).Label(dd.label).KeepFocus()
					b.Children(func() {
						ui.Text(dd.label).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.Text))
					})
					b.OnClick(func() {
						m.tree.ShowDepth(viewItems, dd.depth)
						m.locatePending = true
						m.refresh()
					})
				}
			})
		})

		// Spacing quick pills
		if len(st.Spacings) > 0 {
			m.studioSpacingRow(t, st, accent)
		}

		// Quick toggles: 仅看标题 & 按文档记住布局
		ui.Row().Style(mygostyle.Gap(6)).Children(func() {
			togglePill := func(key, label string, on bool, onClick func()) {
				b := ui.ButtonBase().Key(key).Style(
					mygostyle.Grow(1),
					mygostyle.Height(26),
					mygostyle.Padding(0, 6),
					mygostyle.Radius(6),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(label).AccessSelected(on).KeepFocus()
				if on {
					b.Style(mygostyle.Background(accent.Alpha(0.15)), mygostyle.BorderWidth(1), mygostyle.BorderColor(accent.Alpha(0.65)))
				} else {
					b.Style(mygostyle.Background(t.Background.Alpha(0.7)), mygostyle.BorderWidth(1), mygostyle.BorderColor(t.Border.Alpha(0.5)), mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
				}
				b.Children(func() {
					col := t.Text.Alpha(0.84)
					if on {
						col = accent
					}
					ui.Text(label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(col), mygostyle.NoWrap(true))
				})
				b.OnClick(onClick)
			}
			togglePill("quick-headings-only", i18n.T("仅看标题"), m.headingsOnly, func() {
				m.setHeadingsOnly(!m.headingsOnly)
				m.refresh()
			})
			togglePill("quick-remember-doc", i18n.T("记住文档布局"), st.RememberByDoc, func() {
				if st.OnToggleRemember != nil {
					st.OnToggleRemember(!st.RememberByDoc)
				}
				m.refresh()
			})
		})

		ui.Text(i18n.T("快捷键：Tab 子节点 · Enter 同级 · Space 折叠 · Alt+↑↓ 移动")).Style(
			mygostyle.FontSize(10),
			mygostyle.TextColor(t.TextMuted.Alpha(0.85)),
		)
	})
}

func (m *MindMap) studioSpacingRow(t *ui.Theme, st *MindMapStudio, accent mygostyle.Color) {
	ui.Column().Style(mygostyle.Gap(4)).Children(func() {
		ui.Text(i18n.T("节点间距")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))
		ui.Row().Style(mygostyle.Gap(4)).Children(func() {
			for _, sp := range st.Spacings {
				opt := sp
				selected := opt.ID == st.ActiveSpacing || (st.ActiveSpacing == "" && opt.ID == "standard")
				b := ui.ButtonBase().Key("spacing-"+opt.ID).Style(
					mygostyle.Grow(1),
					mygostyle.Height(24),
					mygostyle.Radius(6),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(opt.Label).AccessSelected(selected).KeepFocus()
				if selected {
					b.Style(mygostyle.Background(accent.Alpha(0.16)), mygostyle.BorderWidth(1), mygostyle.BorderColor(accent.Alpha(0.75)))
				} else {
					b.Style(mygostyle.Background(t.Background.Alpha(0.7)), mygostyle.BorderWidth(1), mygostyle.BorderColor(t.Border.Alpha(0.5)), mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
				}
				b.Children(func() {
					col := t.Text.Alpha(0.84)
					if selected {
						col = accent
					}
					ui.Text(opt.Label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(col), mygostyle.NoWrap(true))
				})
				b.OnClick(func() {
					if st.OnSelectSpacing != nil {
						st.OnSelectSpacing(opt.ID)
					}
					m.autoFit = true
					m.fitRequested = true
					m.locatePending = true
					m.refresh()
				})
			}
		})
	})
}

func (m *MindMap) studioThemePopover(
	t *ui.Theme,
	st *MindMapStudio,
	accent, panelBg, panelBorder, panelShadow, cardBg, cardHover mygostyle.Color,
	popRight, popTop, maxPopH float32,
) {
	panel := ui.Column().Key("map-studio-theme-popover").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Right(popRight),
		mygostyle.Top(popTop),
		mygostyle.Width(268),
		mygostyle.MaxHeight(maxPopH),
		mygostyle.Background(panelBg),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(panelBorder),
		mygostyle.Radius(14),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: 0, Color: panelShadow}),
		mygostyle.Overflow(mygostyle.Clip),
	)
	panel.Children(func() {
		ui.Row().Style(mygostyle.Padding(12, 12, 8, 14), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Text(i18n.T("主题配色")).Style(mygostyle.Grow(1), mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))
			if st.OnResetLayout != nil {
				rb := ui.ButtonBase().Key("studio-theme-reset").Style(
					mygostyle.Height(24),
					mygostyle.Padding(0, 7),
					mygostyle.Radius(6),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(i18n.T("恢复默认")).KeepFocus()
				rb.Children(func() {
					ui.Text(i18n.T("恢复默认")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))
				})
				rb.OnClick(func() {
					st.OnResetLayout()
					m.autoFit = true
					m.fitRequested = true
					m.locatePending = true
					m.refresh()
				})
			}
		})

		ui.ScrollView().Key("studio-theme-scroll").Style(
			mygostyle.Grow(1),
			mygostyle.MinHeight(0),
			mygostyle.Overflow(mygostyle.Scroll),
		).Children(func() {
			ui.Column().Style(mygostyle.Padding(2, 12, 14, 12), mygostyle.Gap(10)).Children(func() {
				activeTheme := st.ActiveTheme
				if activeTheme == "" && len(st.Themes) > 0 {
					activeTheme = st.Themes[0].ID
				}
				for rowStart := 0; rowStart < len(st.Themes); rowStart += 2 {
					rowEnd := min(rowStart+2, len(st.Themes))
					ui.Row().Key(fmt.Sprintf("theme-row-%d", rowStart)).Style(mygostyle.Gap(8)).Children(func() {
						for _, item := range st.Themes[rowStart:rowEnd] {
							opt := item
							selected := opt.ID == activeTheme
							card := ui.ButtonBase().Key("theme-"+opt.ID).Style(
								mygostyle.Width(118),
								mygostyle.Padding(6),
								mygostyle.Radius(10),
								mygostyle.Cursor(mygostyle.CursorPointer),
							).Label(opt.Name).Tooltip(opt.Name).AccessSelected(selected).KeepFocus()
							if selected {
								fill := accent.Alpha(0.10)
								if t.Dark {
									fill = accent.Alpha(0.20)
								}
								card.Style(mygostyle.Background(fill), mygostyle.BorderWidth(1.5), mygostyle.BorderColor(accent.Alpha(0.92)))
							} else {
								card.Style(
									mygostyle.Background(cardBg),
									mygostyle.BorderWidth(1),
									mygostyle.BorderColor(t.Border.Alpha(0.65)),
									mygostyle.Hover(mygostyle.Background(cardHover)),
								)
							}
							card.Children(func() {
								ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(5)).Children(func() {
									// Swatch preview bar
									prevBg := t.Background.Mix(t.Text, 0.03)
									if opt.HasPreviewBg {
										prevBg = opt.PreviewBg
									}
									rootSw := accent
									if opt.HasPreviewRt {
										rootSw = opt.PreviewRoot
									}
									swatches := opt.PreviewColors
									ui.Box().Style(
										mygostyle.Width(mygostyle.Fill),
										mygostyle.Height(28),
										mygostyle.Radius(6),
										mygostyle.Background(prevBg),
										mygostyle.BorderWidth(1),
										mygostyle.BorderColor(t.Border.Alpha(0.45)),
									).Draw(func(p *ui.Painter, r ui.Rect) {
										// Draw miniature root pill + branch dots
										p.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 9, W: 22, H: 10}, rootSw, 5)
										cx := r.X + 36
										for i := 0; i < 4; i++ {
											c := accent
											if len(swatches) > 0 {
												c = swatches[i%len(swatches)]
											}
											p.Fill(ui.Rect{X: cx, Y: r.Y + 10, W: 11, H: 8}, c, 4)
											cx += 15
										}
									})
									ui.Text(opt.Name).Style(
										mygostyle.FontSize(11.5),
										mygostyle.FontWeight(500),
										mygostyle.TextColor(t.Text),
										mygostyle.SingleLine(true),
									)
								})
							})
							card.OnClick(func() {
								if st.OnSelectTheme != nil {
									st.OnSelectTheme(opt.ID)
								}
								m.refresh()
							})
						}
					})
				}

				if len(st.Spacings) > 0 {
					ui.Box().Style(mygostyle.Height(1), mygostyle.Background(t.Border.Alpha(0.5)))
					m.studioSpacingRow(t, st, accent)
				}

				// XMind-style branch color mode (Rainbow vs Monochrome) & line width
				ui.Box().Style(mygostyle.Height(1), mygostyle.Background(t.Border.Alpha(0.5)))
				ui.Column().Style(mygostyle.Gap(6)).Children(func() {
					ui.Text(i18n.T("分支配色")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))
					ui.Row().Style(mygostyle.Gap(4)).Children(func() {
						modeBtn := func(key, label string, active bool, mono bool) {
							b := ui.ButtonBase().Key(key).Style(
								mygostyle.Grow(1),
								mygostyle.Height(24),
								mygostyle.Radius(6),
								mygostyle.Align(mygostyle.Center),
								mygostyle.Justify(mygostyle.Center),
								mygostyle.Cursor(mygostyle.CursorPointer),
							).Label(label).AccessSelected(active).KeepFocus()
							if active {
								b.Style(mygostyle.Background(accent.Alpha(0.16)), mygostyle.BorderWidth(1), mygostyle.BorderColor(accent.Alpha(0.75)))
							} else {
								b.Style(mygostyle.Background(t.Background.Alpha(0.7)), mygostyle.BorderWidth(1), mygostyle.BorderColor(t.Border.Alpha(0.5)), mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
							}
							b.Children(func() {
								col := t.Text.Alpha(0.84)
								if active {
									col = accent
								}
								ui.Text(label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(col), mygostyle.NoWrap(true))
							})
							b.OnClick(func() {
								if st.OnToggleMono != nil {
									st.OnToggleMono(mono)
								}
								m.refresh()
							})
						}
						modeBtn("branch-rainbow", i18n.T("彩虹分支"), !st.Monochrome, false)
						modeBtn("branch-mono", i18n.T("统一主色"), st.Monochrome, true)
					})

					ui.Text(i18n.T("连线粗细")).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted))
					ui.Row().Style(mygostyle.Gap(4)).Children(func() {
						activeLW := st.LineWidth
						if activeLW == "" {
							activeLW = "normal"
						}
						for _, opt := range []struct {
							id, label string
						}{
							{"thin", i18n.T("纤细")},
							{"normal", i18n.T("标准")},
							{"thick", i18n.T("加粗")},
						} {
							o := opt
							selected := o.id == activeLW
							b := ui.ButtonBase().Key("lw-"+o.id).Style(
								mygostyle.Grow(1),
								mygostyle.Height(24),
								mygostyle.Radius(6),
								mygostyle.Align(mygostyle.Center),
								mygostyle.Justify(mygostyle.Center),
								mygostyle.Cursor(mygostyle.CursorPointer),
							).Label(o.label).AccessSelected(selected).KeepFocus()
							if selected {
								b.Style(mygostyle.Background(accent.Alpha(0.16)), mygostyle.BorderWidth(1), mygostyle.BorderColor(accent.Alpha(0.75)))
							} else {
								b.Style(mygostyle.Background(t.Background.Alpha(0.7)), mygostyle.BorderWidth(1), mygostyle.BorderColor(t.Border.Alpha(0.5)), mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.06))))
							}
							b.Children(func() {
								col := t.Text.Alpha(0.84)
								if selected {
									col = accent
								}
								ui.Text(o.label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(col), mygostyle.NoWrap(true))
							})
							b.OnClick(func() {
								if st.OnSelectLineWidth != nil {
									st.OnSelectLineWidth(o.id)
								}
								m.refresh()
							})
						}
					})
				})

				if st.QuickActions {
					ui.Box().Style(mygostyle.Height(1), mygostyle.Background(t.Border.Alpha(0.5)))
					memBtn := ui.ButtonBase().Key("theme-remember-doc").Style(
						mygostyle.Width(mygostyle.Fill),
						mygostyle.Height(30),
						mygostyle.Padding(0, 8),
						mygostyle.Radius(8),
						mygostyle.Align(mygostyle.Center),
						mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.05))),
						mygostyle.Cursor(mygostyle.CursorPointer),
					).Label(i18n.T("按文档记住当前布局")).AccessSelected(st.RememberByDoc).KeepFocus()
					memBtn.Children(func() {
						ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
							ui.Text(i18n.T("按文档记住当前布局")).Style(mygostyle.Grow(1), mygostyle.FontSize(12), mygostyle.TextColor(t.Text))
							pillBg := t.Text.Alpha(0.18)
							if st.RememberByDoc {
								pillBg = accent
							}
							ui.Box().Style(mygostyle.Width(28), mygostyle.Height(16), mygostyle.Radius(8), mygostyle.Background(pillBg)).Draw(func(p *ui.Painter, r ui.Rect) {
								kx := r.X + 2
								if st.RememberByDoc {
									kx = r.X + r.W - 14
								}
								p.Fill(ui.Rect{X: kx, Y: r.Y + 2, W: 12, H: 12}, mygostyle.RGB(255, 255, 255), 6)
							})
						})
					})
					memBtn.OnClick(func() {
						if st.OnToggleRemember != nil {
							st.OnToggleRemember(!st.RememberByDoc)
						}
						m.refresh()
					})
				}
			})
		})
	})
}

func (m *MindMap) studioZoomPopover(
	t *ui.Theme,
	st *MindMapStudio,
	accent, panelBg, panelBorder, panelShadow mygostyle.Color,
	viewItems []mindmap.Item,
	popRight, popTop float32,
) {
	panel := ui.Column().Key("map-studio-zoom-popover").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Right(popRight),
		mygostyle.Top(popTop),
		mygostyle.Width(212),
		mygostyle.Padding(10),
		mygostyle.Gap(8),
		mygostyle.Background(panelBg),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(panelBorder),
		mygostyle.Radius(14),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 8, Blur: 28, Spread: 0, Color: panelShadow}),
	)
	panel.Children(func() {
		// Zoom stepper row
		ui.Row().Style(mygostyle.Gap(4), mygostyle.Align(mygostyle.Center)).Children(func() {
			mapControlButton("studio-zoom-out", iconMinusLine, i18n.T("缩小")).OnClick(func() {
				m.zoomAt(m.viewW/2, m.viewH/2, 1/1.2)
				m.refresh()
			})
			pct := fmt.Sprintf("%d%%", int(math.Round(float64(m.zoom*100))))
			resetBtn := ui.ButtonBase().Key("studio-zoom-100").Style(
				mygostyle.Grow(1),
				mygostyle.Height(26),
				mygostyle.Radius(6),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Justify(mygostyle.Center),
				mygostyle.Background(t.Text.Alpha(0.05)),
				mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.09))),
				mygostyle.Cursor(mygostyle.CursorPointer),
			).Label(i18n.T("重置为 100%")).KeepFocus()
			resetBtn.Children(func() {
				ui.Text(pct).Style(mygostyle.FontSize(12), mygostyle.FontWeight(600), mygostyle.TextColor(t.Text))
			})
			resetBtn.OnClick(func() {
				m.autoFit = false
				m.fitRequested = false
				m.zoom = 1
				m.locatePending = true
				m.refresh()
			})
			mapControlButton("studio-zoom-in", iconPlus, i18n.T("放大")).OnClick(func() {
				m.zoomAt(m.viewW/2, m.viewH/2, 1.2)
				m.refresh()
			})
			mapControlButton("studio-zoom-fit", iconMapCenter, i18n.T("居中并适应画布")).OnClick(func() {
				m.CenterAndFit()
				m.refresh()
			})
		})

		ui.Box().Style(mygostyle.Height(1), mygostyle.Background(t.Border.Alpha(0.5)))

		// Depth expansion pills
		ui.Row().Style(mygostyle.Gap(4)).Children(func() {
			for _, d := range []struct {
				label string
				depth int
			}{
				{"L1", 1}, {"L2", 2}, {"L3", 3}, {i18n.T("全部"), 0},
			} {
				dd := d
				b := ui.ButtonBase().Key(fmt.Sprintf("zoom-depth-%d", dd.depth)).Style(
					mygostyle.Grow(1),
					mygostyle.Height(24),
					mygostyle.Radius(6),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Center),
					mygostyle.Background(t.Text.Alpha(0.045)),
					mygostyle.Hover(mygostyle.Background(accent.Alpha(0.14))),
					mygostyle.Cursor(mygostyle.CursorPointer),
				).Label(dd.label).KeepFocus()
				b.Children(func() {
					ui.Text(dd.label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(t.Text))
				})
				b.OnClick(func() {
					m.tree.ShowDepth(viewItems, dd.depth)
					m.locatePending = true
					m.refresh()
				})
			}
		})

		if m.actions.ExportSVG != nil || m.actions.ExportPNG != nil {
			ui.Box().Style(mygostyle.Height(1), mygostyle.Background(t.Border.Alpha(0.5)))
			ui.Row().Style(mygostyle.Gap(6)).Children(func() {
				exportBtn := func(key, label string, fn func()) {
					b := ui.ButtonBase().Key(key).Style(
						mygostyle.Grow(1),
						mygostyle.Height(26),
						mygostyle.Radius(6),
						mygostyle.Align(mygostyle.Center),
						mygostyle.Justify(mygostyle.Center),
						mygostyle.Background(t.Text.Alpha(0.045)),
						mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.09))),
						mygostyle.Cursor(mygostyle.CursorPointer),
					).Label(label).KeepFocus()
					b.Children(func() {
						ui.Text(label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(500), mygostyle.TextColor(t.Text))
					})
					b.OnClick(func() {
						m.studioPopover = studioPopoverNone
						fn()
					})
				}
				if m.actions.ExportSVG != nil {
					exportBtn("studio-export-svg", i18n.T("导出 SVG"), func() { m.actions.ExportSVG(m.focusRoot) })
				}
				if m.actions.ExportPNG != nil {
					exportBtn("studio-export-png", i18n.T("导出 PNG"), func() { m.actions.ExportPNG(m.focusRoot) })
				}
			})
		}
	})
}
