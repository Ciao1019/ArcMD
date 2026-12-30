package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// navigationInk describes visible pixels relative to the line box center.
type navigationInk struct {
	height, bottom float32
}

// Measure on mount. Ignore faint antialiasing and shadows, and bound the
// number of bitmap lookups for long paths.
func visibleInk(c *ui.Context, text string, attr style.Attr) navigationInk {
	layout := c.ShapeText(text, attr, 0)
	if len(layout.Lines) != 1 {
		return navigationInk{}
	}
	line := layout.Lines[0]
	scale := c.Scale().Get()
	base := (line.Baseline - layout.Height/2) * scale
	snap := (c.TextSystem().Baseline(base) - base) / scale
	var top, bottom float32
	for _, g := range line.Glyphs[:min(len(line.Glyphs), 64)] {
		_, y, w, _, alpha := c.TextSystem().GlyphBitmap(g.Font, g.ID, scale, 0, 0)
		const threshold = 70
		first, last := 0, len(alpha)-1
		for first <= last && alpha[first] <= threshold {
			first++
		}
		if first > last || w == 0 {
			continue
		}
		for alpha[last] <= threshold {
			last--
		}
		origin := g.Y - layout.Height/2 + snap
		lo := origin + float32(y+first/w)/scale
		hi := origin + float32(y+last/w+1)/scale
		if top == bottom {
			top, bottom = lo, hi
		} else {
			top = min(top, lo)
			bottom = max(bottom, hi)
		}
	}
	return navigationInk{bottom - top, bottom}
}

func labelInk(c *ui.Context, text string, size float32, weight style.Weight) navigationInk {
	attr := style.Of(style.Font(c.Theme().Font), style.FontSize(size), style.FontWeight(weight), style.SingleLine(true))
	ink := visibleInk(c, text, attr)
	// Punctuation alone should not reduce the icon to a speck.
	if ink.height < size*.5 {
		ink = visibleInk(c, "Mg", attr)
	}
	return ink
}

// Keep the slot fixed. A font's em size does not describe how much of the
// square the emoji fills, so fit its ink, then measure the final baseline.
func navigationIcon(rel, title string, slot float32, target navigationInk) ui.Element {
	icon := leadingEmoji(title)
	if icon == "" || target.height == 0 {
		return fileIcon(rel, title, slot)
	}
	c := ui.Current()
	em := min(slot, target.height)
	ink := visibleInk(c, icon, emojiIconStyle(em))
	if ink.height == 0 {
		return fileIcon(rel, title, slot)
	}
	fitted := min(slot, em*target.height/ink.height)
	if fitted != em {
		em = fitted
		ink = visibleInk(c, icon, emojiIconStyle(em))
	}
	return ui.Box().Style(style.Width(slot), style.Height(slot), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(icon).Style(emojiIconStyle(em), style.NoWrap(true), style.Translate(0, target.bottom-ink.bottom))
	})
}

func (a *App) sidebarFileIcon(rel, title string) ui.Element {
	size := a.sidebarRowIconSize()
	if leadingEmoji(title) == "" {
		return fileIcon(rel, title, size)
	}
	return navigationIcon(rel, title, size, labelInk(ui.Current(), docName(title), a.sidebarRowFontSize(), 400))
}
