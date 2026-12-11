package app

import (
	"fmt"
	"slices"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A catalog item has no source index. A preview item records its position so
// that two identical separators can be moved and removed independently.
type toolbarDrag struct {
	id   string
	from int
}

// dropToolbarItem inserts at a gap in the original strip. Dropping a preview
// item back on the catalog removes it. A missed or canceled drag never writes.
func (a *App) dropToolbarItem(d toolbarDrag, gap int) bool {
	items := a.activeToolbarItems()
	if !prefs.IsValidToolbarItem(d.id) || gap < -1 || gap > len(items) {
		return false
	}
	next := slices.Clone(items)
	if d.from == -1 {
		if gap == -1 || d.id != prefs.ToolbarSeparator && slices.Contains(items, d.id) {
			return false
		}
	} else {
		if d.from < 0 || d.from >= len(items) || items[d.from] != d.id {
			return false
		}
		next = slices.Delete(next, d.from, d.from+1)
		if d.from < gap {
			gap--
		}
	}
	if gap >= 0 {
		next = slices.Insert(next, gap, d.id)
	}
	if slices.Equal(items, next) {
		return false
	}
	a.setToolbarItems(next)
	return true
}

// toolbarPicker lives only while the dialog is open. The two scroll containers
// stay mounted as their items change so adding tools keeps the catalog in place.
type toolbarPicker struct {
	app           *App
	tools         []ui.Element
	focusNext     int
	separatorTile ui.Element
}

func (a *App) customToolbarView() {
	size := ui.Current().Size()
	width := func() float32 { return min(576, max(0, size.Get().Width-80)) }
	height := func() float32 { return min(592, max(0, size.Get().Height-96)) }
	a.spaceModal("custom-toolbar", &a.toolbarModal.open, func(t *ui.Theme) {
		p := &toolbarPicker{app: a, focusNext: -1}
		ui.Column().Key("custom-toolbar-body").Style(s.Width(width), s.Height(height), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(5)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(i18n.T("自定义工具栏")).Style(s.FontSize(17), s.FontWeight(600), s.Grow(1))
					a.button("toolbar-preset-common", i18n.T("常用写作工具"), sbtnSecondary, false).OnClick(func() {
						a.setToolbarItems(toolbarCommonPreset)
					})
					modelView(a, func() bool { return len(a.activeToolbarItems()) == 0 }, func() {
						a.button("toolbar-clear", i18n.T("清空"), sbtnSecondary, len(a.activeToolbarItems()) == 0).OnClick(func() {
							a.setToolbarItems(nil)
						})
					})
				})
				ui.Text(i18n.T("从下方拖入工具，在预览中拖动排序，拖回下方移除。")).Style(s.FontSize(12), s.TextColor(t.TextMuted))
			})
			p.preview(t)
			p.catalog(t, width)
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				a.button("toolbar-done", i18n.T("完成"), sbtnPrimary, false).OnClick(func() { a.toolbarModal.open = false })
			})
		})
	})
}

