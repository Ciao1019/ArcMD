package app

import (
	"math"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const qaBotSize = 32

type qaBotState struct {
	motion      botMotion
	painter     botPainter
	last        time.Time
	initialized bool
}

// qaGhostAvatar is BotAvatar type="ghost" size={32}, with the default
// idle behavior. Its native rig follows the pointer within three head
// widths and jumps on click. State belongs to the turn, not the UI tree.
func qaGhostAvatar(s *qaBotState, pointer func() (float32, float32, bool)) ui.Element {
	c := ui.Current()
	if !s.initialized {
		s.motion = newBotMotion(.32, botIdle)
		s.initialized = true
	}
	reduced := c.Preferences().ReduceMotion

	box := ui.Box().Key("qa-ghost-avatar").Style(style.Width(qaBotSize), style.Height(qaBotSize)).Style(style.NoShrink(true), style.Radius(8), style.Cursor(style.CursorPointer)).Focusable().Role(ui.RoleButton).Label(i18n.T("小幽灵，点击跳跃"))
	box.Style(style.Focused(style.BorderWidth(1), style.BorderColor(style.Palette.Accent)))
	winActive := c.WindowActive()
	winHidden := c.WindowHidden()
	ui.Effect(func() {
		reduced = c.Preferences().ReduceMotion
		awake := winActive.Get() && !winHidden.Get()
		if !reduced && awake {
			pointer()
		}
		if awake {
			box.Repaint()
		}
	})
	box.OnClick(func() {
		if !reduced {
			s.motion.poke()
			box.Repaint()
		}
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		awake := winActive.Peek() && !winHidden.Peek()
		now := p.Now()
		pose := botRestPose(s.motion.state)
		switch {
		case !reduced && awake:
			px, py, inside := pointer()
			dx, dy := (float64(px-box.Bounds().X)-16)/qaBotSize, (float64(py-box.Bounds().Y)-16)/qaBotSize
			d := math.Hypot(dx, dy)
			strength := botClamp(1-(d-1)/2, 0, 1)
			if !inside {
				strength = 0
			}
			s.motion.setPointer(dx/max(1, d), dy/max(1, d), strength)
			if !s.last.IsZero() {
				dt := s.motion.advanceIdle(max(0, now.Sub(s.last).Seconds()))
				s.motion.update(dt)
			}
			pose = s.motion.pose
			if s.motion.activeMotion() {
				p.RepaintNext()
			} else {
				p.RepaintAfter(s.motion.nextWakeDelay())
			}
			s.last = now
		case !reduced && !awake:
			pose = s.motion.pose
			s.last = time.Time{}
		default:
			s.last = now
		}
		s.painter.draw(p, r, pose)
	})
	return box
}
