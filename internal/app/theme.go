package app

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/ui"
)

// Design tokens. Colors come from the window's theme and the active
// space's look; nothing else in the package names a color.

var (
	white = ui.RGB(255, 255, 255)
	black = ui.RGB(0, 0, 0)
)

// qaBotInk is bot-avatars' original autoInk for the white ghost material.
func qaBotInk() ui.Color { return ui.Hex("#1E1A33") }

func splitFocus(t *ui.Theme) ui.Color { return t.Accent }
func splitEmpty(t *ui.Theme) ui.Color { return glass(t) }
func splitGrip(t *ui.Theme) ui.Color  { return t.Text.Alpha(0.45) }
func splitDropColors(t *ui.Theme) (ui.Color, ui.Color) {
	return t.Accent.Alpha(0.18), t.Accent.Alpha(0.7)
}

// quickModalPalette holds the Lumno / Petrichor QuickAsk floating bar tokens
// (large 26px radius, soft layered elevation, pastel blue active row #E4EDFA,
// quickModalPalette holds the frosted-glass color tokens for the Spotlight /
// QuickAsk-style floating creation bar (translucent frosted glass over
// backdrop blur, luminous rim, soft active pill, inline tags, and <kbd> footer).
type quickModalPalette struct {
	backdrop     ui.Color
	surfaceTop   ui.Color
	surfaceBot   ui.Color
	sheenTop     ui.Color
	sheenBot     ui.Color
	rimTop       ui.Color
	rimMid       ui.Color
	rimBot       ui.Color
	outerBorder  ui.Color
	shadow       ui.Color
	text         ui.Color
	muted        ui.Color
	subtle       ui.Color
	line         ui.Color
	rowActive    ui.Color
	iconActiveBg ui.Color
	accent       ui.Color
	chipBg       ui.Color
	chipMarkBg   ui.Color
	chipMarkInk  ui.Color
	tagBg        ui.Color
	tagText      ui.Color
	tagBlueBg    ui.Color
	tagBlueText  ui.Color
	tagAmberBg   ui.Color
	tagAmberText ui.Color
	actionBg     ui.Color
	actionText   ui.Color
	kbdBg        ui.Color
	kbdBorder    ui.Color
	kbdShadow    ui.Color
}

func quickModalColors(dark bool) quickModalPalette {
	if dark {
		return quickModalPalette{
			backdrop:     black.Alpha(0.28),
			surfaceTop:   ui.RGBA(34, 36, 42, 0.78),
			surfaceBot:   ui.RGBA(24, 26, 31, 0.72),
			sheenTop:     white.Alpha(0.10),
			sheenBot:     white.Alpha(0.02),
			rimTop:       white.Alpha(0.24),
			rimMid:       white.Alpha(0.08),
			rimBot:       white.Alpha(0.14),
			outerBorder:  white.Alpha(0.14),
			shadow:       black.Alpha(0.52),
			text:         ui.Hex("#F3F4F6"),
			muted:        ui.Hex("#9CA3AF"),
			subtle:       ui.Hex("#B4B9C3"),
			line:         white.Alpha(0.10),
			rowActive:    ui.RGBA(110, 160, 245, 0.22),
			iconActiveBg: white.Alpha(0.12),
			accent:       ui.Hex("#7AA7FF"),
			chipBg:       ui.Hex("#7AA7FF").Alpha(0.16),
			chipMarkBg:   ui.Hex("#7AA7FF").Alpha(0.22),
			chipMarkInk:  ui.Hex("#DBEAFE"),
			tagBg:        white.Alpha(0.08),
			tagText:      ui.Hex("#B4B9C3"),
			tagBlueBg:    ui.Hex("#7AA7FF").Alpha(0.18),
			tagBlueText:  ui.Hex("#93C5FD"),
			tagAmberBg:   ui.RGBA(217, 119, 6, 0.20),
			tagAmberText: ui.Hex("#FBBF24"),
			actionBg:     ui.Hex("#7AA7FF").Alpha(0.22),
			actionText:   ui.Hex("#F3F4F6"),
			kbdBg:        white.Alpha(0.09),
			kbdBorder:    white.Alpha(0.14),
			kbdShadow:    black.Alpha(0.32),
		}
	}
	return quickModalPalette{
		backdrop:     ui.RGBA(15, 23, 42, 0.06),
		surfaceTop:   white.Alpha(0.76),
		surfaceBot:   white.Alpha(0.66),
		sheenTop:     white.Alpha(0.42),
		sheenBot:     white.Alpha(0.12),
		rimTop:       white.Alpha(0.95),
		rimMid:       black.Alpha(0.09),
		rimBot:       white.Alpha(0.72),
		outerBorder:  black.Alpha(0.10),
		shadow:       ui.RGBA(15, 23, 42, 0.18),
		text:         ui.Hex("#111827"),
		muted:        ui.Hex("#6B7280"),
		subtle:       ui.Hex("#4B5563"),
		line:         black.Alpha(0.08),
		rowActive:    ui.RGBA(37, 99, 235, 0.12),
		iconActiveBg: white.Alpha(0.86),
		accent:       ui.Hex("#2563EB"),
		chipBg:       ui.Hex("#2563EB").Alpha(0.10),
		chipMarkBg:   ui.Hex("#2563EB").Alpha(0.14),
		chipMarkInk:  ui.Hex("#1D4ED8"),
		tagBg:        black.Alpha(0.055),
		tagText:      ui.Hex("#4B5563"),
		tagBlueBg:    ui.RGBA(37, 99, 235, 0.11),
		tagBlueText:  ui.Hex("#1D4ED8"),
		tagAmberBg:   ui.RGBA(217, 119, 6, 0.13),
		tagAmberText: ui.Hex("#B45309"),
		actionBg:     ui.Hex("#2563EB").Alpha(0.14),
		actionText:   ui.Hex("#111827"),
		kbdBg:        white.Alpha(0.62),
		kbdBorder:    black.Alpha(0.11),
		kbdShadow:    ui.RGBA(15, 23, 42, 0.08),
	}
}

func quickModalRimGradient(pal quickModalPalette) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 145,
		Stops: []ui.GradientStop{
			{Color: pal.rimTop, At: 0},
			{Color: pal.rimMid, At: 0.48},
			{Color: pal.rimBot, At: 1},
		},
	}
}

func paintQuickModalGlass(p *ui.Painter, r ui.Rect, radius float32, pal quickModalPalette) {
	// Frosted translucent base over the uiglass.Blur backdrop.
	p.FillGradient(r, ui.LinearGradient{
		Angle: 165,
		Stops: []ui.GradientStop{
			{Color: pal.surfaceTop, At: 0},
			{Color: pal.surfaceBot, At: 1},
		},
	}, radius)
	// Diagonal specular glass sheen.
	p.FillGradient(r, ui.LinearGradient{
		Angle: 135,
		Stops: []ui.GradientStop{
			{Color: pal.sheenTop, At: 0},
			{Color: ui.Transparent, At: 0.48},
			{Color: pal.sheenBot, At: 1},
		},
	}, radius)
	// Hairline outer definition stroke so the glass silhouette separates cleanly.
	p.Stroke(r, pal.outerBorder, radius, 1)
}

// spaceEditorSurface is a softly tinted glass surface. The theme controls
// stay on a light surface even while previewing a dark space; icon pickers
// follow the surrounding chrome's appearance.
func spaceEditorSurface(th space.Theme, dark bool) (ui.LinearGradient, ui.Color, ui.Color) {
	th.Appearance = space.AppearanceLight
	l := lookOf(th, false)
	base, ink, rim := white, l.text, black.Alpha(0.18)
	amount := float32(0.10)
	if dark {
		base, ink, rim = documentTheme(true).Background, white.Alpha(0.92), white.Alpha(0.20)
		amount = 0.16
	}
	return ui.LinearGradient{Angle: 135, From: base.Mix(l.stops[0].Over(white), amount), To: base.Mix(l.stops[len(l.stops)-1].Over(white), amount/3)}, ink, rim
}

// spaceLook is a space's theme as the window paints it now, as Cra (MIT)
// derives Arc's palette from a space's theme: the gradient's stops, and
// the ink and accent of what is drawn over it.
type spaceLook struct {
	space.Look
	systemDark bool
	// stops are the gradient's colors from top to bottom; a solid theme's
	// are see-through, laid over materialScrim.
	stops []ui.Color
	// accent colors icons and what is chosen on the chrome; text and muted
	// color its text.
	accent, text, muted ui.Color
	// darkness is 1 for a dark look and 0 for a light one, and between for
	// two looks mixed while paging (mixLooks), so that what differs
	// between light and dark chrome changes gradually, not at once.
	darkness float32
}

// materialGrey is what Arc's solid themes are laid over where the window
// has no vibrancy: its material, grey 66 passing 52% of the desktop, over
// a light desktop, or a darker one while the system is dark.
func materialGrey(systemDark bool) ui.Color {
	if systemDark {
		return ui.RGB(120, 120, 120)
	}
	return ui.RGB(180, 180, 180)
}

// materialScrim darkens the window's own vibrancy material, lighter than
// the desktop it blurs, toward Arc's.
var materialScrim = ui.RGB(66, 66, 66).Alpha(0.3)

func lookOf(t space.Theme, systemDark bool) spaceLook {
	l := spaceLook{Look: t.Look(systemDark), systemDark: systemDark}
	// Light opaque gradients: intensity 1 is the colors as they are, lower
	// pulls them toward white. Dark looks already apply intensity in
	// space.Theme.Look so intensity 0 stays neutral charcoal instead of
	// collapsing toward pure black.
	pull := float32(0)
	if !l.Solid && !l.Dark {
		pull = float32(1-l.Intensity) * 0.6
	}
	for _, c := range l.Colors {
		col := ui.Hex(c).Mix(white, pull)
		if l.Solid {
			col = col.Alpha(float32(space.SolidAlpha(l.Intensity)))
		}
		l.stops = append(l.stops, col)
	}
	if l.Dark {
		l.darkness = 1
		l.text, l.muted = white.Alpha(0.92), white.Alpha(0.6)
		l.accent = ui.Hex(space.MidToneHex(l.Accent))
	} else {
		l.text, l.muted = ui.Hex(space.InkHex(l.Accent)), black.Alpha(0.5)
		l.accent = ui.Hex(space.ToolbarHex(l.Accent, false))
	}
	return l
}

// opaqueTop is the top of the gradient as it shows over the grey material:
// the face of the floating sidebar.
func (l spaceLook) opaqueTop() ui.Color { return l.stops[0].Over(materialGrey(l.systemDark)) }

// paint fills r with the space's gradient and its grain. Over the
// window's vibrancy material the material is first darkened as Arc's.
func (l spaceLook) paint(p *ui.Painter, r ui.Rect, radius float32, vibrant bool) {
	stops := make([]ui.GradientStop, len(l.stops))
	for i, c := range l.stops {
		if l.Solid && !vibrant {
			c = c.Over(materialGrey(l.systemDark))
		}
		stops[i] = ui.GradientStop{Color: c, At: float32(i) / float32(len(l.stops)-1)}
	}
	if l.Solid && vibrant {
		p.Fill(r, materialScrim, radius)
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: stops}, radius)
	paintGrain(p, r, radius, l.Noise, l.darkness)
}

// grain is a tile of noise: white pixels of random opacity, tinted dark
// over light themes and light over dark ones, as Arc's grain is
// multiplied over the one and screened over the other.
var grain = func() *ui.Bitmap {
	const n = 128
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	rng := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < n*n; i++ {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2] = 255, 255, 255
		img.Pix[i*4+3] = uint8(rng.IntN(256))
	}
	return ui.NewBitmap(img)
}()

// paintGrain lays the grain dark over a light look and light over a dark
// one. While paging between them both are laid, the light one shifted by
// half a tile so that their specks do not fall on each other and cancel
// out, each at the square root of its share: the grain's strength, which
// goes as the square of its opacity, stays as it is all the way.
func paintGrain(p *ui.Painter, r ui.Rect, radius float32, amount float64, darkness float32) {
	if amount <= 0 {
		return
	}
	a := float32(amount)
	if darkness < 1 {
		paintGrainTint(p, r, radius, black.Alpha(a*0.09*sqrt32(1-darkness)), false)
	}
	if darkness > 0 {
		paintGrainTint(p, r, radius, white.Alpha(a*0.10*sqrt32(darkness)), true)
	}
}