func (p *toolbarPicker) preview(t *ui.Theme) {
	a := p.app
	panel := ui.Column().Key("toolbar-active-strip").Style(s.Radius(10), s.Background(t.Text.Alpha(0.04)),
		s.BorderWidth(1), s.BorderColor(t.Text.Alpha(0.09)), s.Padding(8, 10), s.Gap(4))
	// Hit-test the laid-out controls, including their scroll offset and the
	// narrower dividers. The trailing blank area also accepts a drop.
	gapAt := func(x float32) int {
		for i, el := range p.tools {
			if x < el.Bounds().Center().X {
				return i
			}
		}
		return len(p.tools)
	}
	var strip ui.Element
	var over bool
	var pointerX float32
	panel.OnDragMove(func(_ toolbarDrag, at ui.Point) {
		over, pointerX = true, at.X
		strip.Repaint()
	}).OnDragOver(func(_ toolbarDrag, in bool) {
		if !in {
			over = false
			strip.Repaint()
		}
	}).OnDrop(func(d toolbarDrag, at ui.Point) { a.dropToolbarItem(d, gapAt(at.X)) })
	panel.Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(i18n.T("工具栏预览")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(t.TextMuted), s.Grow(1))
			ui.Text(func() string {
				a.watchModel()
				return fmt.Sprintf(i18n.T("已启用 %d 项"), len(a.activeToolbarItems()))
			}).Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
		})
		strip = ui.ScrollView().Key("toolbar-preview").Role(ui.RoleToolbar).Label(i18n.T("工具栏预览")).
			Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Align(s.Center), s.Height(40), s.MinWidth(0), s.Padding(0, 4), s.Gap(toolbarGap))
		strip.Children(func() {
			modelView(a, func() uint64 { return a.optionsRevision }, func() {
				items := a.activeToolbarItems()
				p.tools = make([]ui.Element, 0, len(items))
				if len(items) == 0 {
					ui.Text(i18n.T("将工具或分隔符拖到这里")).Style(s.FontSize(12.5), s.TextColor(t.TextMuted))
					return
				}
				dividers := 0
				for i, id := range items {
					def := toolbarItemByID[id]
					key, label := id, i18n.T(def.label)
					if id == prefs.ToolbarSeparator {
						dividers++
						key = fmt.Sprintf("divider-%d", dividers)
						label = fmt.Sprintf(i18n.T("工具栏分隔符 %d"), dividers)
					}
					tip := i18n.T("拖动排序，或按左右方向键移动、Delete 移除")
					btn := toolbarControl(t, def, "preview:"+key, label, false).
						Role(ui.RoleButton).Focusable().Label(fmt.Sprintf(i18n.T("%s（工具栏预览）"), label)).Description(tip).Tooltip(label+"\n"+tip).
						Style(s.Radius(8), s.Cursor(s.CursorGrab), s.Hover(s.Background(hoverFill(t))))
					d := toolbarDrag{id: id, from: i}
					btn.Drag(d).OnKey(func(e ui.KeyEvent) bool {
						if e.Mods != 0 {
							return false
						}
						switch e.Key {
						case ui.KeyLeft:
							if i > 0 {
								p.keyboardDrop(d, i-1, i-1)
							}
						case ui.KeyRight:
							if i+1 < len(items) {
								p.keyboardDrop(d, i+2, i+1)
							}
						case ui.KeyDelete, ui.KeyBackspace:
							p.keyboardDrop(d, -1, min(i, len(items)-2))
						default:
							return false
						}
						return true
					})
					p.tools = append(p.tools, btn)
					if p.focusNext == i {
						btn.AutoFocus()
						p.focusNext = -1
					}
				}
			})
		})
		strip.DrawOver(func(paint *ui.Painter, r ui.Rect) {
			if !over {
				return
			}
			x := float32(4)
			gap := gapAt(pointerX)
			if gap < len(p.tools) {
				x = p.tools[gap].LayoutBounds().X - strip.LayoutBounds().X - toolbarGap/2
			} else if gap > 0 {
				last := p.tools[gap-1].LayoutBounds()
				x = last.X + last.W - strip.LayoutBounds().X + toolbarGap/2
			}
			paint.Fill(ui.Rect{X: r.X + max(1, min(x, r.W-2)) - 1, Y: r.Y + (r.H-22)/2, W: 2, H: 22}, t.Accent, 1)
		})
	})
}

func (p *toolbarPicker) keyboardDrop(d toolbarDrag, gap, focus int) {
	if p.app.dropToolbarItem(d, gap) {
		if focus >= 0 {
			p.focusNext = focus
		} else {
			p.separatorTile.Focus()
		}
	} else if focus >= 0 && focus < len(p.tools) {
		p.tools[focus].Focus()
	}
}

