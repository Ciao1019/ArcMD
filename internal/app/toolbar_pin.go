package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var iconToolbarPinned = lucide(`<path d="M12 17v5"/><path fill="currentColor" d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/>`)

func (a *App) toolbarPinned(id string) bool {
	return slices.Contains(a.activeToolbarItems(), id)
}

func (a *App) toggleToolbarPin(id string) {
	items := slices.Clone(a.activeToolbarItems())
	if i := slices.Index(items, id); i >= 0 {
		// A detached window can remove a button while the main window
		// previews an arrangement. Commit only that removal so Cancel
		// discards the preview without undoing the other window's edit.
		if a.toolbarModal.open && a.canEditToolbarItems() {
			saved := slices.Clone(a.prefs.ToolbarItems)
			if j := slices.Index(saved, id); j >= 0 && !a.commitToolbarItems(slices.Delete(saved, j, j+1)) {
				return
			}
		}
		a.setToolbarItems(slices.Delete(items, i, i+1))
	} else {
		a.setToolbarItems(append(items, id))
		a.highlightToolbarAddition(id)
	}
}

// Place the pin beside the menu item, outside its click and submenu handlers.
// Keep it out of the menu's arrow-key sequence. Option-P works on the owning
// row, including the individual width and zoom controls.
func (a *App) toolbarPin(owner ui.Element, id string, pal moreMenuLook, enabled func() bool, position ...s.Attr) {
	hover := hoverState(owner)
	pinned := func() bool { a.watchModel(); return a.toolbarPinned(id) }
	// A touchscreen synthesizes hover before its press. Keep a hidden pin
	// out of the hit test for this contact so a tap still reaches the tile.
	touch := ui.NewSignal(false)
	owner.OnTouch(func(e ui.Touch) {
		switch e.Phase {
		case ui.TouchBegan:
			touch.Set(true)
		case ui.TouchEnded, ui.TouchCanceled:
			touch.Set(false)
		}
	})
	visible := func() bool { return pinned() || !touch.Get() && (hover.Get() || owner.FocusWithin()) }
	name := i18n.T(toolbarPreviewDef(id).label)
	action := func() string {
		if pinned() {
			return i18n.T("从工具栏移除")
		}
		return i18n.T("添加到工具栏")
	}
	label := func() string { return fmt.Sprintf(i18n.T("%s：%s"), action(), name) }
	toggle := func() {
		if enabled() {
			a.toggleToolbarPin(id)
		}
	}
	owner.OnKey(func(e ui.KeyEvent) bool {
		if e.Mods != ui.Alt || e.Key != ui.KeyP {
			return false
		}
		toggle()
		return true
	})
	pin := ui.ButtonBase().Key("pin-"+id).KeepFocus().Label(label).Tooltip(func() string { return action() + "  " + i18n.Keys("⌥P") }).KeyShortcuts(ui.Alt, ui.KeyP).Disabled(func() bool { return !enabled() }).
		Style(s.NoShrink(true), s.Width(22), s.Height(22), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.tileHover)), ui.LiveOpacity(func() float32 {
			if !visible() {
				return 0
			}
			if !enabled() {
				return .42
			}
			return 1
		})).Style(position...)
	// Hit-test the pin on pointer entry, before the owner has received
	// hover. Otherwise the menu underneath opens on the first frame.
	pin.IgnoreInput(func() bool { return touch.Get() && !pinned() }).OnClick(func() {
		if visible() {
			toggle()
		}
	}).Children(func() {
		ui.DynamicOn(pinned, func(on bool) {
			icon, ink := iconPin, pal.Icon
			if on {
				icon, ink = iconToolbarPinned, pal.Accent.Mix(pal.Text, .48)
			}
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(ink))
		})
	})
}

// Highlight only explicit additions. Moving tools and transient states
// don't announce a new toolbar preference.
func (a *App) highlightToolbarAddition(id string) {
	c := a.mainCtx
	if id == prefs.ToolbarSeparator || c == nil || c.Preferences().ReduceMotion || (!a.toolbarModal.open && !a.toolbarPinned(id)) {
		return
	}
	state := &a.toolbarModal
	if state.stopHighlight != nil {
		state.stopHighlight()
	}
	state.highlight = id
	duration := 700 * time.Millisecond
	if state.open {
		duration = 300 * time.Millisecond
	}
	state.stopHighlight = c.After(duration, func() {
		state.highlight = ""
		state.stopHighlight = nil
		a.modelChanged()
	})
	a.modelChanged()
}

func (a *App) toolbarFeedback(el ui.Element, ids ...string) {
	c := ui.Current()
	el.Style(s.When(func() bool {
		a.watchModel()
		id := a.toolbarModal.highlight
		return id != "" && !c.Preferences().ReduceMotion && slices.Contains(ids, id) && a.toolbarPinned(id)
	}, s.Background(s.Palette.Accent.Alpha(.22)), s.Radius(7)))
}
