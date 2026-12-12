package app

import (
	"fmt"
	"math"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var pageZoomPresets = []float32{0.75, 1.00, 1.25, 1.50, 2.00}

func (a *App) pageZoom() float32 {
	if a.prefs == nil {
		return prefs.DefaultPageZoom
	}
	return a.prefs.Zoom()
}

func pageZoomPercent(z float32) int {
	return int(math.Round(float64(prefs.NormalizePageZoom(z)) * 100))
}

func (a *App) canZoomPage(d *document) bool {
	if !a.canAdjustPageWidth(d) {
		return false
	}
	if d.isMDZ() {
		if ed := d.mdz.activeEditor(); ed != nil && ed.HasZoomModal() {
			return false
		}
		return true
	}
	if !d.isBook() && d.ed != nil && d.ed.HasZoomModal() {
		return false
	}
	return true
}

func (a *App) overlayBlocksZoom() bool {
	return a.modalBlocksSidebarKeys() || a.gitChanges.open || a.mergeUI.open || a.dbPeek.open
}

func (a *App) applyRememberedPageZoom(zoom float32) {
	if a == nil || a.prefs == nil {
		return
	}
	next := prefs.NormalizePageZoom(zoom)
	if next == a.prefs.Zoom() {
		return
	}
	if next == prefs.DefaultPageZoom {
		a.prefs.PageZoom = 0
	} else {
		a.prefs.PageZoom = next
	}
	a.modelChanged()
}

func (a *App) setPageZoom(zoom float32) {
	if a.prefs == nil {
		return
	}
	next := prefs.NormalizePageZoom(zoom)
	changed := next != a.prefs.Zoom()
	if changed {
		if next == prefs.DefaultPageZoom {
			a.prefs.PageZoom = 0
		} else {
			a.prefs.PageZoom = next
		}
		a.savePrefs()
	}
	if a.doc != nil && a.canZoomPage(a.doc) {
		docNext := normalizedRememberedDocZoom(next)
		if math.Abs(float64(a.doc.rememberedZoom-docNext)) >= 0.002 {
			a.doc.rememberedZoom = docNext
			a.rememberReadingPosition(a.doc)
		}
	}
}

func (a *App) stepPageZoom(delta int) {
	a.setPageZoom(prefs.StepPageZoom(a.pageZoom(), delta))
}

func (a *App) resetPageZoom() {
	a.setPageZoom(prefs.DefaultPageZoom)
}

func (a *App) pageZoomMenu(m *editor.PopupMenu) {
	z := a.pageZoom()
	a.menuKey(m.Item(i18n.T("放大页面")), "zoom-in").Disabled(z >= prefs.MaxPageZoom).OnClick(func() {
		a.stepPageZoom(1)
	})
	a.menuKey(m.Item(i18n.T("缩小页面")), "zoom-out").Disabled(z <= prefs.MinPageZoom).OnClick(func() {
		a.stepPageZoom(-1)
	})
	a.menuKey(m.Item(i18n.T("重置为 100%")), "zoom-reset").Disabled(z == prefs.DefaultPageZoom).OnClick(func() {
		a.resetPageZoom()
	})
	m.Separator()
	curPct := pageZoomPercent(z)
	for _, preset := range pageZoomPresets {
		pct := pageZoomPercent(preset)
		val := preset
		menuChoiceItem(m, fmt.Sprintf("%d%%", pct), curPct == pct).OnClick(func() {
			a.setPageZoom(val)
		})
	}
}

func (a *App) showPageZoomButton(d *document) bool {
	return a.canZoomPage(d) && a.pageZoom() != prefs.DefaultPageZoom
}

// pageZoomButton draws a subtle percentage pill in the top-right corner when
// page zoom differs from 100%, staying hidden at 100% to keep the bar calm.
func (a *App) pageZoomButton(d *document) ui.Element {
	c := ui.Current()
	pct := pageZoomPercent(a.pageZoom())
	t := c.Theme()
	tip := a.withKey(fmt.Sprintf(i18n.T("页面缩放：%d%%"), pct), "zoom-reset")
	b := a.menuButton(a.pageZoomMenu)
	b.Key("page-zoom").Style(s.Height(28), s.Padding(0, 8, 0, 8), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		Label(i18n.T("页面缩放")).Tooltip(tip)
	b.Style(s.Hover(s.Background(hoverFill(t))))
	if !a.inWindow(d) && a.split == nil {
		b.Style(s.Background(glass(t)))
	} else {
		b.Style(s.Background(s.Palette.Accent.Alpha(.14)))
	}
	b.Children(func() {
		ui.Textf("%d%%", pct).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.Text), s.NoWrap(true))
	})
	return b
}
