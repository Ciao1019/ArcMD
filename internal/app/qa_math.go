package app

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/tex"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const (
	qaWideTableMinCols = 5
	qaWideTableColMinW = float32(104)
	qaMathCacheMax     = 256
	qaImageCacheMax    = 64
)

type qaMathKey struct {
	src  string
	size int // quantized to 0.1px
}

type qaMathEntry struct {
	box tex.Box
	err error
}

var (
	qaMathCacheMu sync.Mutex
	qaMathCache   = map[qaMathKey]qaMathEntry{}

	qaDetailsStateMu sync.Mutex
	qaDetailsByFade  = map[*qaFade]*qaDetailsState{}

	qaImageCacheMu sync.Mutex
	qaImageCache   = map[string]qaImageCacheEntry{}
)

type qaDetailsState struct {
	initialized bool
	open        bool
}

type qaImageCacheEntry struct {
	modTime int64
	size    int64
	bmp     *ui.Bitmap
	w, h    int
	ok      bool
}

func qaDetailsStateFor(b *qaBlock) *qaDetailsState {
	qaDetailsStateMu.Lock()
	defer qaDetailsStateMu.Unlock()
	if b.fade != nil {
		if st, ok := qaDetailsByFade[b.fade]; ok {
			return st
		}
		if len(qaDetailsByFade) >= 256 {
			clear(qaDetailsByFade)
		}
		st := &qaDetailsState{initialized: true, open: b.detailsOpen}
		qaDetailsByFade[b.fade] = st
		return st
	}
	return &qaDetailsState{initialized: true, open: b.detailsOpen}
}

func qaLayoutMath(src string, size float32) (tex.Box, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return tex.Box{}, fmt.Errorf("empty math")
	}
	q := int(math.Round(float64(size) * 10))
	key := qaMathKey{src: trimmed, size: q}
	qaMathCacheMu.Lock()
	if ent, ok := qaMathCache[key]; ok {
		qaMathCacheMu.Unlock()
		return ent.box, ent.err
	}
	qaMathCacheMu.Unlock()

	box, err := editor.LayoutMath(trimmed, float32(q)/10, 0)
	qaMathCacheMu.Lock()
	if len(qaMathCache) >= qaMathCacheMax {
		clear(qaMathCache)
	}
	qaMathCache[key] = qaMathEntry{box: box, err: err}
	qaMathCacheMu.Unlock()
	return box, err
}

// qaInlineMathBox renders an inline TeX equation inside ui.RichText aligned to
// the surrounding text baseline using ArcMD's native internal/tex renderer.
func qaInlineMathBox(key any, src string, fontSize float32, ink style.Color, alpha float32) bool {
	if fontSize <= 0 {
		fontSize = 14
	}
	box, err := qaLayoutMath(src, fontSize*1.08)
	if err != nil || box.W <= 0 || box.Ascent+box.Descent <= 0 {
		return false
	}
	padX := float32(2)
	padY := float32(1)
	w := box.W + 2*padX
	h := max(fontSize, box.Ascent+box.Descent+2*padY)
	shift := -(box.Descent + padY)

	el := ui.Box().Key(key).Style(
		style.Width(w),
		style.Height(h),
		style.BaselineShift(shift),
	).Role(ui.RoleImage).Label(src).Tooltip(src)

	el.Draw(func(p *ui.Painter, r ui.Rect) {
		t := ui.Current().Theme()
		drawInk := ink
		if alpha < 1 {
			drawInk = qaFadeInk(ink, alpha)
		}
		errInk := t.Danger
		if alpha < 1 {
			errInk = qaFadeInk(errInk, alpha)
		}
		editor.PaintMathScaled(p, box, r.X+padX, r.Y+padY+box.Ascent, 1, drawInk, errInk)
	})
	return true
}