func sqrt32(v float32) float32 { return float32(math.Sqrt(float64(v))) }

// paintGrainTint tiles the grain over r, one texel to a device pixel,
// shifted by half a tile when shift is set.
func paintGrainTint(p *ui.Painter, r ui.Rect, radius float32, tint ui.Color, shift bool) {
	// ImageRegion treats a zero Tint as no filter, drawing the white
	// bitmap at full strength. A fading black tint can round to zero;
	// skip it once invisible instead of flashing the original grain.
	if tint.A == 0 {
		return
	}
	bw, bh := grain.Size()
	scale := max(p.Scale(), 1)
	tw, th := float32(bw)/scale, float32(bh)/scale
	x0, y0 := r.X, r.Y
	if shift {
		x0, y0 = x0-tw/2, y0-th/2
	}
	p.Clip(r, radius, func() {
		for y := y0; y < r.Y+r.H; y += th {
			for x := x0; x < r.X+r.W; x += tw {
				p.ImageRegion(grain, ui.Rect{W: float32(bw), H: float32(bh)}, ui.Rect{X: x, Y: y, W: tw, H: th}, ui.ImageOptions{Tint: tint})
			}
		}
	})
}

// spaceTheme is the window's chrome in the space's look, as Arc paints its
// whole window: light or dark as the look is, whatever the system shows,
// with the look's ink and accent. The document's card uses its own white
// paper theme (documentTheme).
func spaceTheme(base *ui.Theme, l spaceLook) *ui.Theme {
	t := mixThemes(ui.LightTheme(), ui.DarkTheme(), l.darkness)
	t.Dark = l.Dark
	t.Font, t.FontSize, t.Spacing, t.ScrollbarWidth = base.Font, base.FontSize, base.Spacing, base.ScrollbarWidth
	t.Text, t.TextMuted = l.text, l.muted
	acc := l.accent
	t.Accent = acc
	t.AccentHover = acc.Mix(white, 0.12)
	t.AccentPressed = acc.Mix(black, 0.15)
	t.Focus = acc.Alpha(0.55)
	t.Selection = acc.Alpha(0.28)
	t.Radius = 8
	return &t
}

// mixThemes is the theme f of the way from x to y, color by color.
func mixThemes(x, y *ui.Theme, f float32) ui.Theme {
	if f <= 0 {
		return *x
	}
	if f >= 1 {
		return *y
	}
	out := *x
	for _, c := range []struct{ out, x, y *ui.Color }{
		{&out.Background, &x.Background, &y.Background}, {&out.Surface, &x.Surface, &y.Surface},
		{&out.SurfaceHover, &x.SurfaceHover, &y.SurfaceHover}, {&out.SurfacePressed, &x.SurfacePressed, &y.SurfacePressed},
		{&out.Border, &x.Border, &y.Border}, {&out.Text, &x.Text, &y.Text}, {&out.TextMuted, &x.TextMuted, &y.TextMuted},
		{&out.Accent, &x.Accent, &y.Accent}, {&out.AccentHover, &x.AccentHover, &y.AccentHover},
		{&out.AccentPressed, &x.AccentPressed, &y.AccentPressed}, {&out.AccentText, &x.AccentText, &y.AccentText},
		{&out.Danger, &x.Danger, &y.Danger}, {&out.Warning, &x.Warning, &y.Warning}, {&out.Success, &x.Success, &y.Success},
		{&out.Selection, &x.Selection, &y.Selection}, {&out.Focus, &x.Focus, &y.Focus},
		{&out.Inverse, &x.Inverse, &y.Inverse}, {&out.InverseText, &x.InverseText, &y.InverseText},
		{&out.Scrollbar, &x.Scrollbar, &y.Scrollbar},
	} {
		*c.out = mixColor(*c.x, *c.y, f)
	}
	return out
}

// darknessOf is how dark a theme is, from its background: 0 for a light
// one, 1 for a dark one, and between while two spaces' looks are mixed.
func darknessOf(t *ui.Theme) float32 {
	b := t.Background
	l := (float32(b.R) + float32(b.G) + float32(b.B)) / (3 * 255)
	return min(max((0.9-l)/0.7, 0), 1)
}

// pick is light on a light theme and dark on a dark one, mixed by how
// dark the theme is, so that chrome mixed between two spaces' looks
// changes gradually.
func pick(t *ui.Theme, light, dark ui.Color) ui.Color {
	return mixColor(light, dark, darknessOf(t))
}

// glass is the fill of what is chosen on the chrome: the document shown,
// as Arc's current tab (Cra's selectedFill).
func glass(t *ui.Theme) ui.Color {
	return pick(t, white.Alpha(0.74), white.Alpha(0.13))
}

// glassHover is the brighter chrome button fill under the pointer.
func glassHover(t *ui.Theme) ui.Color {
	return pick(t, white.Alpha(0.90), white.Alpha(0.20))
}

// separator is the hairline between the list's pinned and the rest.
func separator(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.09), white.Alpha(0.12))
}

// hoverFill is the fill of a row under the pointer on the chrome.
func hoverFill(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.045), white.Alpha(0.07))
}

// closedIconAlpha and closedInk dim a pinned document that is closed, as
// Zen dims an unloaded pinned tab, so the open ones stand out beside them.
const closedIconAlpha = 0.5

func closedInk(t *ui.Theme) ui.Color { return t.Text.Alpha(0.55) }

// closeMarkInk is the ink of a row's close button: Arc's row glyph tone,
// a touch brighter on dark chrome.
func closeMarkInk(t *ui.Theme) ui.Color {
	return pick(t, t.Text.Alpha(0.55), white.Alpha(0.6))
}

// docPalette are the colors of documents' icons (documentmap.go): quiet hues
// spread around the wheel, each dark enough to read on its own tint.
var docPalette = []ui.Color{
	ui.RGB(0x3B, 0x82, 0xF6), // blue
	ui.RGB(0x63, 0x66, 0xF1), // indigo
	ui.RGB(0x8B, 0x5C, 0xF6), // violet
	ui.RGB(0xD9, 0x46, 0xEF), // fuchsia
	ui.RGB(0xEC, 0x48, 0x99), // pink
	ui.RGB(0xF4, 0x3F, 0x5E), // rose
	ui.RGB(0xEA, 0x58, 0x0C), // orange
	ui.RGB(0xCA, 0x8A, 0x04), // amber
	ui.RGB(0x65, 0xA3, 0x0D), // lime
	ui.RGB(0x16, 0xA3, 0x4A), // green
	ui.RGB(0x0D, 0x94, 0x88), // teal
	ui.RGB(0x08, 0x91, 0xB2), // cyan
}

// docIconInk is the quiet monochrome tone of file-type icons in the sidebar,
// toolbar, and cards, following the chrome's ink without noisy badge fills.
func docIconInk(t *ui.Theme) ui.Color {
	return pick(t, t.Text.Alpha(0.62), white.Alpha(0.68))
}

// previewLook are the colors of the card a folder or a document shows
// under the pointer (preview.go).
type previewLook struct {
	fill, title, muted, row, hairline, outline, rim, shadow ui.Color
}

// previewColors are the card's colors in the space's look: the face of the
// floating sidebar, lightened on a light theme and darkened on a dark one,
// with the theme's ink and hairlines, so the card sits in the space as its
// sidebar does.
func previewColors(t *ui.Theme, l spaceLook) previewLook {
	face := l.opaqueTop()
	if t.Dark {
		return previewLook{
			fill: face.Mix(black, 0.25), title: t.Text, muted: t.TextMuted,
			row: white.Alpha(0.08), hairline: white.Alpha(0.1),
			outline: black.Alpha(0.4), rim: white.Alpha(0.12), shadow: black.Alpha(0.35),
		}
	}
	return previewLook{
		fill: face.Mix(white, 0.72), title: t.Text, muted: t.TextMuted,
		row: black.Alpha(0.05), hairline: black.Alpha(0.08),
		outline: black.Alpha(0.12), rim: white.Alpha(0.7), shadow: black.Alpha(0.16),
	}
}

// favoriteFill is the fill of a favorite's tile, as Cra measures Arc's:
// at rest a little darker than the sidebar (lighter in the dark), darker
// still under the pointer, and the open favorite light.
func favoriteFill(t *ui.Theme, open, hovered bool) ui.Color {
	switch {
	case open:
		return pick(t, white.Alpha(0.38), white.Alpha(0.13))
	case hovered:
		return pick(t, black.Alpha(0.09), white.Alpha(0.15))
	}
	return pick(t, black.Alpha(0.045), white.Alpha(0.08))
}

// favoriteRim is the 2 DIP rim of the open favorite's tile.
func favoriteRim(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.17), white.Alpha(0.14))
}

// dragCardLook are the colors of a sidebar row lifted on its floating card
// while dragged or settling back into place (treedrag.go).
type dragCardLook struct {
	fill, rim, shadow, badgeFill, badgeText ui.Color
}

func dragCardColors(t *ui.Theme, l spaceLook) dragCardLook {
	face := l.opaqueTop()
	if t.Dark {
		return dragCardLook{
			fill:      face.Mix(white, 0.12).Alpha(0.96),
			rim:       white.Alpha(0.16),
			shadow:    black.Alpha(0.42),
			badgeFill: white.Alpha(0.15),
			badgeText: t.Text,
		}
	}
	return dragCardLook{
		fill:      face.Mix(white, 0.86).Alpha(0.97),
		rim:       black.Alpha(0.10),
		shadow:    black.Alpha(0.16),
		badgeFill: black.Alpha(0.08),
		badgeText: t.Text,
	}
}

// dashedSlotColors are the fill and dashed outline of an insertion slot or
// new-document row in the sidebar, scaled by strength in [0, 1].
func dashedSlotColors(t *ui.Theme, strength float32) (fill, border ui.Color) {
	s := min(max(strength, 0), 1)
	fill = pick(t, black.Alpha(0.035*s), white.Alpha(0.055*s))
	border = pick(t, black.Alpha(0.14+0.18*s), white.Alpha(0.15+0.20*s))
	return fill, border
}

func scaleAlpha(c ui.Color, f float32) ui.Color {
	return c.Alpha(float32(c.A) / 255 * min(max(f, 0), 1))
}

// field is the fill of the address field.
func field(t *ui.Theme) ui.Color {
	return pick(t, white.Alpha(0.45), white.Alpha(0.08))
}

// librarySearch is the fill of the library's search field: a faint shade
// of the chrome's ink.
func librarySearch(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.05), white.Alpha(0.07))
}

// pluginGlassSheen, pluginCardRimGradient and paintPluginGlassCard paint a
// translucent frosted glass card in the library: an angled white frost sheen
// with fine sandblasted grain and a directional specular rim, letting the
// space's color glow softly through instead of turning opaque white.
func pluginGlassSheen(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 140,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.56), white.Alpha(0.14)), At: 0},
			{Color: pick(t, white.Alpha(0.28), white.Alpha(0.06)), At: 0.52},
			{Color: pick(t, white.Alpha(0.42), white.Alpha(0.10)), At: 1},
		},
	}
}

func pluginCardRimGradient(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 140,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.95), white.Alpha(0.28)), At: 0},
			{Color: pick(t, white.Alpha(0.28), white.Alpha(0.07)), At: 0.5},
			{Color: pick(t, white.Alpha(0.68), white.Alpha(0.18)), At: 1},
		},
	}
}

func paintPluginGlassCard(p *ui.Painter, t *ui.Theme, r ui.Rect, radius float32) {
	p.FillGradient(r, pluginGlassSheen(t), radius)
	paintGrainTint(p, r, radius, pick(t, white.Alpha(0.07), white.Alpha(0.04)), false)
}

// pluginCardShadow is the soft ambient shadow under a glass plugin card.
func pluginCardShadow(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.08), black.Alpha(0.30))
}

// pluginTileSheen and pluginTileRim paint the frosted icon squircle inside
// a glass plugin card.
func pluginTileSheen(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 145,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.66), white.Alpha(0.16)), At: 0},
			{Color: pick(t, white.Alpha(0.36), white.Alpha(0.07)), At: 1},
		},
	}
}

func pluginTileRim(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 145,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.92), white.Alpha(0.26)), At: 0},
			{Color: pick(t, white.Alpha(0.35), white.Alpha(0.08)), At: 1},
		},
	}
}

