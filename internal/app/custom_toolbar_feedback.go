package app

import (
	"fmt"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Hover previews are local to the picker. They never enter the editable draft
// or the toolbar of a document, including documents in detached windows.
type toolbarPickerFX struct {
	ctx                    *ui.Context
	pending, related, grip *ui.Signal[string]
	defaults               *ui.Signal[bool]
	stopHover              func()
	scrollX                float32
	restoreFocus           int
	flash                  *ui.Signal[bool]
	stopFlash              func()
}

func (p *toolbarPicker) initFX() {
	p.fx = toolbarPickerFX{
		ctx:     ui.Current(),
		pending: ui.NewSignal(""), related: ui.NewSignal(""), grip: ui.NewSignal(""),
		defaults: ui.NewSignal(false), flash: ui.NewSignal(false),
	}
	ui.OnCleanup(func() {
		p.cancelHoverPreview()
		if p.fx.stopFlash != nil {
			p.fx.stopFlash()
		}
	})
}

func (p *toolbarPicker) cancelHoverPreview() {
	fx := &p.fx
	if fx.stopHover != nil {
		fx.stopHover()
		fx.stopHover = nil
	}
	if fx.pending.Peek() != "" || fx.defaults.Peek() {
		if fx.defaults.Peek() && !p.body.FocusWithin() {
			p.focusNext = fx.restoreFocus
		}
		fx.pending.Set("")
		fx.defaults.Set(false)
		p.scroll.ScrollTo(fx.scrollX, 0)
	}
	fx.grip.Set("")
	fx.related.Set("")
}

// The active hover owns both timers. Leaving the tile, changing category,
// pressing a button or starting a drag cancels any outstanding work.
func (p *toolbarPicker) hoverIntent(el ui.Element, start func() func()) {
	var active bool
	leave := func() {
		if active {
			p.cancelHoverPreview()
		}
	}
	el.OnHover(func(in bool) {
		if !in {
			leave()
			return
		}
		p.cancelHoverPreview()
		if p.draggingTool() {
			return
		}
		active = true
		cancel := start()
		p.fx.stopHover = func() {
			active = false
			if cancel != nil {
				cancel()
			}
		}
	})
	ui.OnCleanup(leave)
}

func (p *toolbarPicker) tileHover(el ui.Element, id string, added func() bool) func() bool {
	fx := &p.fx
	p.hoverIntent(el, func() func() {
		if added() {
			fx.related.Set(id)
			return nil
		}
		stopGrip := fx.ctx.After(100*time.Millisecond, func() { fx.grip.Set(id) })
		stopPreview := fx.ctx.After(220*time.Millisecond, func() {
			if added() {
				return
			}
			fx.scrollX = p.scroll.X()
			fx.pending.Set(id)
			p.scroll.ScrollTo(float32(len(p.tools)+1)*(toolbarButtonWidth+toolbarGap), 0)
		})
		return func() { stopGrip(); stopPreview() }
	})
	return func() bool { return fx.grip.Get() == id }
}

func (p *toolbarPicker) defaultHover(btn ui.Element) {
	p.hoverIntent(btn, func() func() {
		return p.fx.ctx.After(500*time.Millisecond, func() {
			p.fx.scrollX = p.scroll.X()
			p.fx.restoreFocus = -1
			for i, el := range p.tools {
				if el.Focused() {
					p.fx.restoreFocus = i
					break
				}
			}
			p.fx.defaults.Set(true)
			p.scroll.ScrollTo(0, 0)
		})
	})
}

func (p *toolbarPicker) previewContent(t *ui.Theme, draft func()) {
	ui.DynamicOn(p.fx.defaults.Get, func(show bool) {
		if !show {
			draft()
			return
		}
		for _, id := range prefs.DefaultDocumentToolbar() {
			toolbarGhost(t, id)
		}
	})
}

func (p *toolbarPicker) pendingTool(t *ui.Theme) {
	ui.DynamicOn(p.fx.pending.Get, func(id string) {
		if id != "" {
			toolbarGhost(t, id).Style(s.Order(2*len(p.tools) + 1))
		}
	})
}

func toolbarGhost(t *ui.Theme, id string) ui.Element {
	def := toolbarPreviewDef(id)
	el := ui.Box().Role(ui.RoleImage).IgnoreInput(true).Label(fmt.Sprintf(i18n.T("%s（工具栏预览）"), i18n.T(def.label))).
		Style(s.Opacity(.42), s.NoShrink(true), s.Width(toolbarItemWidth(id)), s.Height(toolbarButtonWidth), s.Align(s.Center), s.Justify(s.Center))
	el.Children(func() {
		if id == prefs.ToolbarSeparator {
			toolbarDividerLine(t)
			return
		}
		ui.Icon(def.icon).Style(s.FontSize(16), s.TextColor(t.Text.Alpha(.72)))
	})
	return el
}

func (p *toolbarPicker) highlightAddition(key string) {
	p.cancelHoverPreview()
	p.app.highlightToolbarAddition(key)
}

func (p *toolbarPicker) previewFeedback(btn ui.Element, key string, t *ui.Theme) {
	btn.Style(s.When(func() bool { return p.fx.related.Get() == key }, s.Background(t.Accent.Alpha(.14))),
		s.When(func() bool {
			p.app.watchModel()
			return p.app.toolbarModal.highlight == key && !p.fx.ctx.Preferences().ReduceMotion
		}, s.Background(t.Accent.Alpha(.26))),
		s.When(btn.Focused, s.Background(t.Accent.Alpha(.18))))
}

func (p *toolbarPicker) flashToolbarActions() {
	if p.fx.flash.Peek() {
		return
	}
	p.fx.flash.Set(true)
	p.fx.stopFlash = p.fx.ctx.After(500*time.Millisecond, func() { p.fx.flash.Set(false); p.fx.stopFlash = nil })
}

func (p *toolbarPicker) toolbarActionFeedback(btn ui.Element, t *ui.Theme) {
	btn.Children(func() {
		ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Radius(8),
			s.When(p.fx.flash.Get, s.Background(t.Text.Alpha(.13))))
	})
}
