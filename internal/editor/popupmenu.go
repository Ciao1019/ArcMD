package editor

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PopupMenu holds an ArcMD menu's commands independently of their trigger.
// MenuBase owns pointer tracking, focus, dismissal and keyboard navigation.
type PopupMenu struct{ items []*PopupItem }

// PopupItem configures a command or the trigger of a submenu.
type PopupItem struct {
	label, subtitle, trailing            string
	checked, disabled, danger, separator bool
	checkable                            bool
	mods                                 ui.Modifiers
	key                                  ui.Key
	click                                func()
	content                              func(ui.MenuItemContent)
	sub                                  *PopupMenu
}

func (m *PopupMenu) Item(label string) *PopupItem {
	it := &PopupItem{label: label}
	m.items = append(m.items, it)
	return it
}
func (m *PopupMenu) Separator() { m.Item("").separator = true }
func (m *PopupMenu) Submenu(label string, build func(*PopupMenu)) *PopupItem {
	it := m.Item(label)
	it.sub = &PopupMenu{}
	build(it.sub)
	return it
}
func (it *PopupItem) OnClick(fn func()) *PopupItem { it.click = fn; return it }
func (it *PopupItem) Disabled(v bool) *PopupItem   { it.disabled = v; return it }
func (it *PopupItem) Checked(v bool) *PopupItem    { it.checkable, it.checked = true, v; return it }
func (it *PopupItem) Danger() *PopupItem           { it.danger = true; return it }
func (it *PopupItem) Subtitle(v string) *PopupItem { it.subtitle = v; return it }
func (it *PopupItem) Trailing(v string) *PopupItem { it.trailing = v; return it }
func (it *PopupItem) Shortcut(mods ui.Modifiers, key ui.Key) *PopupItem {
	it.mods, it.key = mods, key
	return it
}
func (it *PopupItem) Content(fn func(ui.MenuItemContent)) *PopupItem { it.content = fn; return it }

// NativeMenu renders commands through MyGo's standard menu-button presenter.
func NativeMenu(build func(*PopupMenu)) func(*ui.Menu) {
	return func(native *ui.Menu) {
		m := &PopupMenu{}
		build(m)
		m.native(native)
	}
}
func (m *PopupMenu) native(dst *ui.Menu) {
	for _, it := range m.items {
		if it.separator {
			dst.Separator()
			continue
		}
		var row *ui.MenuItem
		if it.sub != nil {
			row = dst.Submenu(it.label, it.sub.native)
		} else {
			row = dst.Item(it.label)
		}
		row.Disabled(it.disabled).Subtitle(it.subtitle).Trailing(it.trailing).OnClick(it.click)
		if it.key != 0 {
			row.Shortcut(it.mods, it.key)
		}
		if it.checkable {
			row.Checked(it.checked)
		}
		if it.danger {
			row.Danger()
		}
		if it.content != nil {
			row.Content(it.content)
		}
	}
}

// GlassPopup installs ArcMD's glass panel in a native menu or submenu.
func GlassPopup(parts *ui.MenuParts, opts ui.PopoverMenuButtonOptions, accent func() s.Color, build func(*PopupMenu)) {
	parts.Popup(func(panel ui.Element) {
		m := &PopupMenu{}
		build(m)
		m.drawPanel(parts, panel, opts, accent(), false)
	}, opts.Placement)
}

// GlassContextMenu opens a glass menu at the pointer or the focused target.
func GlassContextMenu(target ui.Element, panelStyle s.Attr, accent func() s.Color, build func(*PopupMenu)) ui.Element {
	menu := ui.ContextMenuBase(target, ui.NewSignal(false))
	GlassPopup(menu, ui.PopoverMenuButtonOptions{Panel: panelStyle}, accent, build)
	return target
}

func (m *PopupMenu) drawPanel(parts *ui.MenuParts, panel ui.Element, opts ui.PopoverMenuButtonOptions, accent s.Color, nested bool) {
	t := ui.Current().Theme()
	if !accent.IsSet() {
		accent = t.Accent
	}
	panel.Style(opts.Panel, s.Overflow(s.Scroll))
	pill := NewGlassMenuPanel(panel, GlassMenuRadius)
	panel.Draw(func(p *ui.Painter, r ui.Rect) { pill.Paint(p, r, accent) })
	for _, it := range m.items {
		if it.separator {
			parts.Separator().Style(s.Height(1), s.NoShrink(true), s.Margin(3, 6), s.Background(t.Border))
			continue
		}
		var row ui.Element
		if it.sub != nil {
			sub := parts.Submenu()
			row = sub.Trigger
			if nested {
				direction := ui.Current().Direction()
				ui.Effect(func() {
					if panel.AttachedPlacement().Side == ui.SideLeft {
						row.Direction(ui.RightToLeft)
					} else {
						row.Direction(direction)
					}
				})
			}
			sub.Popup(func(panel ui.Element) { it.sub.drawPanel(sub, panel, opts, accent, true) }, ui.Placement{Side: ui.SideRight, Offset: 11})
		} else {
			if it.checkable {
				row = parts.CheckItem(ui.NewSignal(it.checked))
			} else {
				row = parts.Item()
			}
			if it.click != nil {
				row.OnClick(it.click)
			}
		}
		row.Label(it.label).Disabled(it.disabled).FocusRing(false).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.MinHeight(GlassMenuRowHeight), s.NoShrink(true), s.Padding(0, 10), s.Gap(6), s.Radius(GlassMenuRowRadius), opts.Item)
		if it.subtitle != "" || it.trailing != "" {
			row.Description(strings.Trim(it.subtitle+"\n"+it.trailing, "\n"))
		}
		if it.key != 0 {
			row.KeyShortcuts(it.mods, it.key)
		}
		ink := t.Text
		active := accent
		if it.danger {
			ink = t.Danger
			active = glassMenuColors(t, Page{}).dangerFill
		}
		if it.disabled {
			ink = t.TextMuted
		} else {
			pill.Bind(row, active, GlassMenuRowRadius)
		}
		highlighted := ui.NewMemo(func() bool { return !it.disabled && row.Focused() })
		row.Style(s.TextColor(ink), s.When(highlighted.Get, s.TextColor(t.AccentText)))
		row.Children(func() {
			ui.Column().Direction(ui.Current().Direction()).Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				if it.content != nil {
					it.content(ui.MenuItemContent{Highlighted: highlighted, Disabled: it.disabled})
				} else {
					ui.Text(it.label).Style(s.FontSize(13))
				}
				if it.subtitle != "" {
					ui.Text(it.subtitle).Style(s.FontSize(11))
				}
			})
			if it.trailing != "" {
				ui.Text(it.trailing).Style(s.FontSize(11))
			}
			if it.checked {
				ui.Icon(iconCheck).Style(s.FontSize(13.5), s.NoShrink(true))
			}
			if it.key != 0 {
				ui.Text(ui.ShortcutText(it.mods, it.key)).Style(s.FontSize(11))
			}
			if it.sub != nil {
				ui.Icon(iconChevronRight).Style(s.FontSize(13))
			}
		})
	}
}
