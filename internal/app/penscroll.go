package app

import (
	"github.com/Ciao1019/ArcMD/internal/uistate"
	"github.com/egoist/mygo/ui"
)

func (a *App) penScrollEnabled() bool {
	return a != nil && a.prefs != nil && a.prefs.PenScroll
}

func (a *App) penScroll(el ui.Element, state *ui.ScrollState, axis ...uistate.PenScrollAxis) *uistate.PenScroller {
	ax := uistate.PenScrollY
	if len(axis) > 0 {
		ax = axis[0]
	}
	return uistate.AttachPenScroll(el, state, uistate.PenScrollOptions{
		Enabled: a.penScrollEnabled,
		Axis:    ax,
	})
}