// pluginButtonSheen and pluginButtonRimGradient paint frosted pill buttons
// inside a glass plugin card.
func pluginButtonSheen(t *ui.Theme, hovered, pressed bool) ui.LinearGradient {
	switch {
	case pressed:
		return ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: pick(t, white.Alpha(0.42), white.Alpha(0.08)), At: 0},
				{Color: pick(t, white.Alpha(0.52), white.Alpha(0.12)), At: 1},
			},
		}
	case hovered:
		return ui.LinearGradient{
			Angle: 155,
			Stops: []ui.GradientStop{
				{Color: pick(t, white.Alpha(0.84), white.Alpha(0.24)), At: 0},
				{Color: pick(t, white.Alpha(0.58), white.Alpha(0.14)), At: 1},
			},
		}
	}
	return ui.LinearGradient{
		Angle: 155,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.68), white.Alpha(0.17)), At: 0},
			{Color: pick(t, white.Alpha(0.42), white.Alpha(0.09)), At: 1},
		},
	}
}

func pluginButtonRimGradient(t *ui.Theme) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: 145,
		Stops: []ui.GradientStop{
			{Color: pick(t, white.Alpha(0.95), white.Alpha(0.28)), At: 0},
			{Color: pick(t, white.Alpha(0.38), white.Alpha(0.10)), At: 1},
		},
	}
}

// cardShadow is the shadow under the content card.
func cardShadow(t *ui.Theme) ui.Color {
	return pick(t, black.Alpha(0.10), black.Alpha(0.35))
}

// documentTheme is the writing surface: white paper, or, while the system
// appearance is dark, dark paper, as a web page that follows
// prefers-color-scheme does in Arc whatever the space's own look.
func documentTheme(dark bool) *ui.Theme {
	if dark {
		return darkPaperTheme()
	}
	// The paper is a Feishu-style document theme.
	t := *ui.LightTheme()
	t.Font = "system-ui"
	t.Background = ui.Hex("#FFFFFF")
	t.Surface = ui.Hex("#F5F6F7")
	t.Text = ui.Hex("#1F2329")
	t.TextMuted = ui.Hex("#646A73")
	t.Border = ui.Hex("#DEE0E3")
	t.Accent = ui.Hex("#336DF4")
	t.Selection = ui.Hex("#1456F02E")
	t.Focus = t.Accent.Alpha(0.55)
	return &t
}

// darkPaperTheme is the paper of Feishu's dark document theme: a near-black
// sheet, softened white text and a lighter blue.
func darkPaperTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Font = "system-ui"
	t.Background = ui.Hex("#1F2023")
	t.Surface = ui.Hex("#2A2B2F")
	t.Text = ui.Hex("#E3E4E7")
	t.TextMuted = ui.Hex("#A2A5AB")
	t.Border = ui.Hex("#393B40")
	t.Accent = ui.Hex("#4C88FF")
	t.Selection = ui.Hex("#4C88FF4D")
	t.Focus = t.Accent.Alpha(0.55)
	return &t
}

func styleColor(s string) (ui.Color, bool) {
	c, ok := prefs.ParseColor(s)
	if !ok {
		return ui.Color{}, false
	}
	return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}, true
}

func documentThemeWith(dark bool, cfg *prefs.StyleConfig) *ui.Theme {
	t := documentTheme(dark)
	if cfg == nil {
		return t
	}
	pal := cfg.Light
	selAlpha := float32(0.18)
	if dark {
		pal = cfg.Dark
		selAlpha = 0.30
	}
	if col, ok := styleColor(pal.Paper); ok {
		t.Background = col
	}
	if col, ok := styleColor(pal.Text); ok {
		t.Text = col
	}
	if col, ok := styleColor(pal.Muted); ok {
		t.TextMuted = col
	}
	if col, ok := styleColor(pal.Accent); ok {
		t.Accent = col
		t.AccentHover = col.Mix(white, 0.12)
		t.AccentPressed = col.Mix(black, 0.15)
		t.Focus = col.Alpha(0.55)
		t.Selection = col.Alpha(selAlpha)
	}
	if col, ok := styleColor(pal.TableLine); ok {
		t.Border = col
	}
	return t
}

func pageStyleWith(dark bool, cfg *prefs.StyleConfig) editor.Page {
	p := pageStyle(dark)
	if cfg == nil {
		return p
	}
	if cfg.BoldWeight > 0 {
		p.BoldWeight = cfg.BoldWeight
	}
	if cfg.HeadingWeight > 0 {
		p.HeadingWeight = cfg.HeadingWeight
	}
	if cfg.TableAlign != "" {
		p.TableAlign = cfg.TableAlign
	}
	if cfg.TableHeaderAlign != "" {
		p.TableHeaderAlign = cfg.TableHeaderAlign
	}
	if cfg.TableHeaderWeight > 0 {
		p.TableHeaderWeight = cfg.TableHeaderWeight
	}
	pal := cfg.Light
	if dark {
		pal = cfg.Dark
	}
	if col, ok := styleColor(pal.Paper); ok && col.A == 255 {
		p.Popover = col
	}
	if col, ok := styleColor(pal.Muted); ok {
		p.Caption = col
	}
	if col, ok := styleColor(pal.HeadingText); ok {
		p.HeadingText = col
	}
	if col, ok := styleColor(pal.BoldText); ok {
		p.BoldText = col
	}
	if col, ok := styleColor(pal.Accent); ok {
		p.Marker = col
		p.CodeHover = col
		pillAlpha := float32(0.14)
		if dark {
			pillAlpha = 0.20
		}
		p.CodeCard.ActivePillFill = col.Alpha(pillAlpha)
		p.CodeCard.ActivePillInk = col
	}
	if col, ok := styleColor(pal.TableHeader); ok {
		p.TableHeader = col
	}
	if col, ok := styleColor(pal.TableHeaderText); ok {
		p.TableHeaderText = col
	}
	if col, ok := styleColor(pal.TableLine); ok {
		p.TableLine = col
	}
	if col, ok := styleColor(pal.TableStripe); ok {
		p.TableStripe = col
	}
	if col, ok := styleColor(pal.Highlight); ok {
		p.HighlightDefault = col
	}
	for k, v := range pal.Highlights {
		if col, ok := styleColor(v); ok {
			p.Highlights[k] = col
		}
	}
	for k, v := range pal.TextColors {
		if col, ok := styleColor(v); ok {
			p.TextColors[k] = col
		}
	}
	for k, v := range pal.CellFills {
		if col, ok := styleColor(v); ok {
			p.CellFills[k] = col
		}
	}
	codeOverridden := false
	if col, ok := styleColor(pal.CodeFill); ok {
		p.CodeFill = col
		codeOverridden = true
	}
	if col, ok := styleColor(pal.CodeBorder); ok {
		p.CodeBorder = col
		codeOverridden = true
	}
	if col, ok := styleColor(pal.CodeText); ok {
		p.CodeText = col
		codeOverridden = true
	}
	if codeOverridden {
		if dark {
			p.CodeCard.HeaderFill = p.CodeFill.Mix(white, 0.035)
			p.CodeCard.HeaderDivider = p.CodeBorder
			p.CodeCard.BorderHover = p.CodeBorder.Mix(white, 0.18)
			p.CodeCard.HeaderInk = p.CodeText.Alpha(0.84)
			p.CodeCard.HeaderMuted = p.CodeText.Alpha(0.58)
			p.CodeCard.LineNumber = p.CodeText.Alpha(0.38)
			p.CodeCard.DotRest = p.CodeBorder.Mix(white, 0.12)
		} else {
			p.CodeCard.HeaderFill = p.CodeFill.Mix(black, 0.032)
			p.CodeCard.HeaderDivider = p.CodeBorder
			p.CodeCard.BorderHover = p.CodeBorder.Mix(p.CodeText, 0.22)
			p.CodeCard.HeaderInk = p.CodeText.Alpha(0.78)
			p.CodeCard.HeaderMuted = p.CodeText.Alpha(0.55)
			p.CodeCard.LineNumber = p.CodeText.Alpha(0.42)
			p.CodeCard.DotRest = p.CodeBorder.Mix(p.CodeText, 0.14)
		}
	}
	if col, ok := styleColor(pal.InlineCodeFill); ok {
		p.InlineFill = col
	}
	if col, ok := styleColor(pal.InlineCodeText); ok {
		p.InlineText = col
	}
	if col, ok := styleColor(pal.InlineTexFill); ok {
		p.InlineTexFill = col
	}
	if col, ok := styleColor(pal.TexBlockFill); ok {
		p.TexBlockFill = col
	}
	if col, ok := styleColor(pal.QuoteBar); ok {
		p.QuoteBar = col
	}
	return p
}

