package editor

import (
	"fmt"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/uimenu"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// handleXMindNodeKey implements XMind-style keyboard workflows when a mind map
// node has focus:
//   - Tab: add child node
//   - Enter: add sibling node (or child when on root)
//   - Delete / Backspace: delete branch (non-root)
//   - Alt+Up / Alt+Down: move branch up / down among siblings
//   - Ctrl/Cmd+F: open floating node search bar
func (m *MindMap) handleXMindNodeKey(e *Editor, nodeID string, ev ui.KeyEvent) bool {
	if nodeID == "" {
		return false
	}
	if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 && ev.Key == ui.KeyF {
		m.openSearch()
		m.refresh()
		return true
	}
	if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
		switch ev.Key {
		case ui.Key0:
			m.SetZoom(1)
			return true
		case ui.KeyEqual:
			m.zoomAt(m.viewW/2, m.viewH/2, 1.2)
			m.refresh()
			return true
		case ui.KeyMinus:
			m.zoomAt(m.viewW/2, m.viewH/2, 1/1.2)
			m.refresh()
			return true
		}
		return false
	}
	if e == nil || e.ReadOnly {
		return false
	}
	isRoot := nodeID == m.title.ID || nodeID == m.focusRoot
	switch {
	case ev.Mods == 0 && ev.Key == ui.KeyTab:
		if m.addChildNode(e, nodeID, "auto") {
			m.refresh()
			return true
		}
	case ev.Mods == 0 && ev.Key == ui.KeyEnter:
		if isRoot {
			if m.addChildNode(e, nodeID, "auto") {
				m.refresh()
				return true
			}
		} else if m.addSiblingNode(e, nodeID) {
			m.refresh()
			return true
		}
	case ev.Mods == 0 && (ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace):
		if !isRoot && m.deleteBranch(e, nodeID) {
			m.refresh()
			return true
		}
	case ev.Mods == ui.Alt && ev.Key == ui.KeyUp:
		if !isRoot && m.moveBranch(e, nodeID, -1) {
			m.refresh()
			return true
		}
	case ev.Mods == ui.Alt && ev.Key == ui.KeyDown:
		if !isRoot && m.moveBranch(e, nodeID, 1) {
			m.refresh()
			return true
		}
	}
	return false
}

func (m *MindMap) openSearch() {
	m.searchOpen = true
	m.recomputeSearchMatches()
}

func (m *MindMap) closeSearch() {
	m.searchOpen = false
	m.searchMatches = nil
	m.searchCursor = 0
}

func (m *MindMap) toggleSearch() {
	if m.searchOpen {
		m.closeSearch()
	} else {
		m.openSearch()
	}
}

func (m *MindMap) recomputeSearchMatches() {
	q := strings.ToLower(strings.TrimSpace(m.searchQuery))
	m.searchMatches = m.searchMatches[:0]
	if q == "" {
		m.searchCursor = 0
		return
	}
	if strings.Contains(strings.ToLower(m.title.Text), q) {
		m.searchMatches = append(m.searchMatches, m.title.ID)
	}
	for _, it := range m.items {
		if strings.Contains(strings.ToLower(it.Text), q) {
			m.searchMatches = append(m.searchMatches, it.ID)
		}
	}
	if m.searchCursor >= len(m.searchMatches) {
		m.searchCursor = 0
	}
}

func (m *MindMap) jumpSearchMatch(e *Editor, delta int) {
	if len(m.searchMatches) == 0 {
		return
	}
	n := len(m.searchMatches)
	m.searchCursor = ((m.searchCursor+delta)%n + n) % n
	target := m.searchMatches[m.searchCursor]
	m.selected = target
	m.locatePending = true
	m.tree.SetFolded(target, false)
	if e != nil {
		e.ScrollToBlock(target)
		e.flashBlock(target)
	}
	m.refresh()
}

