package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CardKindBadge holds surface-adapted fill, subtle border, high-contrast label
// ink, and subtle header wash for a knowledge card kind pill.
type CardKindBadge struct {
	Fill   style.Color
	Border style.Color
	Text   style.Color
	Wash   style.Color
}

// CardKindPalette holds the five distinct card-kind badges for one appearance
// (light or dark).
type CardKindPalette struct {
	Text, Quote, Image, Mixed, Link CardKindBadge
}

// CardKindColors holds the light and dark badge palettes supplied by the host
// theme, with high-contrast defaults when unconfigured.
type CardKindColors struct {
	Light, Dark CardKindPalette
}

// DefaultCardKindColors returns ArcMD's adaptive light/dark card-kind badge
// palette: five distinct editorial hues (iris, berry rose, burnt amber, jade
// teal, ocean cerulean) tuned for WCAG AA/AAA legibility on both light frosted
// cards and dark surfaces.
func DefaultCardKindColors() CardKindColors {
	return CardKindColors{
		Light: CardKindPalette{
			Text: CardKindBadge{
				Fill:   style.RGBA(79, 70, 229, 0.105),
				Border: style.RGBA(79, 70, 229, 0.20),
				Text:   style.RGB(59, 56, 184), // #3B38B8
				Wash:   style.RGBA(79, 70, 229, 0.048),
			},
			Quote: CardKindBadge{
				Fill:   style.RGBA(219, 39, 119, 0.10),
				Border: style.RGBA(219, 39, 119, 0.20),
				Text:   style.RGB(166, 30, 82), // #A61E52
				Wash:   style.RGBA(219, 39, 119, 0.045),
			},
			Image: CardKindBadge{
				Fill:   style.RGBA(217, 119, 6, 0.115),
				Border: style.RGBA(217, 119, 6, 0.22),
				Text:   style.RGB(146, 64, 14), // #92400E
				Wash:   style.RGBA(217, 119, 6, 0.05),
			},
			Mixed: CardKindBadge{
				Fill:   style.RGBA(13, 148, 136, 0.105),
				Border: style.RGBA(13, 148, 136, 0.21),
				Text:   style.RGB(11, 97, 90), // #0B615A
				Wash:   style.RGBA(13, 148, 136, 0.048),
			},
			Link: CardKindBadge{
				Fill:   style.RGBA(2, 132, 199, 0.105),
				Border: style.RGBA(2, 132, 199, 0.21),
				Text:   style.RGB(14, 90, 148), // #0E5A94
				Wash:   style.RGBA(2, 132, 199, 0.048),
			},
		},
		Dark: CardKindPalette{
			Text: CardKindBadge{
				Fill:   style.RGBA(129, 140, 248, 0.19),
				Border: style.RGBA(165, 180, 252, 0.26),
				Text:   style.RGB(196, 204, 255), // #C4CCFF
				Wash:   style.RGBA(129, 140, 248, 0.08),
			},
			Quote: CardKindBadge{
				Fill:   style.RGBA(244, 114, 182, 0.18),
				Border: style.RGBA(249, 168, 212, 0.26),
				Text:   style.RGB(251, 192, 217), // #FBC0D9
				Wash:   style.RGBA(244, 114, 182, 0.08),
			},
			Image: CardKindBadge{
				Fill:   style.RGBA(245, 158, 11, 0.18),
				Border: style.RGBA(252, 211, 77, 0.26),
				Text:   style.RGB(253, 220, 130), // #FDDC82
				Wash:   style.RGBA(245, 158, 11, 0.08),
			},
			Mixed: CardKindBadge{
				Fill:   style.RGBA(45, 212, 191, 0.17),
				Border: style.RGBA(110, 231, 216, 0.25),
				Text:   style.RGB(131, 239, 224), // #83EFE0
				Wash:   style.RGBA(45, 212, 191, 0.075),
			},
			Link: CardKindBadge{
				Fill:   style.RGBA(56, 189, 248, 0.18),
				Border: style.RGBA(125, 211, 252, 0.26),
				Text:   style.RGB(142, 216, 254), // #8ED8FE
				Wash:   style.RGBA(56, 189, 248, 0.08),
			},
		},
	}
}

func (p CardKindPalette) pick(kind string) CardKindBadge {
	switch kind {
	case "quote":
		return p.Quote
	case "image":
		return p.Image
	case "mixed":
		return p.Mixed
	case "link":
		return p.Link
	default:
		return p.Text
	}
}

// Badge returns the surface-adapted badge tokens (fill, border, text ink,
// header wash) for kind on theme t.
func (colors CardKindColors) Badge(kind string, t *ui.Theme) CardKindBadge {
	dark := t != nil && t.Dark
	var b CardKindBadge
	if dark {
		b = colors.Dark.pick(kind)
		if b.Text.A == 0 {
			b = DefaultCardKindColors().Dark.pick(kind)
		}
	} else {
		b = colors.Light.pick(kind)
		if b.Text.A == 0 {
			b = DefaultCardKindColors().Light.pick(kind)
		}
	}
	return b
}