// pageStyle are the page's colors beyond the theme, from the same Feishu
// document theme: blue list markers, gray code blocks with line numbers,
// and callouts tinted with a matching border. Dark paper has its own.
func pageStyle(dark bool) editor.Page {
	if dark {
		p := darkPageStyle()
		p.ImageShadow = ui.Hex("#00000026")
		return p
	}
	return editor.Page{
		ImageShadow: ui.Hex("#00000014"),
		MathBorder:  ui.Hex("#DEE0E3"),
		MathShadow:  ui.Hex("#0000001F"),
		Marker:      ui.Hex("#1456F0"),
		Caption:     ui.Hex("#646A73"),
		Placeholder: ui.Hex("#BBBFC4"),
		TaskBorder:  ui.Hex("#00000038"),
		TaskDone:    ui.Hex("#646A73B3"),
		QuoteBar:    ui.Hex("#BBBFC4"),
		Rule:        ui.Hex("#1F232926"),
		CodeFill:    ui.Hex("#F8F9FB"),
		CodeBorder:  ui.Hex("#E2E5EC"),
		CodeText:    ui.Hex("#24292F"),
		CodeHover:   ui.Hex("#336DF4"),
		CodeCard: editor.CodeCardStyle{
			Shadow:         ui.Hex("#0F172A0D"),
			InnerRim:       ui.Hex("#FFFFFFCC"),
			BorderHover:    ui.Hex("#C8CFD9"),
			HeaderFill:     ui.Hex("#F1F3F7"),
			HeaderDivider:  ui.Hex("#E3E6EE"),
			HeaderInk:      ui.Hex("#4B5262"),
			HeaderMuted:    ui.Hex("#7A8291"),
			PillFill:       ui.Hex("#1F232908"),
			PillHover:      ui.Hex("#1F232912"),
			ActivePillFill: ui.Hex("#336DF41A"),
			ActivePillInk:  ui.Hex("#245BDB"),
			BadgeFill:      ui.Hex("#1F23290D"),
			CopiedFill:     ui.Hex("#16A34A17"),
			CopiedInk:      ui.Hex("#15803D"),
			DotRest:        ui.Hex("#D2D6DF"),
			DotClose:       ui.Hex("#FF5F56"),
			DotMinimize:    ui.Hex("#FFBD2E"),
			DotExpand:      ui.Hex("#27C93F"),
			DotRim:         ui.Hex("#00000014"),
			LineNumber:     ui.Hex("#98A0AE"),
			PreviewHover:   ui.Hex("#1F232909"),
		},
		InlineFill:  ui.Hex("#F2F3F5"),
		InlineText:  ui.Hex("#2B2F36"),
		TableLine:   ui.Hex("#DEE0E3"),
		TableHeader: ui.Hex("#F2F3F5"),
		Hover:       ui.Hex("#1F232914"),
		TurnActive:  ui.Hex("#E0E9FF"),
		// Table bars and the selected line, from the same theme's tokens.
		BarFill:      ui.Hex("#EFF0F1"),
		BarHover:     ui.Hex("#DEE0E3"),
		BarSelected:  ui.Hex("#C5D3FB"),
		CellSelected: ui.Hex("#1456F01A"),
		Danger:       ui.Hex("#F54A45"),
		DangerCell:   ui.Hex("#FEF0F0"),
		OnMarker:     ui.Hex("#FFFFFF"),
		// Cell fills: the theme's block backgrounds, light then medium.
		CellFills: map[string]ui.Color{
			"light-gray": ui.Hex("#F5F6F7E6"), "light-red": ui.Hex("#FEF1F1"), "light-orange": ui.Hex("#FFF5EB"),
			"light-yellow": ui.Hex("#FEFFF0"), "light-green": ui.Hex("#F0FBEF"), "light-blue": ui.Hex("#F0F4FF"),
			"light-purple": ui.Hex("#F6F1FE"), "medium-gray": ui.Hex("#F2F3F5"), "gray": ui.Hex("#EFF0F1"),
			"red": ui.Hex("#FDE2E2"), "orange": ui.Hex("#FEEAD2"), "yellow": ui.Hex("#FFFFCC"), "green": ui.Hex("#D9F5D6"),
			"blue": ui.Hex("#E1EAFF"), "purple": ui.Hex("#ECE2FE"),
		},
		FindMatch:   ui.Hex("#FFF67ACC"),
		FindCurrent: ui.Hex("#FFA53D"),
		// Text colors and highlights, by document.TextColors and
		// document.TextHighlights name.
		TextColors: map[string]ui.Color{
			"gray": ui.Hex("#8F959E"), "red": ui.Hex("#D83931"), "orange": ui.Hex("#DE7802"), "yellow": ui.Hex("#DC9B04"),
			"green": ui.Hex("#2EA121"), "blue": ui.Hex("#245BDB"), "purple": ui.Hex("#6425D0"),
		},
		Highlights: map[string]ui.Color{
			"light-gray": ui.Hex("#F2F3F5"), "light-red": ui.Hex("#FBBFBC"), "light-orange": ui.Hex("#FED4A4CC"),
			"light-yellow": ui.Hex("#FFF67ACC"), "light-green": ui.Hex("#B7EDB1CC"), "light-blue": ui.Hex("#BACEFDB3"),
			"light-purple": ui.Hex("#CDB2FAB3"), "medium-gray": ui.Hex("#DEE0E3CC"), "gray": ui.Hex("#BBBFC4"),
			"red": ui.Hex("#F76964"), "orange": ui.Hex("#FFA53D"), "yellow": ui.Hex("#FFE928"), "green": ui.Hex("#62D256"),
			"blue": ui.Hex("#4E83FD8C"), "purple": ui.Hex("#935AF68C"),
		},
		Popover: ui.Hex("#FFFFFF"),
		// The slash menu tints its rows by block family.
		Tints: map[string]ui.Color{
			"blue": ui.Hex("#336DF4"), "indigo": ui.Hex("#5B65F5"), "green": ui.Hex("#35BD4B"),
			"orange": ui.Hex("#FF811A"), "teal": ui.Hex("#2DBEAB"), "yellow": ui.Hex("#FFC60A"), "wathet": ui.Hex("#1295CA"),
		},
		Tokens: editor.CodeTokens{
			Comment:   ui.Hex("#848D97"),
			Keyword:   ui.Hex("#CF222E"),
			String:    ui.Hex("#0A6847"),
			Number:    ui.Hex("#7C3AED"),
			Type:      ui.Hex("#0550AE"),
			Function:  ui.Hex("#8250DF"),
			Constant:  ui.Hex("#B45309"),
			Decorator: ui.Hex("#C026D3"),
			Operator:  ui.Hex("#57606A"),
		},
		// Keyed as document.CalloutColors: the GitHub alert tones in
		// Feishu's light callout fills, borders and text colors.
		Callouts: map[string]editor.Callout{
			"":       {Fill: ui.Hex("#F0F4FF"), Border: ui.Hex("#BACEFD"), Icon: ui.Hex("#245BDB")},
			"green":  {Fill: ui.Hex("#F0FBEF"), Border: ui.Hex("#B7EDB1"), Icon: ui.Hex("#2EA121")},
			"purple": {Fill: ui.Hex("#F6F1FE"), Border: ui.Hex("#CDB2FA"), Icon: ui.Hex("#6425D0")},
			"yellow": {Fill: ui.Hex("#FFF5EB"), Border: ui.Hex("#FED4A4"), Icon: ui.Hex("#DE7802")},
			"red":    {Fill: ui.Hex("#FEF1F1"), Border: ui.Hex("#FBBFBC"), Icon: ui.Hex("#D83931")},
		},
		Whiteboard: editor.WhiteboardStyle{
			Canvas:       ui.Hex("#FFFFFF"),
			Grid:         ui.Hex("#1F232914"),
			IslandFill:   ui.Hex("#FFFFFFF2"),
			IslandBorder: ui.Hex("#DEE0E3"),
			IslandShadow: ui.Hex("#1F23291C"),
			ActiveFill:   ui.Hex("#ECEAFF"),
			ActiveInk:    ui.Hex("#5B5BD6"),
			Selection:    ui.Hex("#5B5BD6"),
			HandleFill:   ui.Hex("#FFFFFF"),
			Guide:        ui.Hex("#E03131"),
			NoteFill:     ui.Hex("#FFF9DB"),
			NoteBorder:   ui.Hex("#F08C00"),
			FrameStroke:  ui.Hex("#C5C9D0"),
			FrameLabel:   ui.Hex("#646A73"),
			Strokes: map[string]ui.Color{
				"ink":    ui.Hex("#1E1E1E"),
				"gray":   ui.Hex("#6B7280"),
				"red":    ui.Hex("#E03131"),
				"orange": ui.Hex("#F08C00"),
				"green":  ui.Hex("#2F9E44"),
				"blue":   ui.Hex("#1971C2"),
				"purple": ui.Hex("#6741D9"),
			},
			Fills: map[string]ui.Color{
				"ink":    ui.Hex("#E9ECEF"),
				"gray":   ui.Hex("#E5E7EB"),
				"red":    ui.Hex("#FFC9C9"),
				"orange": ui.Hex("#FFEC99"),
				"green":  ui.Hex("#B2F2BB"),
				"blue":   ui.Hex("#A5D8FF"),
				"purple": ui.Hex("#D0BFFF"),
			},
		},
	}
}

// searchMark marks the query in the command bar's text hits: the find
// box's yellow, and in a dark theme a dimmer one that keeps light text
// readable.
func searchMark(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Warning.Alpha(0.3)
	}
	return pageStyle(false).FindMatch
}

// darkPageStyle is pageStyle for dark paper. Fills are deep tints of the
// light theme's hues and text colors are lifted, so that what a document
// keeps by name (text colors, highlights, cell fills, callout tones) reads
// as the same color on either paper.
func darkPageStyle() editor.Page {
	return editor.Page{
		MathBorder:  ui.Hex("#393B40"),
		MathShadow:  ui.Hex("#00000059"),
		Marker:      ui.Hex("#4C88FF"),
		Caption:     ui.Hex("#A2A5AB"),
		Placeholder: ui.Hex("#61646B"),
		TaskBorder:  ui.Hex("#FFFFFF4D"),
		TaskDone:    ui.Hex("#BCC0C7"),
		QuoteBar:    ui.Hex("#9A9FA8"),
		Rule:        ui.Hex("#FFFFFF26"),
		CodeFill:    ui.Hex("#16171B"),
		CodeBorder:  ui.Hex("#2C2F37"),
		CodeText:    ui.Hex("#E5E7EB"),
		CodeHover:   ui.Hex("#5B93FF"),
		CodeCard: editor.CodeCardStyle{
			Shadow:         ui.Hex("#00000042"),
			InnerRim:       ui.Hex("#FFFFFF10"),
			BorderHover:    ui.Hex("#3F4452"),
			HeaderFill:     ui.Hex("#1C1E24"),
			HeaderDivider:  ui.Hex("#282B34"),
			HeaderInk:      ui.Hex("#C9CDD6"),
			HeaderMuted:    ui.Hex("#858B98"),
			PillFill:       ui.Hex("#FFFFFF0A"),
			PillHover:      ui.Hex("#FFFFFF14"),
			ActivePillFill: ui.Hex("#4C88FF29"),
			ActivePillInk:  ui.Hex("#79ACFF"),
			BadgeFill:      ui.Hex("#FFFFFF12"),
			CopiedFill:     ui.Hex("#22C55E24"),
			CopiedInk:      ui.Hex("#4ADE80"),
			DotRest:        ui.Hex("#383C47"),
			DotClose:       ui.Hex("#FF5F56"),
			DotMinimize:    ui.Hex("#FFBD2E"),
			DotExpand:      ui.Hex("#27C93F"),
			DotRim:         ui.Hex("#FFFFFF1A"),
			LineNumber:     ui.Hex("#585E6D"),
			PreviewHover:   ui.Hex("#FFFFFF09"),
		},
		InlineFill:   ui.Hex("#303136"),
		InlineText:   ui.Hex("#D5D7DB"),
		TableLine:    ui.Hex("#393B40"),
		TableHeader:  ui.Hex("#28292D"),
		Hover:        ui.Hex("#FFFFFF14"),
		TurnActive:   ui.Hex("#22355C"),
		BarFill:      ui.Hex("#2E3034"),
		BarHover:     ui.Hex("#3E4046"),
		BarSelected:  ui.Hex("#2E4D8F"),
		CellSelected: ui.Hex("#4C88FF2E"),
		Danger:       ui.Hex("#F76964"),
		DangerCell:   ui.Hex("#4A2627"),
		OnMarker:     ui.Hex("#FFFFFF"),
		CellFills: map[string]ui.Color{
			"light-gray": ui.Hex("#FFFFFF0D"), "light-red": ui.Hex("#3B2527"), "light-orange": ui.Hex("#3B2D21"),
			"light-yellow": ui.Hex("#37341F"), "light-green": ui.Hex("#22342A"), "light-blue": ui.Hex("#222D44"),
			"light-purple": ui.Hex("#2E2640"), "medium-gray": ui.Hex("#FFFFFF14"), "gray": ui.Hex("#FFFFFF1F"),
			"red": ui.Hex("#572B2C"), "orange": ui.Hex("#573D22"), "yellow": ui.Hex("#545023"), "green": ui.Hex("#264D2D"),
			"blue": ui.Hex("#253D6B"), "purple": ui.Hex("#3D2E63"),
		},
		FindMatch:   ui.Hex("#FFE92859"),
		FindCurrent: ui.Hex("#C9761E"),
		TextColors: map[string]ui.Color{
			"gray": ui.Hex("#8F959E"), "red": ui.Hex("#F76964"), "orange": ui.Hex("#FF9A2E"), "yellow": ui.Hex("#FFC60A"),
			"green": ui.Hex("#51C443"), "blue": ui.Hex("#5B93FF"), "purple": ui.Hex("#A57CF5"),
		},
		Highlights: map[string]ui.Color{
			"light-gray": ui.Hex("#FFFFFF1A"), "light-red": ui.Hex("#F7696440"), "light-orange": ui.Hex("#FFA53D40"),
			"light-yellow": ui.Hex("#FFE92840"), "light-green": ui.Hex("#62D25640"), "light-blue": ui.Hex("#4E83FD47"),
			"light-purple": ui.Hex("#935AF647"), "medium-gray": ui.Hex("#FFFFFF2E"), "gray": ui.Hex("#FFFFFF47"),
			"red": ui.Hex("#F7696480"), "orange": ui.Hex("#FFA53D80"), "yellow": ui.Hex("#FFE92873"), "green": ui.Hex("#62D25680"),
			"blue": ui.Hex("#4E83FD80"), "purple": ui.Hex("#935AF680"),
		},
		Popover: ui.Hex("#2A2B2F"),
		Tints: map[string]ui.Color{
			"blue": ui.Hex("#4C88FF"), "indigo": ui.Hex("#7880F7"), "green": ui.Hex("#45C95A"),
			"orange": ui.Hex("#FF9233"), "teal": ui.Hex("#35C9B5"), "yellow": ui.Hex("#FFC60A"), "wathet": ui.Hex("#2AA8DA"),
		},
		Tokens: editor.CodeTokens{
			Comment:   ui.Hex("#6E7681"),
			Keyword:   ui.Hex("#FF7B72"),
			String:    ui.Hex("#7EE787"),
			Number:    ui.Hex("#D2A8FF"),
			Type:      ui.Hex("#79C0FF"),
			Function:  ui.Hex("#C084FC"),
			Constant:  ui.Hex("#FFA657"),
			Decorator: ui.Hex("#F472B6"),
			Operator:  ui.Hex("#9CA3AF"),
		},
		Callouts: map[string]editor.Callout{
			"":       {Fill: ui.Hex("#222D44"), Border: ui.Hex("#2F4880"), Icon: ui.Hex("#5B93FF")},
			"green":  {Fill: ui.Hex("#22342A"), Border: ui.Hex("#2F5C38"), Icon: ui.Hex("#51C443")},
			"purple": {Fill: ui.Hex("#2E2640"), Border: ui.Hex("#4B3A76"), Icon: ui.Hex("#A57CF5")},
			"yellow": {Fill: ui.Hex("#3B2D21"), Border: ui.Hex("#694824"), Icon: ui.Hex("#FF9A2E")},
			"red":    {Fill: ui.Hex("#3B2527"), Border: ui.Hex("#6B3435"), Icon: ui.Hex("#F76964")},
		},
		Whiteboard: editor.WhiteboardStyle{
			Canvas:       ui.Hex("#1F2023"),
			Grid:         ui.Hex("#FFFFFF14"),
			IslandFill:   ui.Hex("#2A2B30F2"),
			IslandBorder: ui.Hex("#393B40"),
			IslandShadow: ui.Hex("#00000059"),
			ActiveFill:   ui.Hex("#373262"),
			ActiveInk:    ui.Hex("#A5A1FF"),
			Selection:    ui.Hex("#8B85FF"),
			HandleFill:   ui.Hex("#1F2023"),
			Guide:        ui.Hex("#FF6B6B"),
			NoteFill:     ui.Hex("#352B1D"),
			NoteBorder:   ui.Hex("#F59F00"),
			FrameStroke:  ui.Hex("#50535B"),
			FrameLabel:   ui.Hex("#A2A5AB"),
			Strokes: map[string]ui.Color{
				"ink":    ui.Hex("#E3E4E7"),
				"gray":   ui.Hex("#9CA3AF"),
				"red":    ui.Hex("#FF8787"),
				"orange": ui.Hex("#FFC078"),
				"green":  ui.Hex("#69DB7C"),
				"blue":   ui.Hex("#74C0FC"),
				"purple": ui.Hex("#B197FC"),
			},
			Fills: map[string]ui.Color{
				"ink":    ui.Hex("#34363C"),
				"gray":   ui.Hex("#3F4148"),
				"red":    ui.Hex("#592B2B"),
				"orange": ui.Hex("#523B1E"),
				"green":  ui.Hex("#22462E"),
				"blue":   ui.Hex("#213B58"),
				"purple": ui.Hex("#3B2D59"),
			},
		},
	}
}

