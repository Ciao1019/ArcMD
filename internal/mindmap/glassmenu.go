package mindmap

import (
	"time"

	uiglass "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

var mindmapGlassTransition = ui.ElementTransition{
	Duration: 110 * time.Millisecond,
	Position: true,
	Size:     true,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.9, Scale: 0.96, Y: 3},
}

func mindmapGlassMenuOptions(c *ui.Context) ui.PopoverMenuOptions {
	t := c.Theme()
	white := ui.RGB(255, 255, 255)
	black := ui.RGB(0, 0, 0)
	var (
		tint     ui.Color
		clarity  float32
		sheenTop ui.Color
		sheenBot ui.Color
		rimGrad  ui.LinearGradient
		shadow   ui.Color
	)
	if t.Dark {
		tint = ui.RGBA(44, 47, 56, 0.44)
		clarity = 0.25
		sheenTop = white.Alpha(0.11)
		sheenBot = white.Alpha(0.01)
		rimGrad = ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.32), At: 0},
				{Color: white.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.20), At: 1},
			},
		}
		shadow = black.Alpha(0.50)
	} else {
		tint = white.Alpha(0.58)
		clarity = 0.20
		sheenTop = white.Alpha(0.42)
		sheenBot = white.Alpha(0.06)
		rimGrad = ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.96), At: 0},
				{Color: t.Text.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.76), At: 1},
			},
		}
		shadow = t.Text.Alpha(0.16)
	}
	const radius float32 = 14
	const subOffset float32 = 11
	panelLevel := -1
	prevSubOpenedLeft := false
	var levels []*mmMenuPanelFrame
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			panelLevel++
			if panelLevel == 0 {
				prevSubOpenedLeft = false
				levels = levels[:0]
			}
			level := panelLevel
			frame := &mmMenuPanelFrame{level: level}
			levels = append(levels, frame)
			pillSt := ui.Local(panel, mmMenuPillKey{}, func() mmMenuPillState { return mmMenuPillState{} })
			panel.MinWidth(188).Background(ui.Transparent).NoShadow().Radius(radius).Padding(6).Gap(2).
				Material(uiglass.Glass{Style: uiglass.Regular, Tint: tint, Clarity: clarity}).
				BorderWidth(1).BorderLinearGradient(rimGrad).
				Shadow(0, 14, 34, -6, shadow).
				Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.FillGradient(r, ui.LinearGradient{
						Angle: 135,
						Stops: []ui.GradientStop{
							{Color: sheenTop, At: 0},
							{Color: ui.Transparent, At: 0.50},
							{Color: sheenBot, At: 1},
						},
					}, radius)
					childHi := level+1 < len(levels) && levels[level+1].hasHi
					tgt := frame.resolveTarget(r, childHi, t.Accent, t.SurfaceHover)
					paintMMMenuPill(pt, r, radius, pillSt, tgt)
				}).
				Transition(mindmapGlassTransition)
			if panelLevel > 0 {
				if panelLevel >= 2 && prevSubOpenedLeft {
					panel.Attach(ui.AnchorTopStart, ui.AnchorTopEnd)
				}
				panel.AttachEdgeMargin(15)
				at, self := panel.AttachedAnchors()
				openedLeft := mindmapSubmenuOpenedLeft(at, self)
				openedBottom := mindmapSubmenuOpenedBottom(at)
				dx := subOffset
				if openedLeft {
					dx = -subOffset
				}
				dy := float32(-2)
				if openedBottom {
					dy = 2
				}
				panel.Left(dx).Top(dy).DrawOver(func(pt *ui.Painter, _ ui.Rect) {
					curAt, curSelf := panel.AttachedAnchors()
					if mindmapSubmenuOpenedLeft(curAt, curSelf) != openedLeft || mindmapSubmenuOpenedBottom(curAt) != openedBottom {
						pt.After(0)
					}
				})
				prevSubOpenedLeft = openedLeft
			}
		},
		Item: func(item ui.Element) {
			item.Height(30).Padding(0, 10).Radius(8)
			if panelLevel < 0 || panelLevel >= len(levels) {
				return
			}
			frame := levels[panelLevel]
			idx := frame.rowCount
			frame.rowCount++
			if item.Highlighted() && !item.IsDisabled() {
				frame.hasHi = true
				frame.hiItem = item
				frame.hiRow = idx
				item.Background(ui.Transparent)
			}
		},
	}
}

func mindmapSubmenuOpenedLeft(at, self ui.Anchor) bool {
	return at == ui.AnchorTopStart || at == ui.AnchorBottomStart || at == ui.AnchorTopLeft || at == ui.AnchorBottomLeft ||
		self == ui.AnchorTopEnd || self == ui.AnchorBottomEnd || self == ui.AnchorTopRight || self == ui.AnchorBottomRight
}

func mindmapSubmenuOpenedBottom(at ui.Anchor) bool {
	return at == ui.AnchorBottomEnd || at == ui.AnchorBottomStart || at == ui.AnchorBottomLeft || at == ui.AnchorBottomRight
}
