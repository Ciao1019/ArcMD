//go:build darwin && !ios

package editor

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	imeOnce          sync.Once
	imeCls           objc.Class
	selCurrentIME    objc.SEL
	selDiscardMarked objc.SEL
	selDeactivate    objc.SEL
	selActivate      objc.SEL
	imeMainNPFn      uintptr
	imeNSApp         *uintptr
	imePoolPushFn    uintptr
	imePoolPopFn     uintptr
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
	imeOnce.Do(func() {
		imeMainNPFn, _ = purego.Dlsym(purego.RTLD_DEFAULT, "pthread_main_np")
		if p, err := purego.Dlsym(purego.RTLD_DEFAULT, "NSApp"); err == nil && p != 0 {
			imeNSApp = *(**uintptr)(unsafe.Pointer(&p))
		}
		imePoolPushFn, _ = purego.Dlsym(purego.RTLD_DEFAULT, "objc_autoreleasePoolPush")
		imePoolPopFn, _ = purego.Dlsym(purego.RTLD_DEFAULT, "objc_autoreleasePoolPop")
		imeCls = objc.GetClass("NSTextInputContext")
		if imeCls != 0 {
			selCurrentIME = objc.RegisterName("currentInputContext")
			selDiscardMarked = objc.RegisterName("discardMarkedText")
			selDeactivate = objc.RegisterName("deactivate")
			selActivate = objc.RegisterName("activate")
		}
	})
	if imeCls == 0 || imeMainNPFn == 0 || imeNSApp == nil {
		return
	}
	if r, _, _ := purego.SyscallN(imeMainNPFn); int32(r) == 0 {
		return
	}
	if *imeNSApp == 0 {
		return
	}
	var pool uintptr
	if imePoolPushFn != 0 && imePoolPopFn != 0 {
		pool, _, _ = purego.SyscallN(imePoolPushFn)
		defer purego.SyscallN(imePoolPopFn, pool)
	}
	ctx := objc.ID(imeCls).Send(selCurrentIME)
	if ctx == 0 {
		return
	}
	ctx.Send(selDiscardMarked)
	ctx.Send(selDeactivate)
	ctx.Send(selActivate)
}
