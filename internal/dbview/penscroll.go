package dbview

import (
	"github.com/Ciao1019/ArcMD/internal/uistate"
	"github.com/egoist/mygo/ui"
)

func (st *State) penScrollEnabled() bool {
	return st != nil && st.penScroll
}

func (st *State) attachPenScroll(el ui.Element, state *ui.ScrollState, axis ...uistate.PenScrollAxis) *uistate.PenScroller {
	return st.attachPenScrollGuard(el, state, nil, axis...)
}

func (st *State) attachPenScrollGuard(el ui.Element, state *ui.ScrollState, allow func() bool, axis ...uistate.PenScrollAxis) *uistate.PenScroller {
	ax := uistate.PenScrollY
	if len(axis) > 0 {
		ax = axis[0]
	}
	return uistate.AttachPenScroll(el, state, uistate.PenScrollOptions{
		Enabled: func() bool {
			if !st.penScrollEnabled() {
				return false
			}
			return allow == nil || allow()
		},
		Axis: ax,
	})
}

func attachPenScrollList[T any, K comparable](st *State, list *ui.ListElement[T, K], state *ui.ScrollState, allow func() bool) *uistate.PenScroller {
	return uistate.AttachPenScrollList(list, state, uistate.PenScrollOptions{
		Enabled: func() bool {
			if !st.penScrollEnabled() {
				return false
			}
			return allow == nil || allow()
		},
	})
}