// whiteboardSVGPalette converts editor.WhiteboardStyle tokens into a pure Go SVG palette.
func whiteboardSVGPalette(wb editor.WhiteboardStyle) whiteboard.Palette {
	hex := func(c ui.Color) string {
		s := c.SRGB()
		return fmt.Sprintf("#%02X%02X%02X", s.R, s.G, s.B)
	}
	pal := whiteboard.Palette{
		Background: hex(wb.Canvas),
		NoteFill:   hex(wb.NoteFill),
		NoteBorder: hex(wb.NoteBorder),
		FrameLabel: hex(wb.FrameLabel),
		Strokes:    make(map[string]string, len(wb.Strokes)),
		Fills:      make(map[string]string, len(wb.Fills)),
	}
	for k, v := range wb.Strokes {
		pal.Strokes[k] = hex(v)
	}
	for k, v := range wb.Fills {
		pal.Fills[k] = hex(v)
	}
	return pal
}

// bannerLook are the colors of the update banners above the spaces
// (updateview.go), after Cra's BannerPalette.
type bannerLook struct {
	// fill and hover grade from the card's top-left to its bottom-right.
	fill, hover                [2]ui.Color
	title, secondary, tertiary ui.Color
	accent, icon, hoverIcon    ui.Color
	heart, tile                ui.Color
}

// bannerColors take the banner's colors from the space, as Cra measures
// Arc's on its purple space: a white card fading toward the bottom right,
// text a dark tint of the space, the heart a paler space color, icons the
// space color. On a pale space those tones would vanish into the white
// card, so their brightness is capped where the icon keeps the purple
// space's contrast on white.
func bannerColors(l spaceLook) bannerLook {
	h, s, v := space.HSB(0.55, 0.45, 0.75) // a purple, for a space without one
	if space.ValidHex(l.Look.Accent) {
		h, s, v = space.HSB(space.Components(l.Look.Accent))
	}
	hsb := func(s, v float64, a float32) ui.Color {
		r, g, b := space.FromHSB(h, min(max(s, 0), 1), min(max(v, 0), 1))
		return ui.RGBA(uint8(math.Round(r*255)), uint8(math.Round(g*255)), uint8(math.Round(b*255)), a)
	}
	lin := func(x float64) float64 {
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	iconLum := func(v float64) float64 {
		r, g, b := space.FromHSB(h, min(s*0.89, 1), min(v*0.913, 1))
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	}
	dark := l.Dark
	if !dark && iconLum(v) > 0.21 {
		lo, hi := 0.0, v
		for range 20 {
			m := (lo + hi) / 2
			if iconLum(m) > 0.21 {
				hi = m
			} else {
				lo = m
			}
		}
		v = lo
	}
	if dark {
		accent := hsb(s*0.55, 0.95, 1)
		return bannerLook{
			fill:  [2]ui.Color{white.Alpha(0.12), white.Alpha(0.07)},
			hover: [2]ui.Color{white.Alpha(0.16), white.Alpha(0.11)},
			title: l.text, secondary: l.text.Alpha(0.7), tertiary: l.text.Alpha(0.4),
			accent: accent, icon: accent, hoverIcon: hsb(s*0.4, 1, 1),
			heart: hsb(s*0.5, 0.95, 0.45), tile: white.Alpha(0.03),
		}
	}
	ink := hsb(s*1.2, 0.216, 1)
	return bannerLook{
		fill:  [2]ui.Color{white.Alpha(0.94), white.Alpha(0.58)},
		hover: [2]ui.Color{white.Alpha(0.96), white.Alpha(0.66)},
		title: ink, secondary: ink.Alpha(0.7), tertiary: ink.Alpha(0.36),
		accent: hsb(s*0.9, min(1, max(v, 0.55)*1.04), 1),
		icon:   hsb(s*0.89, v*0.913, 1), hoverIcon: hsb(s*1.28, v*0.78, 1),
		heart: hsb(s*0.735, v, 0.6), tile: black.Alpha(0.015),
	}
}

// toastLook are the colors of the update toast, as Cra's ShinyToast: a
// fill from the space's colors, top to bottom, with a darker outline.
type toastLook struct{ top, bottom, outline, text ui.Color }

func toastColors(l spaceLook) toastLook {
	var r, g, b float64
	n := 0
	for _, c := range l.Look.Colors {
		if space.ValidHex(c) {
			cr, cg, cb := space.Components(c)
			r, g, b, n = r+cr, g+cg, b+cb, n+1
		}
	}
	h, sat := 0.0, 0.0
	if n > 0 {
		h, sat, _ = space.HSB(r/float64(n), g/float64(n), b/float64(n))
	}
	hsb := func(s, v float64) ui.Color {
		r, g, b := space.FromHSB(h, s, v)
		return ui.RGB(uint8(math.Round(r*255)), uint8(math.Round(g*255)), uint8(math.Round(b*255)))
	}
	if l.Dark {
		s := min(0.76, sat*1.9)
		return toastLook{hsb(s, 0.40), hsb(s, 0.31), hsb(s, 0.24), white}
	}
	s := min(0.19, sat*0.3)
	return toastLook{hsb(s, 0.89), hsb(min(0.25, s*1.3), 0.85), hsb(s, 0.61), black}
}

// updaterButton is the update window's wide button, Arc's
// UpdaterButtonBackgroundColor: white, black in the dark.
func updaterButton(t *ui.Theme) ui.Color { return pick(t, white, black) }

// tourLook are the colors of the first-run tour (tour.go): the scrim over
// the window and the ring round what a step points at, and, for the
// pictures on its card, the space's own tint with a small mock of the
// window drawn in its ink and accent. alt and alt2 are the accent's hue
// turned, standing for other spaces' colors.
type tourLook struct {
	scrim      ui.Color
	scrimAlpha float32
	ring       ui.Color
	// ink draws the mock's bars and glyphs, panel its glass surfaces, and
	// paper and paperInk its sheet of writing.
	ink, panel        ui.Color
	paper, paperInk   ui.Color
	accent, alt, alt2 ui.Color
	shadow            ui.Color
}

func tourColors(l spaceLook) tourLook {
	acc := l.accent
	h, s, v := space.HSB(float64(acc.R)/255, float64(acc.G)/255, float64(acc.B)/255)
	// The other spaces' colors keep some color and light of their own
	// where the accent is nearly grey or nearly black.
	turned := func(by float64) ui.Color {
		r, g, b := space.FromHSB(h+by, min(max(s, 0.5), 0.75), min(max(v, 0.62), 0.9))
		return ui.RGB(uint8(math.Round(r*255)), uint8(math.Round(g*255)), uint8(math.Round(b*255)))
	}
	tl := tourLook{
		scrim: black, scrimAlpha: 0.42, ring: white,
		ink: l.text, panel: white.Alpha(0.78),
		paper: ui.Hex("#FFFFFF"), paperInk: ui.Hex("#1F2329"),
		accent: acc, alt: turned(140), alt2: turned(-95),
		shadow: black.Alpha(0.16),
	}
	if l.Dark {
		tl.scrimAlpha = 0.56
		tl.panel = white.Alpha(0.13)
		tl.paper, tl.paperInk = ui.Hex("#1F2023"), ui.Hex("#E3E4E7")
		tl.shadow = black.Alpha(0.4)
	}
	return tl
}

// qaCitationLook holds the color tokens for Q&A inline source chips,
// supporting claim highlights, the gliding preview card and the collapsible
// sources list, ported from Kokonut UI's ai-citations component (MIT).
type qaCitationLook struct {
	chipFill, chipHoverFill, chipActiveFill ui.Color
	chipInk, chipActiveInk                  ui.Color
	monoFill, monoInk, stackRing            ui.Color
	claimFill, claimLine                    ui.Color
	cardFill, cardBorder, cardShadow        ui.Color
	cardTitle, cardMuted                    ui.Color
	toggleInk, toggleHover, chevInk         ui.Color
	rowHover, rowTitle, rowMeta             ui.Color
	arrowInk, arrowHover                    ui.Color
}

func qaCitationColors(t *ui.Theme) qaCitationLook {
	return qaCitationLook{
		chipFill:       pick(t, black.Alpha(0.055), white.Alpha(0.10)),
		chipHoverFill:  pick(t, black.Alpha(0.10), white.Alpha(0.15)),
		chipActiveFill: pick(t, ui.Hex("#18181B"), white),
		chipInk:        pick(t, ui.Hex("#52525B"), ui.Hex("#D4D4D8")),
		chipActiveInk:  pick(t, white, ui.Hex("#18181B")),
		monoFill:       pick(t, ui.Hex("#E4E4E7"), ui.Hex("#3F3F46")),
		monoInk:        pick(t, ui.Hex("#52525B"), ui.Hex("#E4E4E7")),
		stackRing:      pick(t, white.Alpha(0.92), ui.Hex("#393B42")),
		claimFill:      pick(t, ui.Hex("#E0F2FE").Alpha(0.85), ui.Hex("#38BDF8").Alpha(0.16)),
		claimLine:      pick(t, ui.Hex("#38BDF8").Alpha(0.72), ui.Hex("#38BDF8").Alpha(0.52)),
		cardFill:       pick(t, white, ui.Hex("#18181B")),
		cardBorder:     pick(t, black.Alpha(0.10), white.Alpha(0.10)),
		cardShadow:     pick(t, black.Alpha(0.18), black.Alpha(0.42)),
		cardTitle:      pick(t, ui.Hex("#18181B"), ui.Hex("#F4F4F5")),
		cardMuted:      pick(t, ui.Hex("#71717A"), ui.Hex("#A1A1AA")),
		toggleInk:      pick(t, ui.Hex("#52525B"), ui.Hex("#D4D4D8")),
		toggleHover:    pick(t, black.Alpha(0.055), white.Alpha(0.10)),
		chevInk:        pick(t, ui.Hex("#71717A"), ui.Hex("#A1A1AA")),
		rowHover:       pick(t, black.Alpha(0.05), white.Alpha(0.06)),
		rowTitle:       pick(t, ui.Hex("#27272A"), ui.Hex("#E4E4E7")),
		rowMeta:        pick(t, ui.Hex("#71717A"), ui.Hex("#A1A1AA")),
		arrowInk:       pick(t, ui.Hex("#A1A1AA"), ui.Hex("#71717A")),
		arrowHover:     pick(t, ui.Hex("#52525B"), ui.Hex("#E4E4E7")),
	}
}

// qaCodePage returns the ray.so code card and syntax token palette for Space Q&A
// blocks, matching the surrounding panel appearance.
func qaCodePage(t *ui.Theme) editor.Page {
	return pageStyle(t.Dark)
}

// versionDiffHighlight returns the intra-line emphasis background behind
// changed grapheme clusters on green (added) or red (removed) diff rows.
func versionDiffHighlight(dark, added bool) ui.Color {
	if dark {
		if added {
			return ui.Hex("#4ADE80").Alpha(0.28)
		}
		return ui.Hex("#F87171").Alpha(0.28)
	}
	if added {
		return ui.Hex("#16A34A").Alpha(0.24)
	}
	return ui.Hex("#DC2626").Alpha(0.22)
}

// spaceModalTheme derives a Space-tinted theme for floating dialogs and merge
// workspaces so buttons, segmented controls, popovers, and scrollbars harmonize
// with the active Space's palette instead of rendering pure white or pure black.
func spaceModalTheme(base *ui.Theme, l spaceLook) *ui.Theme {
	cp := *base
	face := l.opaqueTop()
	if cp.Dark {
		cp.Background = face.Over(ui.Hex("#26222E")).Mix(ui.Hex("#221E29"), 0.32)
		cp.Surface = white.Alpha(0.09)
		cp.SurfaceHover = white.Alpha(0.15)
		cp.SurfacePressed = white.Alpha(0.06)
		cp.Border = white.Alpha(0.13)
	} else {
		cp.Background = face.Mix(white, 0.44)
		cp.Surface = white.Alpha(0.54)
		cp.SurfaceHover = white.Alpha(0.76)
		cp.SurfacePressed = white.Alpha(0.38)
		cp.Border = l.text.Alpha(0.12)
	}
	return &cp
}

// paintSpaceModal paints a translucent Space-themed frosted glass modal shell:
// the Space's own gradient stops gently frosted (never pure white or pure black),
// diagonal specular glass sheen, and Arc's fine grain texture.
func paintSpaceModal(p *ui.Painter, r ui.Rect, radius float32, t *ui.Theme, l spaceLook) {
	n := len(l.stops)
	if n == 0 {
		p.Fill(r, t.Background.Alpha(0.88), radius)
		return
	}
	stops := make([]ui.GradientStop, max(n, 2))
	if n == 1 {
		c := l.stops[0]
		if l.Solid {
			c = c.Over(materialGrey(l.systemDark))
		}
		var topCol, botCol ui.Color
		if t.Dark {
			base := c.Over(ui.Hex("#272230"))
			topCol = base.Mix(white, 0.05).Alpha(0.88)
			botCol = base.Mix(ui.Hex("#1E1A26"), 0.35).Alpha(0.90)
		} else {
			topCol = c.Mix(white, 0.40).Alpha(0.84)
			botCol = c.Mix(white, 0.52).Alpha(0.86)
		}
		stops[0] = ui.GradientStop{Color: topCol, At: 0}
		stops[1] = ui.GradientStop{Color: botCol, At: 1}
	} else {
		for i, c := range l.stops {
			if l.Solid {
				c = c.Over(materialGrey(l.systemDark))
			}
			var col ui.Color
			if t.Dark {
				col = c.Over(ui.Hex("#272230")).Mix(ui.Hex("#201C28"), 0.28).Alpha(0.89)
			} else {
				col = c.Mix(white, 0.42).Alpha(0.85)
			}
			stops[i] = ui.GradientStop{Color: col, At: float32(i) / float32(n-1)}
		}
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 168, Stops: stops}, radius)
	p.FillGradient(r, pluginGlassSheen(t), radius)
	paintGrain(p, r, radius, max(l.Noise, 0.18), l.darkness)
}

