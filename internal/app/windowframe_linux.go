package app

import (
	"os"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var kdeWindowState = sync.OnceValue(func() func(uintptr) uint32 {
	// GTK reports the compositor's default, not whether it accepts CSD.
	if !strings.Contains(":"+strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))+":", ":kde:") {
		return nil
	}
	gdk, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var displayDefault, screenDefault func() uintptr
	var rgbaVisual func(uintptr) uintptr
	var composited func(uintptr) int32
	var state func(uintptr) uint32
	purego.RegisterLibFunc(&displayDefault, gdk, "gdk_display_get_default")
	purego.RegisterLibFunc(&screenDefault, gdk, "gdk_screen_get_default")
	purego.RegisterLibFunc(&rgbaVisual, gdk, "gdk_screen_get_rgba_visual")
	purego.RegisterLibFunc(&composited, gdk, "gdk_screen_is_composited")
	purego.RegisterLibFunc(&state, gdk, "gdk_window_get_state")
	display, screen := displayDefault(), screenDefault()
	if display == 0 || screen == 0 || rgbaVisual(screen) == 0 || composited(screen) == 0 {
		return nil
	}
	typ, err := purego.Dlsym(gdk, "gdk_wayland_display_get_type")
	if err != nil {
		return nil
	}
	var waylandType func() uintptr
	var isType func(uintptr, uintptr) int32
	purego.RegisterFunc(&waylandType, typ)
	purego.RegisterLibFunc(&isType, gdk, "g_type_check_instance_is_a")
	if isType(display, waylandType()) == 0 {
		return nil
	}
	sym, err := purego.Dlsym(gdk, "gdk_wayland_display_prefers_ssd")
	if err != nil {
		return nil
	}
	var prefersSSD func(uintptr) int32
	purego.RegisterFunc(&prefersSSD, sym)
	if prefersSSD(display) == 0 {
		return nil
	}
	gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var widgetWindow func(uintptr) uintptr
	purego.RegisterLibFunc(&widgetWindow, gtk, "gtk_widget_get_window")
	return func(widget uintptr) uint32 {
		if widget != 0 {
			if window := widgetWindow(widget); window != 0 {
				return state(window)
			}
		}
		return 0
	}
})

func newAppWindow(opts mygo.WindowOptions, view func()) *mygo.Window {
	state := kdeWindowState()
	if state == nil {
		opts.Content = ui.View(view)
		return mygo.NewWindow(opts)
	}
	// Frameless requests client decorations on KWin before mapping.
	opts.Transparent = true
	opts.Frameless = true
	// Keep the native menu accessible without a permanent row.
	opts.AutoHideMenuBar = true
	radius := ui.NewSignal(float32(12))
	opts.Content = ui.View(func() {
		c := ui.Current()
		c.Root().Style(s.Radius(radius), s.Overflow(s.Clip))
		view()
		ui.Box().Key("window-frame-outline").Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Radius(radius), s.BorderWidth(1), s.BorderColor(func() s.Color { return separator(c.Theme()) })).PassThrough(true)
	})
	win := mygo.NewWindow(opts)
	updateFrame := func() {
		const attached = 1<<2 | 1<<4 | 1<<8 | 1<<9 | 1<<11 | 1<<13 | 1<<15 // maximized, fullscreen, tiled edges
		if state(win.NativeHandle())&attached != 0 {
			radius.Set(0)
		} else {
			radius.Set(12)
		}
	}
	win.OnShow(updateFrame)
	win.OnResize(updateFrame)
	win.OnMaximize(updateFrame)
	win.OnUnmaximize(updateFrame)
	win.OnEnterFullScreen(updateFrame)
	win.OnLeaveFullScreen(updateFrame)
	return win
}

func hasAppWindowControls() bool {
	return kdeWindowState() != nil
}