func (p *toolbarPicker) catalog(t *ui.Theme, width func() float32) {
	catalog := ui.ScrollView().Key("toolbar-catalog").Label(i18n.T("可用工具")).
		Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(2))
	catalog.OnDrop(func(d toolbarDrag, _ ui.Point) {
		if d.from >= 0 {
			p.app.dropToolbarItem(d, -1)
		}
	}).OnDragOver(func(d toolbarDrag, in bool) {
		if in && d.from >= 0 {
			catalog.DrawOver(func(paint *ui.Painter, r ui.Rect) { paint.Border(r, t.Accent, 1.5, 8) })
		} else {
			catalog.DrawOver(nil)
		}
	})
	catalog.Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(i18n.T("布局")).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(t.TextMuted))
			ui.Row().Style(s.Width(140)).Children(func() { p.tile(t, toolbarItemByID[prefs.ToolbarSeparator]) })
			ui.Text(i18n.T("可重复添加")).Style(s.FontSize(11.5), s.TextColor(t.TextMuted))
		})
		ui.DynamicOn(func() int {
			if width() < 460 {
				return 2
			}
			return 4
		}, func(cols int) {
			for _, group := range toolbarGroups {
				var defs []toolbarItemDef
				for _, def := range toolbarItemDefs {
					if def.group == group {
						defs = append(defs, def)
					}
				}
				ui.Column().Key("group:" + group).Style(s.Gap(6)).Children(func() {
					ui.Text(i18n.T(group)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(t.TextMuted))
					for start := 0; start < len(defs); start += cols {
						row := defs[start:min(start+cols, len(defs))]
						ui.Row().Key(row[0].id).Style(s.Gap(8)).Children(func() {
							for _, def := range row {
								p.tile(t, def)
							}
							for n := len(row); n < cols; n++ {
								ui.Box().Style(s.Basis(0), s.Grow(1))
							}
						})
					}
				})
			}
		})
	})
}

func (p *toolbarPicker) tile(t *ui.Theme, def toolbarItemDef) {
	a := p.app
	isSeparator := def.id == prefs.ToolbarSeparator
	enabled := func() bool { return isSeparator || !slices.Contains(a.activeToolbarItems(), def.id) }
	modelView(a, enabled, func() {
		label, added := i18n.T(def.label), !enabled()
		hint := i18n.T("拖入预览，或按 Enter 添加")
		tile := ui.Row().Key("catalog:"+def.id).Role(ui.RoleButton).Focusable().Label(label).Description(hint).
			Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0, 9), s.Gap(7), s.Radius(8), s.Align(s.Center), s.BorderWidth(1))
		ink := t.Text.Alpha(0.72)
		if added {
			ink = t.Accent
			tile.Disabled(true).Description(i18n.T("已启用")).Style(s.Background(t.Accent.Alpha(0.10)), s.BorderColor(t.Accent.Alpha(0.32)))
		} else {
			d := toolbarDrag{id: def.id, from: -1}
			tile.Tooltip(i18n.T(def.tip)+"\n"+hint).Style(s.Cursor(s.CursorGrab), s.Background(t.Text.Alpha(0.035)),
				s.BorderColor(t.Text.Alpha(0.08)), s.Hover(s.Background(hoverFill(t)))).Drag(d).
				OnKey(func(e ui.KeyEvent) bool {
					if e.Mods != 0 || e.Key != ui.KeyEnter && e.Key != ui.KeySpace {
						return false
					}
					end := len(a.activeToolbarItems())
					p.keyboardDrop(d, end, end)
					return true
				})
		}
		tile.Children(func() {
			if isSeparator {
				ui.Box().Style(s.Width(15), s.Align(s.Center)).Children(func() { toolbarDividerLine(t) })
			} else {
				ui.Icon(def.icon).Style(s.FontSize(15), s.TextColor(ink))
			}
			ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			if added {
				ui.Icon(iconCheck).Style(s.FontSize(13), s.TextColor(t.Accent))
			}
		})
		if isSeparator {
			p.separatorTile = tile
		}
	})
}