// Tint returns the high-contrast foreground ink for kind on theme t.
func (colors CardKindColors) Tint(kind string, t *ui.Theme) style.Color {
	return colors.Badge(kind, t).Text
}

// CardCoverRect maps normalized offsets to the cropped bitmap bounds.
// The drag controls use the same overflow as the painter.
func CardCoverRect(bmp *ui.Bitmap, r ui.Rect, fx, fy float64) ui.Rect {
	if bmp == nil || r.Empty() {
		return r
	}
	iw, ih := bmp.Size()
	if iw <= 0 || ih <= 0 {
		return r
	}
	scale := max(r.W/float32(iw), r.H/float32(ih))
	w, h := float32(iw)*scale, float32(ih)*scale
	return ui.Rect{X: r.X + (r.W-w)*float32(fx+1)/2, Y: r.Y + (r.H-h)*float32(fy+1)/2, W: w, H: h}
}

// PaintCardCover draws the same framing in the library, picker and document.
func PaintCardCover(p *ui.Painter, bmp *ui.Bitmap, r ui.Rect, radius float32, contain bool, fx, fy float64) {
	if bmp == nil || r.Empty() {
		return
	}
	p.Clip(r, radius, func() {
		if contain {
			p.Image(bmp, r, ui.Contain)
			return
		}
		p.Image(bmp, CardCoverRect(bmp, r, fx, fy), ui.Cover)
	})
}

// PaintCardCoverAlpha draws a card cover bitmap with multiplied alpha.
func PaintCardCoverAlpha(p *ui.Painter, bmp *ui.Bitmap, r ui.Rect, radius float32, contain bool, fx, fy float64, alpha float32) {
	if bmp == nil || r.Empty() || alpha <= 0 {
		return
	}
	if alpha >= 0.999 {
		PaintCardCover(p, bmp, r, radius, contain, fx, fy)
		return
	}
	bw, bh := bmp.Size()
	if bw <= 0 || bh <= 0 {
		return
	}
	src := ui.Rect{W: float32(bw), H: float32(bh)}
	opts := ui.ImageOptions{Tint: style.RGBA(255, 255, 255, alpha)}
	p.Clip(r, radius, func() {
		if contain {
			p.ImageRegion(bmp, src, containRect(bw, bh, r), opts)
			return
		}
		p.ImageRegion(bmp, src, CardCoverRect(bmp, r, fx, fy), opts)
	})
}

func containRect(bw, bh int, dst ui.Rect) ui.Rect {
	if bw <= 0 || bh <= 0 || dst.Empty() {
		return dst
	}
	sc := min(dst.W/float32(bw), dst.H/float32(bh))
	w, h := float32(bw)*sc, float32(bh)*sc
	return ui.Rect{X: dst.X + (dst.W-w)/2, Y: dst.Y + (dst.H-h)/2, W: w, H: h}
}

func paintBitmapContainAlpha(p *ui.Painter, bmp *ui.Bitmap, dst ui.Rect, alpha float32) {
	if bmp == nil || dst.Empty() || alpha <= 0 {
		return
	}
	if alpha >= 0.999 {
		p.Image(bmp, dst, ui.Contain)
		return
	}
	bw, bh := bmp.Size()
	if bw <= 0 || bh <= 0 {
		return
	}
	p.ImageRegion(bmp, ui.Rect{W: float32(bw), H: float32(bh)}, containRect(bw, bh, dst), ui.ImageOptions{
		Tint: style.RGBA(255, 255, 255, alpha),
	})
}

// PaintFrostedImagePlaceholder paints a theme-tinted frosted placeholder while
// an image decodes without flashing harsh grey or white boxes.
func PaintFrostedImagePlaceholder(p *ui.Painter, r ui.Rect, t *ui.Theme, page Page, radius float32, showIcon bool) {
	if r.Empty() {
		return
	}
	base, rim := page.CodeFill, page.CodeBorder
	var tint style.Color
	if t != nil {
		base = t.Text.Alpha(0.035)
		rim = t.Text.Alpha(0.075)
		tint = t.Accent.Alpha(0.065)
		if t.Dark {
			base = t.Text.Alpha(0.055)
			rim = t.Text.Alpha(0.10)
			tint = t.Accent.Alpha(0.085)
		}
	}
	p.Fill(r, base, radius)
	if tint.A > 0 {
		p.Fill(r, tint, radius)
	}
	if radius > 0 {
		p.Border(r, rim, 1, radius)
	}
	if showIcon {
		ic := min(float32(20), min(r.W, r.H)/2)
		if ic >= 12 {
			ink := page.Placeholder
			if ink.A == 0 && t != nil {
				ink = t.TextMuted.Alpha(0.5)
			}
			p.Icon(iconImage, ui.Rect{X: r.X + (r.W-ic)/2, Y: r.Y + (r.H-ic)/2, W: ic, H: ic}, ink)
		}
	}
}
