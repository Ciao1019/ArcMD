//go:build darwin && !ios

package dbview

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

var (
	dbIMEOnce          sync.Once
	dbSelCurrentIME    objc.SEL
	dbSelDiscardMarked objc.SEL
	dbSelDeactivate    objc.SEL
	dbSelActivate      objc.SEL
)

// dismissNativeIME closes macOS's floating IME candidate bar when an in-window
// database edit menu opens so it never lingers beside the popover.
func dismissNativeIME() {
	cls := objc.GetClass("NSTextInputContext")
	if cls == 0 {
		return
	}
	dbIMEOnce.Do(func() {
		dbSelCurrentIME = objc.RegisterName("currentInputContext")
		dbSelDiscardMarked = objc.RegisterName("discardMarkedText")
		dbSelDeactivate = objc.RegisterName("deactivate")
		dbSelActivate = objc.RegisterName("activate")
	})
	ctx := objc.ID(cls).Send(dbSelCurrentIME)
	if ctx == 0 {
		return
	}
	ctx.Send(dbSelDiscardMarked)
	ctx.Send(dbSelDeactivate)
	ctx.Send(dbSelActivate)
}