// gitDiffLook holds the color tokens for the Git-style collapsible diff cards
// (modeled after fredrikalindh/ui's DiffViewer & CollapsibleCard, tinted to the Space theme).
type gitDiffLook struct {
	cardBg, cardBorder, headerHover ui.Color
	skipBg, skipHover, skipText     ui.Color
	lineNum, codeText               ui.Color
	addBar, addRow, addWord, addInk ui.Color
	delBar, delRow, delWord, delInk ui.Color
	modBadgeBg, modBadgeInk         ui.Color
	conflictBadgeBg, conflictInk    ui.Color
}

func gitDiffColors(t *ui.Theme, l spaceLook) gitDiffLook {
	face := l.opaqueTop()
	added := ui.Hex("#22C55E")
	removed := ui.Hex("#EA580C")
	return gitDiffLook{
		cardBg:          pick(t, face.Mix(white, 0.72).Alpha(0.68), face.Over(ui.Hex("#26222E")).Mix(white, 0.04).Alpha(0.66)),
		cardBorder:      pick(t, l.text.Alpha(0.11), white.Alpha(0.12)),
		headerHover:     pick(t, white.Alpha(0.32), white.Alpha(0.06)),
		skipBg:          pick(t, face.Mix(black, 0.03).Alpha(0.32), black.Alpha(0.22)),
		skipHover:       pick(t, face.Mix(black, 0.07).Alpha(0.44), white.Alpha(0.08)),
		skipText:        t.TextMuted,
		lineNum:         t.Text.Alpha(0.45),
		codeText:        t.Text,
		addBar:          added.Alpha(0.75),
		addRow:          pick(t, added.Alpha(0.12), added.Alpha(0.16)),
		addWord:         pick(t, added.Alpha(0.26), added.Alpha(0.34)),
		addInk:          pick(t, ui.Hex("#15803D"), ui.Hex("#4ADE80")),
		delBar:          removed.Alpha(0.84),
		delRow:          pick(t, removed.Alpha(0.11), removed.Alpha(0.17)),
		delWord:         pick(t, removed.Alpha(0.25), removed.Alpha(0.34)),
		delInk:          pick(t, ui.Hex("#C2410C"), ui.Hex("#FB923C")),
		modBadgeBg:      pick(t, t.Accent.Alpha(0.14), t.Accent.Alpha(0.22)),
		modBadgeInk:     t.Accent,
		conflictBadgeBg: pick(t, ui.Hex("#EF4444").Alpha(0.15), ui.Hex("#F87171").Alpha(0.22)),
		conflictInk:     pick(t, ui.Hex("#DC2626"), ui.Hex("#FCA5A5")),
	}
}

// mergeLook holds the color tokens for the IntelliJ IDEA-style 3-way merge view,
// layered translucently over the active Space's theme.
type mergeLook struct {
	paneBg, centerBg, headerBg, gutterBg, border ui.Color
	lineNum, text, muted                         ui.Color

	conflictRow, conflictWord, conflictRibbon, conflictStroke, conflictInk ui.Color
	modRow, modWord, modRibbon, modStroke                                  ui.Color
	insRow, insWord, insRibbon, insStroke, insInk                          ui.Color
	delRow, delRibbon, delStroke                                           ui.Color
	actionBg, actionHover, actionInk                                       ui.Color
}

func ideaMergeColors(t *ui.Theme, l spaceLook) mergeLook {
	face := l.opaqueTop()
	red := ui.Hex("#EF4444")
	blue := ui.Hex("#3B82F6")
	green := ui.Hex("#22C55E")
	slate := ui.Hex("#64748B")

	return mergeLook{
		paneBg:   pick(t, face.Mix(white, 0.62).Alpha(0.46), white.Alpha(0.035)),
		centerBg: pick(t, face.Mix(white, 0.80).Alpha(0.64), white.Alpha(0.075)),
		headerBg: pick(t, face.Mix(white, 0.34).Alpha(0.55), white.Alpha(0.06)),
		gutterBg: pick(t, face.Mix(black, 0.04).Alpha(0.34), black.Alpha(0.20)),
		border:   pick(t, l.text.Alpha(0.12), white.Alpha(0.12)),
		lineNum:  t.Text.Alpha(0.42),
		text:     t.Text,
		muted:    t.TextMuted,

		conflictRow:    pick(t, red.Alpha(0.14), red.Alpha(0.22)),
		conflictWord:   pick(t, red.Alpha(0.28), red.Alpha(0.38)),
		conflictRibbon: pick(t, red.Alpha(0.24), red.Alpha(0.30)),
		conflictStroke: pick(t, red.Alpha(0.66), ui.Hex("#F87171").Alpha(0.72)),
		conflictInk:    pick(t, ui.Hex("#DC2626"), ui.Hex("#FCA5A5")),

		modRow:    pick(t, blue.Alpha(0.13), blue.Alpha(0.20)),
		modWord:   pick(t, blue.Alpha(0.26), blue.Alpha(0.36)),
		modRibbon: pick(t, blue.Alpha(0.20), blue.Alpha(0.26)),
		modStroke: pick(t, blue.Alpha(0.56), ui.Hex("#60A5FA").Alpha(0.64)),

		insRow:    pick(t, green.Alpha(0.13), green.Alpha(0.19)),
		insWord:   pick(t, green.Alpha(0.26), green.Alpha(0.35)),
		insRibbon: pick(t, green.Alpha(0.21), green.Alpha(0.26)),
		insStroke: pick(t, green.Alpha(0.58), ui.Hex("#4ADE80").Alpha(0.64)),
		insInk:    pick(t, ui.Hex("#15803D"), ui.Hex("#4ADE80")),

		delRow:    pick(t, slate.Alpha(0.13), slate.Alpha(0.22)),
		delRibbon: pick(t, slate.Alpha(0.19), slate.Alpha(0.26)),
		delStroke: pick(t, slate.Alpha(0.48), slate.Alpha(0.56)),

		actionBg:    pick(t, white.Alpha(0.72), white.Alpha(0.14)),
		actionHover: pick(t, white.Alpha(0.92), white.Alpha(0.24)),
		actionInk:   t.Text,
	}
}

// moreMenuLook holds the color tokens for the top-right "More" quick-control
// popover (quick view tiles, inline page width & zoom controls, and compact
// document actions). Its frosted surface stays opaque enough over dense page
// text to avoid bleed-through while keeping Liquid Glass depth.
type moreMenuLook struct {
	dark bool

	glassTint            ui.Color
	clarity              float32
	surfaceTop           ui.Color
	surfaceBot           ui.Color
	sheenTop, sheenBot   ui.Color
	rimGrad              ui.LinearGradient
	shadow               ui.Color
	text, muted          ui.Color
	icon, disabled       ui.Color
	sep, sectionInk      ui.Color
	accent, onAccent     ui.Color
	onAccentMuted        ui.Color
	tileBg, tileHover    ui.Color
	tileBorder           ui.Color
	tileActiveBg         ui.Color
	tileActiveRim        ui.Color
	tileActiveInk        ui.Color
	tileDot              ui.Color
	trackBg, trackBorder ui.Color
	segActiveBg          ui.Color
	segActiveRim         ui.Color
	segActiveInk         ui.Color
	segActiveShadow      ui.Color
	segHoverBg           ui.Color
	stepperBtnHover      ui.Color
	badgeBg, badgeInk    ui.Color
}

