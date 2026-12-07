package dbview

import (
	"github.com/Ciao1019/ArcMD/internal/uimenu"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SetMenuAccent sets the highlight shared by the host's and database's menus.
func SetMenuAccent(c s.Color) { menuAccent = c }

var menuAccent s.Color

func dbGlassMenuBtnOptions(base ...ui.PopoverMenuButtonOptions) ui.PopoverMenuButtonOptions {
	var out ui.PopoverMenuButtonOptions
	if len(base) != 0 {
		out = base[0]
	}
	out.Panel = uimenu.Panel(ui.Current().Theme())
	out.Item = s.Of(s.Height(30), s.Radius(8), s.Padding(0, 10))
	return out
}

func dbMenuItemContent(icon *ui.SVG, label string, danger bool) func(ui.MenuItemContent) {
	return func(mc ui.MenuItemContent) {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(9), s.MinWidth(0), s.MinHeight(22))
		if danger || menuAccent.IsSet() {
			row.Style(s.Dynamic(func() s.Attr {
				if !mc.Highlighted.Get() || mc.Disabled {
					return s.Attr{}
				}
				color := menuAccent
				if danger {
					color = s.RGB(220, 38, 38)
				}
				return s.Of(s.Background(color), s.Radius(6), s.TextColor(s.Palette.AccentText))
			}))
		}
		row.Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.FontSize(14.5), s.NoShrink(true))
			} else {
				ui.Box().Style(s.Width(14.5), s.Height(14.5), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(13), s.SingleLine(true), s.MinWidth(0))
		})
	}
}

func dbMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return m.Item(label).Content(dbMenuItemContent(icon, label, false))
}

func dbDangerMenuItem(m *ui.Menu, icon *ui.SVG, label string) *ui.MenuItem {
	return m.Item(label).Danger().Content(dbMenuItemContent(icon, label, true))
}

func dbSubmenuItem(m *ui.Menu, icon *ui.SVG, label string, build func(*ui.Menu)) *ui.MenuItem {
	return m.Submenu(label, build).Content(dbMenuItemContent(icon, label, false))
}

func dbColorMenuItem(m *ui.Menu, dark bool, colorName string) *ui.MenuItem {
	label := colorLabel(colorName)
	return m.Item(label).Content(func(mc ui.MenuItemContent) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0)).Children(func() {
			dot := ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.NoShrink(true))
			border, normal, highlighted := float32(.75), float32(.18), float32(.55)
			if colorName == "default" {
				border, normal, highlighted = 1.25, .45, .80
			} else {
				dot.Style(s.Background(StatusDotColor(dark, colorName)))
			}
			dot.Style(s.BorderWidth(border), s.BorderColor(func() s.Color {
				if mc.Highlighted.Get() {
					return s.Palette.AccentText.Alpha(highlighted)
				}
				return s.Palette.Text.Alpha(normal)
			}))
			ui.Text(label).Style(s.FontSize(13), s.SingleLine(true), s.MinWidth(0))
		})
	})
}

// columnMenu draws the property menu using the same rows for a secondary
// click on the header and a press on the column's menu button.
type columnMenu struct {
	parts  *ui.MenuParts
	panel  ui.Element
	pal    Palette
	rows   []ui.Element
	colors []s.Color
}

func columnMenuPopup(parts *ui.MenuParts, pal Palette, build func(*columnMenu), place ...ui.Placement) {
	parts.Popup(func(panel ui.Element) {
		m := &columnMenu{parts: parts, panel: panel, pal: pal}
		pill := new(dbMenuPillState)
		panel.Style(uimenu.Panel(ui.Current().Theme())).Draw(func(p *ui.Painter, r ui.Rect) {
			target := dbMenuPillTarget{}
			for i, row := range m.rows {
				if row.Focused() {
					rb := row.Bounds()
					rb.X -= r.X
					rb.Y -= r.Y
					target = dbMenuPillTarget{active: true, rowID: i, rect: rb, color: m.colors[i], radius: 8}
					break
				}
			}
			paintDBMenuPill(p, r, 14, pill, target)
		})
		build(m)
	}, place...)
}

func (m *columnMenu) separator() {
	m.parts.Separator().Style(s.Height(1), s.Margin(3, 6), s.Background(m.pal.Border))
}
func (m *columnMenu) row(el ui.Element, icon *ui.SVG, label string, danger, sub, checked bool) ui.Element {
	accent := menuAccent
	if !accent.IsSet() {
		accent = m.pal.Accent
	}
	ink := m.pal.Text
	if danger {
		accent = s.RGB(220, 38, 38)
		ink = m.pal.Danger
	}
	if ui.Current().Preferences().ReduceMotion {
		el.Style(s.Hover(s.Background(accent), s.TextColor(m.pal.AccentText)), s.Focused(s.Background(accent)))
	}
	m.rows = append(m.rows, el)
	m.colors = append(m.colors, accent)
	el.Label(label).Style(s.Height(30), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.Gap(9), s.Cursor(s.CursorPointer),
		s.TextColor(ink), s.Focused(s.TextColor(m.pal.AccentText))).OnFocus(func(bool) { m.panel.Repaint() })
	el.Children(func() {
		ui.Icon(icon).Style(s.FontSize(14.5), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(13), s.SingleLine(true), s.Grow(1))
		if sub {
			ui.Icon(iconChevronRight).Style(s.FontSize(13))
		} else if checked {
			ui.Icon(iconCheck).Style(s.FontSize(13))
		}
	})
	return el
}
func (m *columnMenu) item(icon *ui.SVG, label string, checked ...bool) ui.Element {
	on := len(checked) > 0 && checked[0]
	return m.row(m.parts.Item().Checked(on), icon, label, false, false, on)
}
func (m *columnMenu) dangerItem(icon *ui.SVG, label string) ui.Element {
	return m.row(m.parts.Item(), icon, label, true, false, false)
}
func (m *columnMenu) submenu(icon *ui.SVG, label string, build func(*columnMenu)) {
	sub := m.parts.Submenu()
	m.row(sub.Trigger, icon, label, false, true, false)
	// The trigger ends 7 DIPs inside the panel. Leave 4 DIPs of visible space.
	columnMenuPopup(sub, m.pal, build, ui.Placement{Side: ui.SideRight, Offset: 11, EdgeMargin: 15})
}