// qaMathBlockView renders a standalone display TeX block with horizontal scroll
// for wide equations and a hover Copy TeX button.
func (a *App) qaMathBlockView(turn *qaTurn, b *qaBlock) {
	c := ui.Current()
	t := c.Theme()
	pg := qaCodePage(t)

	streamingOpen := b.open && turn != nil && (turn.running || turn.revealing || turn.view.streaming)
	src := strings.TrimSpace(b.text)
	if streamingOpen || src == "" {
		qaMathFallbackCard(src, pg)
		return
	}
	const mathBlockFontSize = float32(16.5)
	box, err := qaLayoutMath(src, mathBlockFontSize)
	if err != nil || box.W <= 0 || box.Ascent+box.Descent <= 0 {
		qaMathFallbackCard(src, pg)
		return
	}

	state := qaCodeStateFor(b)
	hover := ui.NewSignal(false)
	changed := ui.NewSignal(0)
	refresh := func() { changed.Set(changed.Peek() + 1) }

	card := ui.Box().Key("math-card").Style(
		style.Radius(10),
		style.Background(style.Palette.Text.Alpha(0.035)),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border.Alpha(0.32)),
		style.Padding(12, 12, 12, 12),
		style.Overflow(style.Clip),
	)
	card.OnHover(hover.Set)
	card.Children(func() {
		padX := float32(8)
		padY := float32(4)
		canvasW := box.W + 2*padX
		canvasH := max(26, box.Ascent+box.Descent+2*padY)

		ui.ScrollView().Key("math-scroll").Style(
			style.Direction(style.Horizontal),
			style.Overflow(style.ScrollX),
		).Children(func() {
			inner := ui.Row().Key("math-center").Style(
				style.MinWidth(style.Percent(100)),
				style.Justify(style.Center),
				style.Align(style.Center),
			)
			inner.Children(func() {
				canvas := ui.Box().Key("math-canvas").Style(
					style.Width(canvasW),
					style.Height(canvasH),
					style.NoShrink(true),
				).Role(ui.RoleImage).Label(src)
				canvas.Draw(func(p *ui.Painter, r ui.Rect) {
					curTheme := ui.Current().Theme()
					editor.PaintMathScaled(p, box, r.X+padX, r.Y+padY+box.Ascent, 1, curTheme.Text, curTheme.Danger)
				})
			})
		})

		ui.DynamicOn(func() struct {
			hovered bool
			tick    int
		} {
			return struct {
				hovered bool
				tick    int
			}{hover.Get(), changed.Get()}
		}, func(st struct {
			hovered bool
			tick    int
		}) {
			const copyFeedbackDur = 1500 * time.Millisecond
			wait := state.copiedAt.Add(copyFeedbackDur).Sub(c.Now())
			copied := !state.copiedAt.IsZero() && wait > 0
			if copied {
				ui.OnCleanup(c.After(wait, refresh))
			}
			if !st.hovered && !copied {
				return
			}
			copyBtn := ui.Row().Key("math-copy").Style(
				style.Position(style.Absolute),
				style.Top(6),
				style.Right(6),
				style.Radius(6),
				style.Padding(3, 7),
				style.Gap(4),
				style.Align(style.Center),
				style.Cursor(style.CursorPointer),
			).Focusable().Role(ui.RoleButton).Label(i18n.T("复制公式")).Tooltip(i18n.T("复制 LaTeX 公式"))
			if copied {
				copyBtn.Style(style.Background(pg.CodeCard.CopiedFill))
				copyBtn.Children(func() {
					ui.Icon(iconCheck).Style(style.FontSize(11.5), style.TextColor(pg.CodeCard.CopiedInk))
					ui.Text(i18n.T("已复制")).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(pg.CodeCard.CopiedInk), style.NoWrap(true))
				})
			} else {
				copyBtn.Style(style.Background(pg.CodeCard.PillFill), style.Hover(style.Background(pg.CodeCard.PillHover)))
				copyBtn.Children(func() {
					ui.Icon(iconCopy).Style(style.FontSize(11.5), style.TextColor(pg.CodeCard.HeaderInk))
					ui.Text("TeX").Style(style.FontSize(11), style.FontWeight(500), style.TextColor(pg.CodeCard.HeaderInk), style.NoWrap(true))
				})
			}
			copyBtn.OnClick(func() {
				c.WriteClipboard(src)
				state.copiedAt = c.Now()
				refresh()
			})
		})
	})
}