// studioSearchOverlay renders an XMind-style floating node search bar at the
// top-left of the mind map canvas.
func (m *MindMap) studioSearchOverlay(t *ui.Theme, page Page, e *Editor) {
	if !m.searchOpen {
		return
	}
	panelBg, panelBorder, panelShadow, _, _ := studioPanelColors(t, page)
	bar := ui.Row().Key("map-studio-search-bar").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Left(12),
		mygostyle.Top(12),
		mygostyle.Width(264),
		mygostyle.Height(36),
		mygostyle.Padding(0, 6, 0, 10),
		mygostyle.Gap(4),
		mygostyle.Align(mygostyle.Center),
		mygostyle.Background(panelBg),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(panelBorder),
		mygostyle.Radius(11),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: 0, Color: panelShadow}),
	)
	bar.Children(func() {
		ui.Icon(iconSearch).Style(mygostyle.FontSize(13), mygostyle.TextColor(t.TextMuted), mygostyle.NoShrink(true))
		query := ui.NewSignal(m.searchQuery)
		inp := uimenu.BoundTextInput(query).Placeholder(i18n.T("搜索导图节点…"))
		inp.Label(i18n.T("搜索导图节点"))
		inp.Style(
			mygostyle.Grow(1),
			mygostyle.MinWidth(0),
			mygostyle.FontSize(12.5),
			mygostyle.TextColor(t.Text),
			mygostyle.Background(mygostyle.Transparent),
			mygostyle.BorderWidth(0),
			mygostyle.Padding(0),
		).AutoFocus()
		inp.OnChange(func() {
			m.searchQuery = query.Peek()
			m.searchCursor = 0
			m.recomputeSearchMatches()
			if len(m.searchMatches) > 0 {
				m.selected = m.searchMatches[0]
				m.locatePending = true
			}
			m.refresh()
		})
		inp.OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEscape && k.Mods == 0:
				m.closeSearch()
				m.refresh()
				return true
			case k.Key == ui.KeyEnter && k.Mods&ui.Shift != 0:
				m.jumpSearchMatch(e, -1)
				return true
			case k.Key == ui.KeyEnter && k.Mods == 0:
				m.jumpSearchMatch(e, 1)
				return true
			}
			return false
		})

		if strings.TrimSpace(m.searchQuery) != "" {
			cnt := "0/0"
			if len(m.searchMatches) > 0 {
				cnt = fmt.Sprintf("%d/%d", m.searchCursor+1, len(m.searchMatches))
			}
			ui.Text(cnt).Style(mygostyle.FontSize(11), mygostyle.TextColor(t.TextMuted), mygostyle.NoWrap(true))
		}

		navBtn := func(key string, icon *ui.SVG, tip string, delta int) {
			b := ui.ButtonBase().Key(key).Style(
				mygostyle.Width(22),
				mygostyle.Height(22),
				mygostyle.Radius(5),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Justify(mygostyle.Center),
				mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.07))),
				mygostyle.Cursor(mygostyle.CursorPointer),
			).Label(tip).Tooltip(tip).KeepFocus()
			b.Children(func() {
				ui.Icon(icon).Style(mygostyle.FontSize(13), mygostyle.TextColor(t.TextMuted))
			})
			b.OnClick(func() {
				m.jumpSearchMatch(e, delta)
			})
		}
		navBtn("map-search-prev", iconArrowUp, i18n.T("上一个匹配"), -1)
		navBtn("map-search-next", iconArrowDown, i18n.T("下一个匹配"), 1)

		closeBtn := ui.ButtonBase().Key("map-search-close").Style(
			mygostyle.Width(22),
			mygostyle.Height(22),
			mygostyle.Radius(5),
			mygostyle.Align(mygostyle.Center),
			mygostyle.Justify(mygostyle.Center),
			mygostyle.Hover(mygostyle.Background(t.Text.Alpha(0.07))),
			mygostyle.Cursor(mygostyle.CursorPointer),
		).Label(i18n.T("关闭搜索")).Tooltip(i18n.T("关闭搜索")).KeepFocus()
		closeBtn.Children(func() {
			ui.Icon(iconClose).Style(mygostyle.FontSize(13), mygostyle.TextColor(t.TextMuted))
		})
		closeBtn.OnClick(func() {
			m.closeSearch()
			m.refresh()
		})
	})
}