func moreMenuColors(t *ui.Theme, l spaceLook, pg editor.Page) moreMenuLook {
	face := l.opaqueTop()
	accent := pg.Marker
	if accent.A == 0 {
		accent = t.Accent
	}
	onAccent := pg.OnMarker
	if onAccent.A == 0 {
		onAccent = white
	}
	if t.Dark {
		base := ui.Hex("#20222A").Mix(face.Over(ui.Hex("#23252E")), 0.18)
		text := ui.Hex("#ECEDF2")
		activeInk := accent.Mix(white, 0.40)
		return moreMenuLook{
			dark:       true,
			glassTint:  base.Alpha(0.92),
			clarity:    0.16,
			surfaceTop: base.Mix(white, 0.04).Alpha(0.94),
			surfaceBot: base.Mix(black, 0.08).Alpha(0.96),
			sheenTop:   white.Alpha(0.08),
			sheenBot:   white.Alpha(0.015),
			rimGrad: ui.LinearGradient{
				Angle: 145,
				Stops: []ui.GradientStop{
					{Color: white.Alpha(0.28), At: 0},
					{Color: white.Alpha(0.10), At: 0.48},
					{Color: white.Alpha(0.18), At: 1},
				},
			},
			shadow:          black.Alpha(0.56),
			text:            text,
			muted:           text.Alpha(0.56),
			icon:            text.Alpha(0.84),
			disabled:        text.Alpha(0.32),
			sep:             white.Alpha(0.10),
			sectionInk:      text.Alpha(0.48),
			accent:          accent,
			onAccent:        onAccent,
			onAccentMuted:   onAccent.Alpha(0.84),
			tileBg:          white.Alpha(0.065),
			tileHover:       white.Alpha(0.125),
			tileBorder:      white.Alpha(0.085),
			tileActiveBg:    accent.Alpha(0.24),
			tileActiveRim:   accent.Alpha(0.54),
			tileActiveInk:   activeInk,
			tileDot:         activeInk,
			trackBg:         black.Alpha(0.28),
			trackBorder:     white.Alpha(0.07),
			segActiveBg:     white.Alpha(0.17),
			segActiveRim:    white.Alpha(0.18),
			segActiveInk:    white,
			segActiveShadow: black.Alpha(0.30),
			segHoverBg:      white.Alpha(0.08),
			stepperBtnHover: white.Alpha(0.12),
			badgeBg:         accent.Alpha(0.22),
			badgeInk:        activeInk,
		}
	}

	tintWhite := white.Mix(face, 0.045)
	ink := ui.Hex("#1A1D24")
	return moreMenuLook{
		dark:       false,
		glassTint:  tintWhite.Alpha(0.92),
		clarity:    0.12,
		surfaceTop: white.Alpha(0.96),
		surfaceBot: tintWhite.Alpha(0.94),
		sheenTop:   white.Alpha(0.45),
		sheenBot:   white.Alpha(0.06),
		rimGrad: ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: white.Alpha(0.96), At: 0},
				{Color: black.Alpha(0.10), At: 0.48},
				{Color: white.Alpha(0.80), At: 1},
			},
		},
		shadow:          ui.RGBA(15, 23, 42, 0.20),
		text:            ink,
		muted:           ink.Alpha(0.54),
		icon:            ink.Alpha(0.78),
		disabled:        ink.Alpha(0.32),
		sep:             black.Alpha(0.08),
		sectionInk:      ink.Alpha(0.48),
		accent:          accent,
		onAccent:        onAccent,
		onAccentMuted:   onAccent.Alpha(0.86),
		tileBg:          black.Alpha(0.038),
		tileHover:       black.Alpha(0.075),
		tileBorder:      black.Alpha(0.065),
		tileActiveBg:    accent.Alpha(0.13),
		tileActiveRim:   accent.Alpha(0.40),
		tileActiveInk:   accent,
		tileDot:         accent,
		trackBg:         black.Alpha(0.052),
		trackBorder:     black.Alpha(0.055),
		segActiveBg:     white.Alpha(0.98),
		segActiveRim:    black.Alpha(0.08),
		segActiveInk:    ink,
		segActiveShadow: black.Alpha(0.09),
		segHoverBg:      black.Alpha(0.04),
		stepperBtnHover: black.Alpha(0.07),
		badgeBg:         accent.Alpha(0.12),
		badgeInk:        accent,
	}
}

func paintMoreMenuPanel(p *ui.Painter, r ui.Rect, radius float32, pal moreMenuLook) {
	p.FillGradient(r, ui.LinearGradient{
		Angle: 170,
		Stops: []ui.GradientStop{
			{Color: pal.surfaceTop, At: 0},
			{Color: pal.surfaceBot, At: 1},
		},
	}, radius)
	p.FillGradient(r, ui.LinearGradient{
		Angle: 135,
		Stops: []ui.GradientStop{
			{Color: pal.sheenTop, At: 0},
			{Color: ui.Transparent, At: 0.48},
			{Color: pal.sheenBot, At: 1},
		},
	}, radius)
}

// settingsLook holds the neutral studio color tokens for the Settings modal,
// modeled after Skylight's inset white sheet inside a soft gray shell and
// Brainwave 2.0's borderless hairline rows and tactile icon-tile sidebar.
type settingsLook struct {
	dark bool

	backdrop    ui.Color
	shellBg     ui.Color
	shellBorder ui.Color
	shadow      ui.Color

	sheetBg     ui.Color
	sheetBorder ui.Color
	sheetShadow ui.Color
	headerLine  ui.Color

	navGroupInk     ui.Color
	navText         ui.Color
	navActiveText   ui.Color
	navIcon         ui.Color
	navActiveIcon   ui.Color
	navHoverBg      ui.Color
	navActiveBg     ui.Color
	navIconTileBg   ui.Color
	navIconTileRim  ui.Color
	navIconTileShad ui.Color

	text, muted     ui.Color
	sectionInk      ui.Color
	rowLine         ui.Color
	rowHover        ui.Color
	wellBg, wellRim ui.Color
	switchAccent    ui.Color
	switchOffBg     ui.Color
	switchOffRim    ui.Color
	switchKnobShad  ui.Color
	accent, linkInk ui.Color
	accentSoftBg    ui.Color
	accentSoftRim   ui.Color

	primaryTop, primaryBot           ui.Color
	primaryHoverTop, primaryHoverBot ui.Color
	primaryRim, primaryShadow        ui.Color
	primaryText                      ui.Color

	btnTop, btnBot            ui.Color
	btnHover, btnPressed      ui.Color
	btnBorder, btnHoverBorder ui.Color
	btnShadow, btnText        ui.Color

	dangerBg, dangerHoverBg         ui.Color
	dangerBorder, dangerHoverBorder ui.Color
	dangerInk                       ui.Color

	segTrackBg, segTrackRim ui.Color
	segThumbBg, segThumbRim ui.Color
	segThumbShadow          ui.Color
	segHoverBg              ui.Color

	inputBg, inputBorder ui.Color
	inputShadow          ui.Color

	infoBg, infoRim, infoIcon, infoInk ui.Color
	okDot, okBg, okInk                 ui.Color
	warnDot, warnBg, warnInk           ui.Color
	errDot, errBg, errInk              ui.Color

	kbdTop, kbdBot, kbdBorder, kbdShadow, kbdInk ui.Color
	searchFocusRim                               ui.Color
	closeHoverBg                                 ui.Color

	// Editorial About page palette (aligned with ArcMD's official site).
	aboutPaperBg                 ui.Color
	aboutAuraRose, aboutAuraBlue ui.Color
	aboutAuraWarm                ui.Color
	aboutPillBg, aboutPillRim    ui.Color
	aboutPillInk, aboutDot       ui.Color
	aboutHeading, aboutSubtext   ui.Color
	aboutRule, aboutRose         ui.Color
	aboutQuote, aboutSign        ui.Color
}