func qaMathFallbackCard(src string, pg editor.Page) {
	ui.Box().Key("math-fallback").Style(
		style.Radius(10),
		style.Background(pg.CodeFill),
		style.BorderWidth(1),
		style.BorderColor(pg.CodeBorder),
		style.Padding(10, 12),
	).Children(func() {
		ui.Text(src).Style(style.Font("monospace"), style.FontSize(12.5), style.LineHeight(1.55), style.TextColor(style.Palette.TextMuted)).Selectable()
	})
}

func (a *App) qaAlertPalette(alert parser.Alert) (title string, icon *ui.SVG, fill, border, accent style.Color) {
	t := ui.Current().Theme()
	pg := pageStyle(t.Dark)
	if a != nil {
		pg = a.pageStyle(t.Dark)
	}
	colorKey := ""
	switch alert {
	case parser.AlertTip:
		title, icon, colorKey = i18n.T("提示"), iconLightbulb, "green"
	case parser.AlertImportant:
		title, icon, colorKey = i18n.T("重要"), iconSparkles, "purple"
	case parser.AlertWarning:
		title, icon, colorKey = i18n.T("警告"), iconAlert, "yellow"
	case parser.AlertCaution:
		title, icon, colorKey = i18n.T("谨慎"), iconAlert, "red"
	default:
		title, icon, colorKey = i18n.T("注意"), iconSparkles, ""
	}
	co := pg.Callouts[colorKey]
	if co.Fill.A == 0 {
		co = pg.Callouts[""]
	}
	fill = co.Fill
	border = co.Border
	accent = co.Icon
	if fill.A == 0 {
		fill = t.Accent.Alpha(0.08)
	}
	if border.A == 0 {
		border = t.Accent.Alpha(0.32)
	}
	if accent.A == 0 {
		accent = t.Accent
	}
	return title, icon, fill, border, accent
}

func (a *App) qaAlertBlockView(spaceID string, s *qaSession, turn *qaTurn, b *qaBlock) {
	title, icon, fill, border, accent := a.qaAlertPalette(b.alert)
	ui.Row().Key("qa-alert").Style(
		style.Radius(10),
		style.Background(fill),
		style.BorderWidth(1),
		style.BorderColor(border),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.Box().Style(style.Width(3.5), style.AlignSelf(style.Stretch), style.Background(accent), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(9, 12), style.Gap(5)).Children(func() {
			ui.Row().Key("alert-head").Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Icon(icon).Style(style.FontSize(13), style.TextColor(accent), style.NoShrink(true))
				ui.Text(title).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(accent), style.NoWrap(true))
			})
			for i := range b.children {
				child := &b.children[i]
				ui.Column().Key(i).Children(func() {
					a.qaAnswerBlock(spaceID, s, turn, child)
				})
			}
		})
	})
}

