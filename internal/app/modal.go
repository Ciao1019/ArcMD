package app

import (
	"time"

	uiglass "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// modalTransition is how every dialog's panel comes in, as the settings'.
var modalTransition = ui.ElementTransition{
	Duration: 120 * time.Millisecond,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.92, Scale: 0.97, Y: 6},
}

// styleModalBackdrop gives the backdrop of every dialog its look: the
// window behind blurred a little and dimmed (modalScrim), as the settings
// show it, so no dialog leaves the window sharp behind it.
func styleModalBackdrop(backdrop ui.Element, t *ui.Theme, l spaceLook) {
	scrim := modalScrim(l.Dark || t.Dark)
	backdrop.Background(ui.Transparent).
		Material(uiglass.Blur{Radius: 4}).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(r, scrim, 0)
		})
}

// button is every dialog's and toolbar's text button, as the settings
// draw theirs: sbtnSecondary is a raised face, sbtnPrimary the space's
// accent, sbtnGhost a quiet one and sbtnDanger a red one. It follows the
// lightness of the surface it is on.
func (a *App) button(c *ui.Context, key, label string, variant int, disabled bool) ui.Element {
	t := c.Theme()
	l := a.look
	l.Dark = t.Dark
	return settingsBtn(c, settingsColors(t, l), key, label, variant, disabled)
}
