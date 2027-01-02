package app

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep the document under the pointer while its ancestors appear below it.
// Measure the independent flex slot, never the title whose layout we change.
func (a *App) addressOf(anchor, slot ui.Element, reserveDrag func() bool, sp *space.Space, rel string) {
	c := ui.Current()
	title := docName(vault.Title(rel))
	if title == "" {
		title = path.Base(rel)
	}
	icon := a.iconTitle(sp.ID, rel)
	// Allow room for the icon, trigger and a short space name before
	// conceding any of the document title to ellipsis.
	fullWidth := max(float32(210), textWidth(title, 14, 500)+124)
	size := slot.Size()
	compact := func() bool {
		w := size.Get().Width
		if w <= 0 {
			return false
		}
		if reserveDrag() {
			w *= 0.8
		}
		return w < fullWidth
	}
	open := ui.NewSignal(false)
	pinned := false
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(stop)
	closePath := func() {
		stop()
		pinned = false
		open.Set(false)
	}
	ui.Watch(open.Get, func(on, _ bool) {
		if !on {
			stop()
			pinned = false
		}
	})
	hover := func(in bool) {
		stop()
		if pinned {
			return
		}
		if in && !open.Peek() {
			cancel = c.After(220*time.Millisecond, func() {
				if anchor.Valid() && !a.modalBlocksLibraryEsc() {
					open.Set(true)
				}
			})
		} else if !in && open.Peek() {
			cancel = c.After(peekDelay, closePath)
		}
	}
	fullPath := sp.Name + " / " + rel
	if sp.IsExternal() {
		fullPath = sp.ExternalFiles[rel]
	}
	anchor.Value(title).Description(fullPath).OnHover(hover)
	ui.Watch(func() bool { a.watchModel(); return a.modalBlocksLibraryEsc() }, func(on, _ bool) {
		if on {
			closePath()
		}
	})
	t := ui.Untrack(c.Theme)
	choose := func(target string) {
		closePath()
		a.addressJump(c, sp, rel, target)
	}
	// A compact address keeps a direct path trigger, including on touch.
	button := func(key, label string) ui.Element {
		return ui.Row().Key(key).Focusable().KeepFocus().Role(ui.RoleButton).Label(label).
			Style(s.Height(26), s.Radius(a.uiRadius(6)), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverTone)))
	}
	spaceBtn := button("address-space", sp.Name).Hidden(compact).Style(s.MinWidth(0), s.Shrink(1e5))
	spaceBtn.Children(func() {
		ui.Text(sp.Name).Style(s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
	})
	spaceBtn.OnClick(func() { choose("") })
	trigger := button("address-toggle", i18n.T("展开文档路径")).Style(s.Width(20), s.NoShrink(true), s.Justify(s.Center), s.When(open.Get, s.Background(hoverTone)))
	trigger.Children(func() {
		ui.DynamicOn(compact, func(small bool) {
			icon := iconChevronRight
			if small {
				icon = iconEllipsis
			}
			ui.Icon(icon).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
	})
	trigger.OnClick(func() {
		if pinned {
			closePath()
			return
		}
		stop()
		pinned = true
		open.Set(true)
	})
	fileIcon(rel, icon, 16)
	ui.Text(title).Label(i18n.T("命令栏")+" · "+title).Style(s.FontWeight(500), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Key("address-path").Label(i18n.T("完整文档路径")).OnHover(hover).OverlayShortcut(0, ui.KeyEscape, closePath)
		a.addressPath(panel, t, sp, rel, title, icon, compact, choose)
	}, ui.Placement{Side: ui.SideBottom, Offset: 5})
}

type addressPart struct {
	label, target string
}

// External files have flat names. Their host directories are not part of
// the space tree, so expose the real path as a tooltip, not as fake rows.
func (a *App) addressPath(panel ui.Element, t *ui.Theme, sp *space.Space, rel, title, icon string, compact func() bool, choose func(string)) {
	c := ui.Current()
	pg := a.pageStyle(t.Dark)
	pal := editor.GlassMenuLookOf(t, pg)
	editor.StyleGlassMenuPanel(panel, t, pg)
	parts := []addressPart{{sp.Name, ""}}
	if dir := parentDir(rel); dir != "" && !sp.IsExternal() {
		prefix := ""
		for _, folder := range strings.Split(dir, "/") {
			prefix = path.Join(prefix, folder)
			parts = append(parts, addressPart{folder, prefix})
		}
	}
	parts = append(parts, addressPart{title, rel})
	// Long paths use the same vertical list as narrow windows. Each folder
	// stays individually reachable even if the list has to scroll.
	required := float32(14 + 20*(len(parts)-1) + 24)
	for _, part := range parts {
		required += textWidth(part.label, 14, 500) + 20
	}
	vertical := func() bool { return compact() || required > c.Size().Get().Width-32 }
	panel.Style(s.MaxHeight(func() float32 { return max(44, c.Size().Get().Height-68) }), s.Overflow(s.Scroll))
	panel.Children(func() {
		ui.DynamicOn(vertical, func(list bool) {
			group := ui.Row().Style(s.Align(s.Center), s.NoShrink(true))
			if list {
				group.Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Width(func() float32 { return min(232, max(0, c.Size().Get().Width-40)) }))
			}
			group.Children(func() {
				for index, part := range parts {
					if index > 0 && !list {
						ui.Icon(iconChevronRight).Style(s.FontSize(13), s.TextColor(pal.Muted), s.NoShrink(true))
					}
					label := fmt.Sprintf(i18n.T("在侧边栏中定位 %s"), part.label)
					if index == 0 && !sp.IsExternal() {
						label = i18n.T("空间书桌")
					}
					row := ui.Row().Key("crumb:"+part.target).Focusable().KeepFocus().Role(ui.RoleButton).Label(label).
						Style(s.Height(editor.GlassMenuRowHeight), s.Padding(0, 8), s.Gap(6), s.NoShrink(true), s.Align(s.Center), s.Radius(a.uiRadius(editor.GlassMenuRowRadius)), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Highlight)))
					row.Children(func() {
						if part.target == rel {
							fileIcon(rel, icon, 16)
						} else if list {
							glyph := iconFolder
							if index == 0 {
								glyph = iconHome
							}
							ui.Icon(glyph).Style(s.FontSize(16), s.TextColor(pal.Icon), s.NoShrink(true))
						}
						ui.Text(part.label).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(pal.Text), s.MinWidth(0), s.SingleLine(true))
					})
					if part.target == rel {
						tip := rel
						if sp.IsExternal() {
							tip = sp.ExternalFiles[rel]
						}
						row.Tooltip(tip)
					} else if list {
						row.Tooltip(part.label)
					}
					row.OnClick(func() { choose(part.target) })
				}
			})
		})
	})
}