func (a *App) qaDetailsBlockView(spaceID string, s *qaSession, turn *qaTurn, b *qaBlock) {
	state := qaDetailsStateFor(b)
	streamingOpen := b.open && turn != nil && (turn.running || turn.revealing || turn.view.streaming)
	openSig := ui.NewSignal(state.open || streamingOpen)
	summaryText := strings.TrimSpace(b.summary)
	if summaryText == "" {
		summaryText = i18n.T("展开详情")
	}

	ui.Column().Key("qa-details").Style(
		style.Radius(10),
		style.Background(style.Palette.Text.Alpha(0.03)),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border.Alpha(0.38)),
		style.Overflow(style.Clip),
	).Children(func() {
		ui.DynamicOn(openSig.Get, func(isOpen bool) {
			head := ui.Row().Key("details-head").Style(
				style.Padding(8, 11),
				style.Gap(7),
				style.Align(style.Center),
				style.Cursor(style.CursorPointer),
				style.Hover(style.Background(style.Palette.Text.Alpha(0.04))),
			).Focusable().Role(ui.RoleButton).Label(summaryText)
			head.Children(func() {
				chev := iconChevronRight
				if isOpen {
					chev = iconChevronDown
				}
				ui.Icon(chev).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				ui.Text(summaryText).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(style.Palette.Text), style.Shrink(1), style.MinWidth(0))
			})
			head.OnClick(func() {
				next := !isOpen
				state.open = next
				openSig.Set(next)
			})

			if isOpen && len(b.children) > 0 {
				ui.Box().Style(style.Height(1), style.Background(style.Palette.Border.Alpha(0.28)))
				ui.Column().Key("details-body").Style(style.Padding(9, 12), style.Gap(6)).Children(func() {
					for i := range b.children {
						child := &b.children[i]
						ui.Column().Key(i).Children(func() {
							a.qaAnswerBlock(spaceID, s, turn, child)
						})
					}
				})
			}
		})
	})
}

func (a *App) qaFootnoteDefView(spaceID string, s *qaSession, turn *qaTurn, b *qaBlock) {
	ui.Row().Key("qa-footnote").Style(style.Gap(8), style.Align(style.Start), style.Padding(2, 0)).Children(func() {
		ui.Box().Style(
			style.Padding(1, 5),
			style.Radius(5),
			style.Background(style.Palette.Text.Alpha(0.06)),
			style.NoShrink(true),
		).Children(func() {
			ui.Text(b.label).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			for i := range b.children {
				child := &b.children[i]
				ui.Column().Key(i).Children(func() {
					a.qaAnswerBlock(spaceID, s, turn, child)
				})
			}
		})
	})
}

func (a *App) qaWideTableView(spaceID string, s *qaSession, turn *qaTurn, b *qaBlock) {
	maxCols := 0
	for i := range b.children {
		if n := len(b.children[i].cells); n > maxCols {
			maxCols = n
		}
	}
	if maxCols == 0 {
		return
	}
	tableMinW := float32(maxCols) * qaWideTableColMinW
	ui.ScrollView().Key("qa-wide-table").Style(
		style.Direction(style.Horizontal),
		style.Overflow(style.ScrollX),
		style.Radius(8),
		style.BorderWidth(1),
		style.BorderColor(style.Palette.Border.Alpha(0.45)),
	).Children(func() {
		ui.Column().Style(style.MinWidth(tableMinW)).Children(func() {
			for ri := range b.children {
				rowBlk := &b.children[ri]
				row := ui.Row().Key(ri)
				if ri > 0 {
					row.Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border.Alpha(0.35)))
				}
				if rowBlk.header {
					row.Style(style.Background(style.Palette.Text.Alpha(0.04))).Style(style.FontWeight(style.Weight(600)))
				}
				index := 0
				row.Children(func() {
					for ci, cell := range rowBlk.cells {
						box := ui.Box().Key(ci).Style(
							style.Width(qaWideTableColMinW),
							style.Grow(1),
							style.MinWidth(qaWideTableColMinW),
							style.Padding(qaTableCellPad),
							style.Overflow(style.Clip),
						)
						box.Children(func() {
							cellWidth := func() float32 { return max(0, box.Size().Get().Width-2*qaTableCellPad) }
							e := a.qaMarkdownText("cell", spaceID, s, turn, cell.runs, rowBlk.fade, &index, style.Palette.Text, 14, cellWidth)
							switch cell.align {
							case parser.AlignCenter:
								e.Style(style.TextAlign(style.Center))
							case parser.AlignRight:
								e.Style(style.TextAlign(style.End))
							}
						})
					}
				})
			}
		})
	})
}

