package app

import (
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/uimenu"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) glassMenuOpts() style.Attr {
	c := ui.Current()
	t := c.Theme()
	return editor.GlassPopoverMenuOptions(t, a.pageStyle(t.Dark))
}

func (a *App) glassMenuBtnOpts(base ...ui.PopoverMenuButtonOptions) ui.PopoverMenuButtonOptions {
	c := ui.Current()
	t := c.Theme()
	return editor.GlassPopoverMenuButtonOptions(t, a.pageStyle(t.Dark), base...)
}

func (a *App) contextMenu(el ui.Element, build func(*editor.PopupMenu)) ui.Element {
	panel := a.glassMenuOpts()
	return editor.GlassContextMenu(el, panel, func() style.Color { return accentFill(a.look) }, build)
}

func (a *App) menuButton(el ui.Element, build func(*editor.PopupMenu), base ...ui.PopoverMenuButtonOptions) ui.Element {
	return el.PopoverMenuButton(editor.NativeMenu(build), a.glassMenuBtnOpts(base...))
}

func menuItem(m *editor.PopupMenu, icon *ui.SVG, label string) *editor.PopupItem {
	return editor.GlassMenuItem(m, icon, label)
}

func menuCheckItem(m *editor.PopupMenu, icon *ui.SVG, label string, checked bool) *editor.PopupItem {
	return editor.GlassCheckMenuItem(m, icon, label, checked)
}

// menuChoiceItem is a text-only item with a trailing check while checked,
// for menus whose items have no icons.
func menuChoiceItem(m *editor.PopupMenu, label string, checked bool) *editor.PopupItem {
	return editor.GlassChoiceItem(m, label, checked)
}

func menuDangerItem(m *editor.PopupMenu, icon *ui.SVG, label string) *editor.PopupItem {
	return editor.GlassDangerMenuItem(m, icon, label)
}

func submenuItem(m *editor.PopupMenu, icon *ui.SVG, label string, build func(*editor.PopupMenu)) *editor.PopupItem {
	return editor.GlassSubmenuItem(m, icon, label, build)
}

func (a *App) glassInput(el ui.Element) ui.Element {
	c := ui.Current()
	t := c.Theme()
	return editor.GlassTextInput(el, t, a.pageStyle(t.Dark))
}

func (a *App) textInput(value *string) *ui.TextInputElement {
	draft := ui.NewSignal(*value)
	ui.Watch(func() string { a.watchModel(); return *value }, func(text, _ string) { draft.Set(text) })
	return uimenu.BoundTextInput(draft).OnChange(func() { *value = draft.Peek(); a.modelChanged() })
}

func (a *App) textArea(value *string) *ui.TextAreaElement {
	draft := ui.NewSignal(*value)
	ui.Watch(func() string { a.watchModel(); return *value }, func(text, _ string) { draft.Set(text) })
	return uimenu.BoundTextArea(draft).OnChange(func() { *value = draft.Peek(); a.modelChanged() })
}

func glassTextInput(value *string) *ui.TextInputElement {
	return uimenu.TextInput(value)
}