func settingsColors(t *ui.Theme, l spaceLook) settingsLook {
	navInk := l.text
	if navInk.A == 0 {
		navInk = t.Text
	}
	if l.Dark || t.Dark {
		accent := ui.Hex("#5B8DEF")
		return settingsLook{
			dark:              true,
			backdrop:          black.Alpha(0.56),
			shellBg:           ui.Hex("#141317"),
			shellBorder:       white.Alpha(0.12),
			shadow:            black.Alpha(0.64),
			sheetBg:           ui.Hex("#1C1B20"),
			sheetBorder:       white.Alpha(0.09),
			sheetShadow:       black.Alpha(0.36),
			headerLine:        white.Alpha(0.075),
			navGroupInk:       white.Alpha(0.42),
			navText:           white.Alpha(0.72),
			navActiveText:     white.Alpha(0.95),
			navIcon:           white.Alpha(0.56),
			navActiveIcon:     white.Alpha(0.95),
			navHoverBg:        white.Alpha(0.07),
			navActiveBg:       white.Alpha(0.14),
			navIconTileBg:     white.Alpha(0.12),
			navIconTileRim:    white.Alpha(0.15),
			navIconTileShad:   black.Alpha(0.32),
			text:              ui.Hex("#F2F0EB"),
			muted:             ui.Hex("#918C85"),
			sectionInk:        ui.Hex("#827D76"),
			rowLine:           white.Alpha(0.065),
			rowHover:          white.Alpha(0.025),
			wellBg:            ui.Hex("#151419"),
			wellRim:           white.Alpha(0.08),
			switchAccent:      accent,
			switchOffBg:       ui.Hex("#34333C"),
			switchOffRim:      white.Alpha(0.09),
			switchKnobShad:    black.Alpha(0.42),
			accent:            accent,
			linkInk:           ui.Hex("#7CA8FA"),
			accentSoftBg:      accent.Alpha(0.16),
			accentSoftRim:     accent.Alpha(0.44),
			primaryTop:        ui.Hex("#6092F3"),
			primaryBot:        ui.Hex("#497BE2"),
			primaryHoverTop:   ui.Hex("#6E9DF6"),
			primaryHoverBot:   ui.Hex("#5485E8"),
			primaryRim:        white.Alpha(0.20),
			primaryShadow:     ui.RGBA(47, 96, 183, 0.42),
			primaryText:       white,
			btnTop:            ui.Hex("#2B2A32"),
			btnBot:            ui.Hex("#24232A"),
			btnHover:          ui.Hex("#32313B"),
			btnPressed:        ui.Hex("#1F1E24"),
			btnBorder:         white.Alpha(0.12),
			btnHoverBorder:    white.Alpha(0.18),
			btnShadow:         black.Alpha(0.34),
			btnText:           ui.Hex("#EFECE6"),
			dangerBg:          ui.Hex("#EF4444").Alpha(0.10),
			dangerHoverBg:     ui.Hex("#EF4444").Alpha(0.18),
			dangerBorder:      ui.Hex("#F87171").Alpha(0.26),
			dangerHoverBorder: ui.Hex("#F87171").Alpha(0.42),
			dangerInk:         ui.Hex("#FCA5A5"),
			segTrackBg:        ui.Hex("#141318"),
			segTrackRim:       white.Alpha(0.075),
			segThumbBg:        ui.Hex("#31303A"),
			segThumbRim:       white.Alpha(0.13),
			segThumbShadow:    black.Alpha(0.40),
			segHoverBg:        white.Alpha(0.055),
			inputBg:           ui.Hex("#141318"),
			inputBorder:       white.Alpha(0.13),
			inputShadow:       black.Alpha(0.24),
			infoBg:            white.Alpha(0.04),
			infoRim:           white.Alpha(0.07),
			infoIcon:          ui.Hex("#918C85"),
			infoInk:           ui.Hex("#ABA69F"),
			okDot:             ui.Hex("#34D399"),
			okBg:              ui.Hex("#10B981").Alpha(0.15),
			okInk:             ui.Hex("#6EE7B7"),
			warnDot:           ui.Hex("#FBBF24"),
			warnBg:            ui.Hex("#F59E0B").Alpha(0.15),
			warnInk:           ui.Hex("#FDE68A"),
			errDot:            ui.Hex("#F87171"),
			errBg:             ui.Hex("#EF4444").Alpha(0.15),
			errInk:            ui.Hex("#FCA5A5"),
			kbdTop:            ui.Hex("#2D2C34"),
			kbdBot:            ui.Hex("#232229"),
			kbdBorder:         white.Alpha(0.13),
			kbdShadow:         black.Alpha(0.54),
			kbdInk:            ui.Hex("#E8E5DE"),
			searchFocusRim:    accent.Alpha(0.75),
			closeHoverBg:      white.Alpha(0.08),
			aboutPaperBg:      ui.Hex("#1A191D"),
			aboutAuraRose:     ui.RGBA(232, 146, 138, 0.095),
			aboutAuraBlue:     ui.RGBA(218, 168, 114, 0.06),
			aboutAuraWarm:     ui.RGBA(190, 154, 120, 0.02),
			aboutPillBg:       white.Alpha(0.06),
			aboutPillRim:      white.Alpha(0.10),
			aboutPillInk:      ui.Hex("#B8B1A6"),
			aboutDot:          ui.Hex("#E36D9E"),
			aboutHeading:      ui.Hex("#F4F1EC"),
			aboutSubtext:      ui.Hex("#A19B91"),
			aboutRule:         white.Alpha(0.085),
			aboutRose:         ui.Hex("#FB7185"),
			aboutQuote:        ui.Hex("#D4CEC5"),
			aboutSign:         ui.Hex("#958F86"),
		}
	}

	accent := ui.Hex("#3B6EC8")
	return settingsLook{
		dark:              false,
		backdrop:          ui.RGBA(20, 19, 17, 0.28),
		shellBg:           ui.Hex("#F5F2EC"),
		shellBorder:       black.Alpha(0.13),
		shadow:            ui.RGBA(20, 19, 17, 0.22),
		sheetBg:           white,
		sheetBorder:       black.Alpha(0.08),
		sheetShadow:       black.Alpha(0.08),
		headerLine:        ui.Hex("#EFECE5"),
		navGroupInk:       navInk.Alpha(0.48),
		navText:           navInk.Alpha(0.76),
		navActiveText:     navInk,
		navIcon:           navInk.Alpha(0.64),
		navActiveIcon:     navInk,
		navHoverBg:        black.Alpha(0.055),
		navActiveBg:       white.Alpha(0.76),
		navIconTileBg:     white.Alpha(0.92),
		navIconTileRim:    black.Alpha(0.07),
		navIconTileShad:   black.Alpha(0.08),
		text:              ui.Hex("#1C1A17"),
		muted:             ui.Hex("#757068"),
		sectionInk:        ui.Hex("#8B857B"),
		rowLine:           ui.Hex("#F1EEE8"),
		rowHover:          ui.Hex("#FAF8F4"),
		wellBg:            ui.Hex("#F6F3ED"),
		wellRim:           ui.Hex("#EAE5DC"),
		switchAccent:      accent,
		switchOffBg:       ui.Hex("#DED9CF"),
		switchOffRim:      ui.RGBA(28, 25, 23, 0.08),
		switchKnobShad:    ui.RGBA(28, 25, 23, 0.22),
		accent:            accent,
		linkInk:           ui.Hex("#2E5EB3"),
		accentSoftBg:      accent.Alpha(0.085),
		accentSoftRim:     accent.Alpha(0.34),
		primaryTop:        ui.Hex("#4377D1"),
		primaryBot:        ui.Hex("#3263BA"),
		primaryHoverTop:   ui.Hex("#3A6EC7"),
		primaryHoverBot:   ui.Hex("#2A58AD"),
		primaryRim:        white.Alpha(0.22),
		primaryShadow:     ui.RGBA(47, 96, 183, 0.30),
		primaryText:       white,
		btnTop:            white,
		btnBot:            ui.Hex("#F9F7F3"),
		btnHover:          ui.Hex("#F6F3ED"),
		btnPressed:        ui.Hex("#EFEBE3"),
		btnBorder:         ui.RGBA(28, 25, 23, 0.13),
		btnHoverBorder:    ui.RGBA(28, 25, 23, 0.21),
		btnShadow:         ui.RGBA(28, 25, 23, 0.06),
		btnText:           ui.Hex("#26231F"),
		dangerBg:          ui.Hex("#FFF7F7"),
		dangerHoverBg:     ui.Hex("#FEECEC"),
		dangerBorder:      ui.Hex("#DC2626").Alpha(0.22),
		dangerHoverBorder: ui.Hex("#DC2626").Alpha(0.36),
		dangerInk:         ui.Hex("#C81E1E"),
		segTrackBg:        ui.Hex("#EFECE5"),
		segTrackRim:       ui.RGBA(28, 25, 23, 0.06),
		segThumbBg:        white,
		segThumbRim:       ui.RGBA(28, 25, 23, 0.08),
		segThumbShadow:    ui.RGBA(28, 25, 23, 0.11),
		segHoverBg:        ui.RGBA(28, 25, 23, 0.045),
		inputBg:           white,
		inputBorder:       ui.Hex("#DCD7CD"),
		inputShadow:       ui.RGBA(28, 25, 23, 0.045),
		infoBg:            ui.Hex("#F7F4EE"),
		infoRim:           ui.Hex("#ECE7DD"),
		infoIcon:          ui.Hex("#7A746B"),
		infoInk:           ui.Hex("#5F5A52"),
		okDot:             ui.Hex("#10B981"),
		okBg:              ui.Hex("#ECFDF5"),
		okInk:             ui.Hex("#047857"),
		warnDot:           ui.Hex("#D97706"),
		warnBg:            ui.Hex("#FFFBEB"),
		warnInk:           ui.Hex("#B45309"),
		errDot:            ui.Hex("#DC2626"),
		errBg:             ui.Hex("#FEF2F2"),
		errInk:            ui.Hex("#B91C1C"),
		kbdTop:            white,
		kbdBot:            ui.Hex("#F4F1EA"),
		kbdBorder:         ui.Hex("#DCD7CD"),
		kbdShadow:         ui.RGBA(28, 25, 23, 0.10),
		kbdInk:            ui.Hex("#2E2B26"),
		searchFocusRim:    accent.Alpha(0.65),
		closeHoverBg:      ui.RGBA(28, 25, 23, 0.055),
		aboutPaperBg:      ui.Hex("#FAF9F5"),
		aboutAuraRose:     ui.RGBA(244, 186, 174, 0.14),
		aboutAuraBlue:     ui.RGBA(238, 214, 182, 0.16),
		aboutAuraWarm:     ui.RGBA(238, 224, 200, 0.06),
		aboutPillBg:       white.Alpha(0.84),
		aboutPillRim:      black.Alpha(0.08),
		aboutPillInk:      ui.Hex("#5A554D"),
		aboutDot:          ui.Hex("#B03E74"),
		aboutHeading:      ui.Hex("#141311"),
		aboutSubtext:      ui.Hex("#756F65"),
		aboutRule:         black.Alpha(0.075),
		aboutRose:         ui.Hex("#BE123C"),
		aboutQuote:        ui.Hex("#45413A"),
		aboutSign:         ui.Hex("#6B655B"),
	}
}

// settingsContentTheme builds a clean high-contrast warm-studio ui.Theme for
// the right inset sheet so MyGo built-in widgets (TextInput, Combobox,
// Scrollbar) match the tactile light/dark sheet.
func settingsContentTheme(base *ui.Theme, pal settingsLook) *ui.Theme {
	cp := *base
	cp.Dark = pal.dark
	cp.Background = pal.sheetBg
	cp.Surface = pal.inputBg
	if pal.dark {
		cp.SurfaceHover = ui.Hex("#2A2932")
		cp.SurfacePressed = ui.Hex("#32313B")
	} else {
		cp.SurfaceHover = ui.Hex("#F7F5F0")
		cp.SurfacePressed = ui.Hex("#EFECE5")
	}
	cp.Border = pal.inputBorder
	cp.Text = pal.text
	cp.TextMuted = pal.muted
	cp.Accent = pal.accent
	cp.AccentHover = pal.accent.Mix(white, 0.10)
	cp.AccentPressed = pal.accent.Mix(black, 0.14)
	cp.Focus = pal.accent.Alpha(0.55)
	cp.Selection = pal.accent.Alpha(0.22)
	return &cp
}

// dashboardLook holds the color tokens for the optional Space Dashboard card,
// harmonizing a softly tinted canvas with lifted widget cards and the active
// space's accent hue.
type dashboardLook struct {
	canvasBg                    ui.Color
	iconBg, iconBorder          ui.Color
	sectionBg, sectionBorder    ui.Color
	cardShadow                  ui.Color
	cardBg, cardHover           ui.Color
	cardBorder, cardHoverBorder ui.Color
	rowHover                    ui.Color
	pillBg, pillHover           ui.Color
	pillActiveBg, pillActiveInk ui.Color
	accent, accentSoft          ui.Color
	accentBtnBg, accentBtnHover ui.Color
	accentBtnInk                ui.Color
	progressTrack, progressFill ui.Color
	doneInk                     ui.Color
	checkBorder, checkHover     ui.Color
	checkBg, checkMark          ui.Color
	docChipBg, docChipHover     ui.Color
	divider, emptyBg, emptyDash ui.Color
	openDot                     ui.Color
	heat                        [5]ui.Color
	searchBg, searchBorder      ui.Color
	searchFocusBorder           ui.Color
	searchShadow                ui.Color
}

func dashboardColors(paperDark bool, l spaceLook) dashboardLook {
	acc := ui.Hex(space.ToolbarHex(l.Look.Accent, false))
	if paperDark {
		acc = ui.Hex(space.MidToneHex(l.Look.Accent))
	}
	if acc.A == 0 {
		acc = documentTheme(paperDark).Accent
	}
	if paperDark {
		done := ui.Hex("#4ADE80")
		return dashboardLook{
			canvasBg:        ui.Hex("#1B1C1F").Mix(acc, 0.03),
			iconBg:          acc.Alpha(0.18),
			iconBorder:      acc.Alpha(0.28),
			sectionBg:       ui.Hex("#24262B"),
			sectionBorder:   white.Alpha(0.075),
			cardShadow:      black.Alpha(0.20),
			cardBg:          ui.Hex("#24262B"),
			cardHover:       ui.Hex("#2B2E35"),
			cardBorder:      white.Alpha(0.08),
			cardHoverBorder: acc.Alpha(0.42),
			rowHover:        white.Alpha(0.06),
			pillBg:          white.Alpha(0.07),
			pillHover:       white.Alpha(0.12),
			pillActiveBg:    acc.Alpha(0.22),
			pillActiveInk:   acc,
			accent:          acc,
			accentSoft:      acc.Alpha(0.18),
			accentBtnBg:     acc,
			accentBtnHover:  acc.Mix(white, 0.14),
			accentBtnInk:    white,
			progressTrack:   white.Alpha(0.10),
			progressFill:    acc,
			doneInk:         done,
			checkBorder:     white.Alpha(0.32),
			checkHover:      acc,
			checkBg:         acc,
			checkMark:       white,
			docChipBg:       white.Alpha(0.07),
			docChipHover:    white.Alpha(0.12),
			divider:         white.Alpha(0.075),
			emptyBg:         white.Alpha(0.025),
			emptyDash:       white.Alpha(0.14),
			openDot:         done,
			heat: [5]ui.Color{
				white.Alpha(0.065),
				acc.Alpha(0.26),
				acc.Alpha(0.48),
				acc.Alpha(0.72),
				acc,
			},
			searchBg:          ui.Hex("#2A2D34"),
			searchBorder:      acc.Alpha(0.32),
			searchFocusBorder: acc.Alpha(0.85),
			searchShadow:      black.Alpha(0.30),
		}
	}
	done := ui.Hex("#16A34A")
	return dashboardLook{
		canvasBg:        ui.Hex("#F4F6F8").Mix(acc, 0.025),
		iconBg:          acc.Alpha(0.11),
		iconBorder:      acc.Alpha(0.18),
		sectionBg:       white,
		sectionBorder:   black.Alpha(0.065),
		cardShadow:      black.Alpha(0.035),
		cardBg:          white,
		cardHover:       white.Mix(acc, 0.035),
		cardBorder:      black.Alpha(0.07),
		cardHoverBorder: acc.Alpha(0.34),
		rowHover:        black.Alpha(0.04),
		pillBg:          black.Alpha(0.048),
		pillHover:       black.Alpha(0.085),
		pillActiveBg:    acc.Alpha(0.12),
		pillActiveInk:   acc,
		accent:          acc,
		accentSoft:      acc.Alpha(0.11),
		accentBtnBg:     acc,
		accentBtnHover:  acc.Mix(black, 0.10),
		accentBtnInk:    white,
		progressTrack:   black.Alpha(0.07),
		progressFill:    acc,
		doneInk:         done,
		checkBorder:     black.Alpha(0.26),
		checkHover:      acc,
		checkBg:         acc,
		checkMark:       white,
		docChipBg:       black.Alpha(0.048),
		docChipHover:    black.Alpha(0.085),
		divider:         black.Alpha(0.065),
		emptyBg:         black.Alpha(0.015),
		emptyDash:       black.Alpha(0.13),
		openDot:         done,
		heat: [5]ui.Color{
			black.Alpha(0.055),
			acc.Alpha(0.22),
			acc.Alpha(0.45),
			acc.Alpha(0.70),
			acc,
		},
		searchBg:          white,
		searchBorder:      acc.Alpha(0.24),
		searchFocusBorder: acc.Alpha(0.75),
		searchShadow:      acc.Alpha(0.10),
	}
}