func (a *App) qaResolveSpaceImage(spaceID, rawURL string) (string, bool) {
	if a == nil || a.state == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", false
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "://") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "mailto:") {
		return "", false
	}
	if unesc, err := url.PathUnescape(trimmed); err == nil {
		trimmed = unesc
	}
	if i := strings.IndexAny(trimmed, "?#"); i >= 0 {
		trimmed = trimmed[:i]
	}
	sp := a.state.Get(spaceID)
	if sp == nil || sp.Root == "" {
		return "", false
	}
	cleanRel := path.Clean(strings.ReplaceAll(trimmed, "\\", "/"))
	cleanRel = strings.TrimPrefix(cleanRel, "/")
	if cleanRel == "" || cleanRel == "." || strings.HasPrefix(cleanRel, "../") || cleanRel == ".." {
		return "", false
	}
	var candidates []string
	candidates = append(candidates, filepath.Join(sp.Root, filepath.FromSlash(cleanRel)))
	if a.doc != nil && a.doc.space != nil && a.doc.space.ID == spaceID && a.doc.rel != "" {
		docDir := path.Dir(a.doc.rel)
		if docDir != "." && docDir != "" {
			joined := path.Clean(path.Join(docDir, cleanRel))
			if !strings.HasPrefix(joined, "../") && joined != ".." {
				candidates = append(candidates, filepath.Join(sp.Root, filepath.FromSlash(joined)))
			}
		}
	}
	rootAbs, err := filepath.Abs(sp.Root)
	if err != nil {
		return "", false
	}
	for _, cand := range candidates {
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(rootAbs, abs)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			return abs, true
		}
	}
	return "", false
}

func qaCachedImageBitmap(absPath string) (*ui.Bitmap, int, int, bool) {
	info, err := os.Stat(absPath)
	if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > 25*1024*1024 {
		return nil, 0, 0, false
	}
	mod := info.ModTime().UnixNano()
	sz := info.Size()

	qaImageCacheMu.Lock()
	if ent, ok := qaImageCache[absPath]; ok && ent.modTime == mod && ent.size == sz {
		qaImageCacheMu.Unlock()
		return ent.bmp, ent.w, ent.h, ent.ok
	}
	qaImageCacheMu.Unlock()

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, 0, 0, false
	}
	bmp, err := editor.DecodeThumbnail(data, 640)
	ent := qaImageCacheEntry{modTime: mod, size: sz}
	if err == nil && bmp != nil {
		w, h := bmp.Size()
		ent.bmp, ent.w, ent.h, ent.ok = bmp, w, h, w > 0 && h > 0
	}

	qaImageCacheMu.Lock()
	if len(qaImageCache) >= qaImageCacheMax {
		clear(qaImageCache)
	}
	qaImageCache[absPath] = ent
	qaImageCacheMu.Unlock()
	return ent.bmp, ent.w, ent.h, ent.ok
}

