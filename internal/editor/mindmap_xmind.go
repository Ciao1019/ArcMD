package editor

import (
	"fmt"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/mindmap"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// handleNodeKey implements XMind-style keyboard editing and navigation
// shortcuts on a focused mind-map node:
//   - Tab: add child node
//   - Enter: add sibling node (or child node on root)
//   - Delete / Backspace: delete non-root branch
//   - Alt+Up / Alt+Down: reorder branch among siblings
func (m *MindMap) handleNodeKey(e *Editor, nodeID string, ev ui.KeyEvent) bool {
	if nodeID == "" {
		return false
	}
	isRoot := nodeID == m.title.ID
	canEdit := e != nil && !e.ReadOnly

	switch {
	case ev.Mods == 0 && ev.Key == ui.KeyTab && canEdit:
		if m.addChildNode(e, nodeID, "auto") {
			m.refresh()
			return true
		}
	case ev.Mods == 0 && ev.Key == ui.KeyEnter && canEdit:
		if isRoot {
			if m.addChildNode(e, nodeID, "auto") {
				m.refresh()
				return true
			}
		} else if m.addSiblingNode(e, nodeID) {
			m.refresh()
			return true
		}
	case ev.Mods == 0 && (ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace) && canEdit && !isRoot:
		if m.deleteBranch(e, nodeID) {
			nextID := e.Engine.LeafAt(e.Caret).Owner
			if mapped, ok := m.ownerMap[nextID]; ok {
				nextID = mapped
			}
			if nextID == "" {
				nextID = m.title.ID
			}
			m.selected = nextID
			m.focusID = nextID
			m.refresh()
			return true
		}
	case ev.Mods == ui.Alt && (ev.Key == ui.KeyUp || ev.Key == ui.KeyDown) && canEdit && !isRoot:
		dir := -1
		if ev.Key == ui.KeyDown {
			dir = 1
		}
		if m.moveBranch(e, nodeID, dir) {
			m.focusID = nodeID
			m.refresh()
			return true
		}
	case ev.Mods == 0 && ev.Key == ui.KeyF2 && e != nil && nodeID != "__map_root__":
		e.RevealBlock(nodeID)
		m.refresh()
		return true
	}
	return false
}

// OpenSearch opens and focuses the mind-map node search bar.
func (m *MindMap) OpenSearch() {
	m.searchOpen = true
	m.searchFocus = true
	m.refresh()
}

// CloseSearch closes the mind-map node search bar and clears highlights.
func (m *MindMap) CloseSearch() {
	if !m.searchOpen && len(m.searchMatches) == 0 {
		return
	}
	m.searchOpen = false
	m.searchFocus = false
	m.searchMatches = nil
	m.searchIndex = 0
	if m.selected != "" {
		m.focusID = m.selected
	}
	m.refresh()
}

func (m *MindMap) refreshSearchMatches(viewRoot mindmap.Item, viewItems []mindmap.Item) {
	q := strings.ToLower(strings.TrimSpace(m.searchQuery))
	if !m.searchOpen || q == "" {
		m.searchMatches = nil
		m.searchIndex = 0
		return
	}
	var matches []string
	if strings.Contains(strings.ToLower(viewRoot.Text), q) {
		matches = append(matches, viewRoot.ID)
	}
	for _, it := range viewItems {
		if strings.Contains(strings.ToLower(it.Text), q) {
			matches = append(matches, it.ID)
		}
	}
	m.searchMatches = matches
	if len(matches) == 0 {
		m.searchIndex = 0
	} else if m.searchIndex >= len(matches) {
		m.searchIndex = 0
	} else if m.searchIndex < 0 {
		m.searchIndex = len(matches) - 1
	}
}

func (m *MindMap) searchHighlights() map[string]bool {
	if !m.searchOpen || len(m.searchMatches) == 0 {
		return nil
	}
	out := make(map[string]bool, len(m.searchMatches))
	for _, id := range m.searchMatches {
		out[id] = true
	}
	return out
}

func (m *MindMap) jumpToSearchMatch(e *Editor, viewItems []mindmap.Item) {
	if len(m.searchMatches) == 0 {
		return
	}
	if m.searchIndex < 0 || m.searchIndex >= len(m.searchMatches) {
		m.searchIndex = 0
	}
	target := m.searchMatches[m.searchIndex]
	m.tree.UnfoldAncestors(viewItems, target)
	m.selected = target
	m.locatePending = true
	if e != nil && target != "__map_root__" {
		e.ScrollToBlock(target)
		e.flashBlock(target)
	}
}

func (m *MindMap) stepSearchMatch(e *Editor, viewItems []mindmap.Item, delta int) {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchIndex = (m.searchIndex + delta) % len(m.searchMatches)
	if m.searchIndex < 0 {
		m.searchIndex += len(m.searchMatches)
	}
	m.jumpToSearchMatch(e, viewItems)
	m.refresh()
}

// searchOverlay draws the floating node search bar at the top right of the
// mind-map canvas, matching ArcMD's native find bar styling and theme tokens.
func (m *MindMap) searchOverlay(e *Editor, o Options, paneW float32, revision func() uint64) {
	if !m.searchOpen {
		return
	}
	t := o.Theme
	pg := pageOf(o.Page, t)
	barW := min(float32(316), max(float32(200), paneW-20))
	bar := ui.Row().Key("map-find-bar").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Right(10),
		mygostyle.Top(10),
		mygostyle.Width(barW),
		mygostyle.Height(36),
		mygostyle.Padding(0, 8, 0, 10),
		mygostyle.Gap(4),
		mygostyle.Radius(10),
		mygostyle.Align(mygostyle.Center),
		mygostyle.Background(pg.Popover),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(pg.TableLine),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: pg.MathShadow}),
	).Style(mygostyle.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Colors: true, Opacity: true, Pose: true}),
		mygostyle.Enter(mygostyle.Opacity(0), mygostyle.Scale(0.98), mygostyle.Y(-3)),
	))

	navBtn := func(key, label string, icon *ui.SVG, disabled bool, onClick func()) {
		b := ui.ButtonBase().Key(key).Style(
			mygostyle.Width(24), mygostyle.Height(24),
			mygostyle.Radius(5),
			mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
			mygostyle.Cursor(mygostyle.CursorPointer),
			mygostyle.NoShrink(true),
		).Label(label).Tooltip(label).Disabled(disabled).KeepFocus()
		b.Style(mygostyle.Disabled(mygostyle.Opacity(.35)), mygostyle.Hover(mygostyle.Background(pg.Hover)))
		b.Children(func() {
			ui.Icon(icon).Style(mygostyle.FontSize(14), mygostyle.TextColor(pg.CodeText))
		})
		b.OnClick(onClick)
	}

	bar.Children(func() {
		ui.Icon(iconSearch).Style(mygostyle.FontSize(14), mygostyle.TextColor(t.TextMuted), mygostyle.NoShrink(true))

		in := glassTextInput(&m.searchQuery).Placeholder(i18n.T("查找节点…"))
		in.Key("map-find-input").Label(i18n.T("查找节点")).Style(mygostyle.FontSize(13), mygostyle.Padding(4, 4), mygostyle.Grow(1), mygostyle.MinWidth(0))
		ui.Effect(func() {
			revision()
			if m.searchFocus {
				m.searchFocus = false
				in.Focus()
			}
		})
		in.OnChange(func() {
			viewRoot, viewItems, _ := m.viewTree()
			m.searchIndex = 0
			m.refreshSearchMatches(viewRoot, viewItems)
			m.jumpToSearchMatch(e, viewItems)
			m.refresh()
		})
		in.OnTextKey(func(ev ui.TextKey) bool {
			switch ev.Key {
			case ui.KeyEnter:
				viewRoot, viewItems, _ := m.viewTree()
				m.refreshSearchMatches(viewRoot, viewItems)
				if ev.Mods&ui.Shift != 0 {
					m.stepSearchMatch(e, viewItems, -1)
				} else {
					m.stepSearchMatch(e, viewItems, 1)
				}
				return true
			case ui.KeyEscape:
				m.CloseSearch()
				return true
			}
			return false
		})

		ui.DynamicOn(revision, func(uint64) {
			if strings.TrimSpace(m.searchQuery) != "" {
				status := i18n.T("无结果")
				if len(m.searchMatches) > 0 {
					status = fmt.Sprintf("%d/%d", m.searchIndex+1, len(m.searchMatches))
				}
				ui.Text(status).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(pg.Caption), mygostyle.NoWrap(true), mygostyle.NoShrink(true))
			}

			hasMatches := len(m.searchMatches) > 0
			navBtn("map-find-prev", i18n.T("上一个匹配 (⇧Enter)"), iconArrowUp, !hasMatches, func() {
				_, viewItems, _ := m.viewTree()
				m.stepSearchMatch(e, viewItems, -1)
			})
			navBtn("map-find-next", i18n.T("下一个匹配 (Enter)"), iconArrowDown, !hasMatches, func() {
				_, viewItems, _ := m.viewTree()
				m.stepSearchMatch(e, viewItems, 1)
			})
		})
		navBtn("map-find-close", i18n.T("关闭 (Esc)"), iconClose, false, func() {
			m.CloseSearch()
		})
	})
}