// Locating a folder must not turn it into a selection for Delete or move
// the editor's caret. Favorites already live above every space's tree.
func (a *App) addressJump(c *ui.Context, sp *space.Space, rel, target string) {
	if target == rel && a.state.IsFavorite(sp.ID, rel) {
		a.revealSidebar()
		a.modelChanged()
		return
	}
	if sp != a.state.ActiveSpace() {
		a.switchSpace(sp.ID)
		if sp != a.state.ActiveSpace() {
			return
		}
		if target != "" && a.state.IsFavorite(sp.ID, rel) {
			a.openIn(sp, rel)
		}
	}
	if target == "" && !sp.IsExternal() {
		a.openSpaceHome()
		return
	}
	a.revealSidebar()
	a.clearPicks("")
	if target == "" {
		a.modelChanged()
		return
	}
	dir := target
	if target == rel {
		dir = parentDir(rel)
	}
	if !sp.IsExternal() {
		expanded := len(sp.Expanded)
		collapsed := sp.PinsCollapsed
		for cur := dir; cur != "" && cur != "/"; cur = parentDir(cur) {
			sp.SetExpanded(cur, true)
			if a.isFoldedDBDir(sp, cur) {
				sp.SetExpanded(cur+vault.ExtDatabase, true)
			}
		}
		if inPins(sp, target) {
			sp.PinsCollapsed = false
		}
		if expanded != len(sp.Expanded) || collapsed != sp.PinsCollapsed {
			a.saveState()
		}
	}
	mark := &place{sp.ID, target}
	a.addressHighlight = mark
	a.scrollSidebarTo(sp, target)
	c.After(1200*time.Millisecond, func() {
		if a.addressHighlight == mark {
			a.addressHighlight = nil
			a.modelChanged()
		}
	})
}