func (a *App) qaInlineImageView(key any, spaceID, rawURL, alt string, pending bool) {
	label := strings.TrimSpace(alt)
	if label == "" {
		label = path.Base(strings.TrimSpace(rawURL))
	}
	if label == "" || label == "." || label == "/" {
		label = i18n.T("图片")
	}
	if !pending {
		if absPath, ok := a.qaResolveSpaceImage(spaceID, rawURL); ok {
			if bmp, w, h, decoded := qaCachedImageBitmap(absPath); decoded {
				maxW, maxH := float32(280), float32(180)
				scale := min(float32(1), maxW/float32(w), maxH/float32(h))
				dw := max(24, float32(w)*scale)
				dh := max(24, float32(h)*scale)
				imgBox := ui.Box().Key(key).Style(
					style.Width(dw),
					style.Height(dh),
					style.Radius(8),
					style.BorderWidth(1),
					style.BorderColor(style.Palette.Border.Alpha(0.35)),
					style.Overflow(style.Clip),
				).Role(ui.RoleImage).Label(label).Tooltip(label)
				imgBox.Draw(func(p *ui.Painter, r ui.Rect) {
					p.Image(bmp, r, ui.Contain)
				})
				return
			}
		}
	}
	// Graceful fallback pill for external/unresolved/streaming images.
	pill := ui.Row().Key(key).Style(
		style.Padding(1, 6),
		style.Gap(4),
		style.Radius(5),
		style.Align(style.Center),
		style.Background(style.Palette.Text.Alpha(0.06)),
		style.BaselineShift(-3),
	).Role(ui.RoleImage).Label(label).Tooltip(rawURL)
	pill.Children(func() {
		ui.Icon(iconImage).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
	})
}

func (a *App) openQAWikiLink(spaceID, target string) bool {
	if a == nil || a.state == nil {
		return false
	}
	clean := strings.TrimSpace(target)
	if clean == "" {
		return false
	}
	if hash := strings.IndexByte(clean, '#'); hash >= 0 {
		clean = strings.TrimSpace(clean[:hash])
	}
	if clean == "" {
		return false
	}
	if sp, rel, ok := a.findNamedFrom(spaceID, clean); ok {
		return a.openAnywhere(sp.ID, rel)
	}
	a.notify(i18n.T("找不到文档：%s"), clean)
	return false
}

func (a *App) openQALink(spaceID, rawURL string) bool {
	if a == nil || a.state == nil {
		return false
	}
	target := strings.TrimSpace(rawURL)
	if target == "" {
		return false
	}
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "file:") {
		return false
	}
	if hash := strings.IndexByte(target, '#'); hash >= 0 {
		target = strings.TrimSpace(target[:hash])
	}
	if q := strings.IndexByte(target, '?'); q >= 0 {
		target = strings.TrimSpace(target[:q])
	}
	if unesc, err := url.PathUnescape(target); err == nil {
		target = unesc
	}
	target = strings.ReplaceAll(target, "\\", "/")
	if target == "" {
		return false
	}

	sp := a.state.Get(spaceID)
	if sp == nil || sp.Root == "" {
		return false
	}
	tryOpenRel := func(rel string) bool {
		clean := path.Clean(strings.TrimPrefix(rel, "/"))
		if clean == "" || clean == "." || strings.HasPrefix(clean, "../") || clean == ".." {
			return false
		}
		candidates := []string{clean}
		if path.Ext(clean) == "" {
			candidates = append(candidates, clean+".md")
		}
		for _, c := range candidates {
			abs := filepath.Join(sp.Root, filepath.FromSlash(c))
			rootAbs, err1 := filepath.Abs(sp.Root)
			candAbs, err2 := filepath.Abs(abs)
			if err1 != nil || err2 != nil {
				continue
			}
			relCheck, err := filepath.Rel(rootAbs, candAbs)
			if err != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
				continue
			}
			if info, err := os.Stat(candAbs); err == nil && !info.IsDir() {
				return a.openAnywhere(spaceID, c)
			}
		}
		return false
	}

	if tryOpenRel(target) {
		return true
	}
	if a.doc != nil && a.doc.space != nil && a.doc.space.ID == spaceID && a.doc.rel != "" {
		docDir := path.Dir(a.doc.rel)
		if docDir != "." && docDir != "" {
			if tryOpenRel(path.Join(docDir, target)) {
				return true
			}
		}
	}
	// Fallback: match by document title in space.
	title := vault.Title(target)
	if title != "" {
		if foundSp, rel, ok := a.findNamedFrom(spaceID, title); ok {
			return a.openAnywhere(foundSp.ID, rel)
		}
	}
	a.notify(i18n.T("找不到引用的文档：%s"), rawURL)
	return false
}
