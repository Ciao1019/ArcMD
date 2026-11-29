//go:build darwin && !ios

package editor

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

var (
	imeOnce          sync.Once
	selCurrentIME    objc.SEL
	selDiscardMarked objc.SEL
	selDeactivate    objc.SEL
	selActivate      objc.SEL
)

// DismissNativeIME ends any active macOS IME composition session and closes
// its floating candidate window when an in-window popover menu opens.
//
// Calling discardMarkedText alone can leave macOS's Chinese Pinyin (SCIM)
// floating candidate bar visible when the view keeps firstResponder inside
// the same NSWindow; cycling deactivate/activate on NSTextInputContext tells
// the IMK server to tear down the candidate panel immediately while keeping
// IME ready once the menu closes.
func DismissNativeIME() {
	cls := objc.GetClass("NSTextInputContext")
	if cls == 0 {
		return
	}
	imeOnce.Do(func() {
		selCurrentIME = objc.RegisterName("currentInputContext")
		selDiscardMarked = objc.RegisterName("discardMarkedText")
		selDeactivate = objc.RegisterName("deactivate")
		selActivate = objc.RegisterName("activate")
	})
	ctx := objc.ID(cls).Send(selCurrentIME)
	if ctx == 0 {
		return
	}
	ctx.Send(selDiscardMarked)
	ctx.Send(selDeactivate)
	ctx.Send(selActivate)
}
