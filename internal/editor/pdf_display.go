package editor

import (
	"fmt"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Only local PDFs use the attachment picker. A website ending in .pdf
// keeps its ordinary web actions and never enters the local PDF reader.
func localPDFLink(raw string) bool {
	if raw == "" || !IsPDFURL(raw) || !safeLinkURL(raw) || strings.HasPrefix(raw, "//") {
		return false
	}
	_, scheme := extractURIScheme(raw)
	return !scheme
}

// A PDF preview occupies a whole block. Do not consume surrounding prose,
// other links or inline images when switching back to a preview.
func pdfLinkBlock(b *document.Block) bool {
	if b == nil || b.Kind != "paragraph" || len(b.Runs) == 0 || !localPDFLink(b.Runs[0].Style.Link) {
		return false
	}
	for _, r := range b.Runs {
		if r.IsImage() || r.Style.Link != b.Runs[0].Style.Link {
			return false
		}
	}
	return true
}

// Keep the same block ID and link destination across all three views.
// Only the preview is an embed, so ordinary links and cards never load
// the PDF or mount its reader. The link form also works in other readers.
func (e *Editor) switchPDFView(id, raw string, v linkView) {
	if e.ReadOnly || e.Composing() || !localPDFLink(raw) {
		return
	}
	l, ok := e.Engine.LeafByID(id)
	if !ok {
		return
	}
	b := l.Block
	current := viewPreview
	switch {
	case isPDFEmbed(b) && b.URL == raw:
	case pdfLinkBlock(b) && b.Runs[0].Style.Link == raw:
		current = viewText
		if isWebCard(b) {
			current = viewCard
		}
	default:
		return
	}
	if current == v || (v != viewText && v != viewCard && v != viewPreview) {
		return
	}
	if current == viewPreview {
		if viewer := e.pdfs[id]; viewer != nil {
			viewer.ClearBitmaps()
		}
		delete(e.pdfs, id)
		delete(e.pdfEmbedRev, id)
		delete(e.pdfRestPages, id)
	}
	e.clearBlocks()
	e.Engine.Edit(func() {
		if b.Text() == "" {
			clean, _ := ParsePDFURLPage(raw)
			b.Runs = []document.Run{{Text: imageName(clean)}}
		}
		link := raw
		if v == viewPreview {
			b.Kind, b.URL = "image", raw
			link = ""
		} else {
			b.Kind, b.URL = "paragraph", ""
			b.ImageWidth, b.ImageHeight = 0, 0
		}
		for i := range b.Runs {
			st := &b.Runs[i].Style
			st.Link = link
			st.Web = document.LinkDisplay{Card: v == viewCard}.WebLink()
		}
		e.SetSelection(l.Start, l.Start)
	})
	e.sync()
	e.Focus()
	e.invalidate()
}

func (e *Editor) pdfViewMenu(m *PopupMenu, id, raw string) {
	for _, v := range pdfViews {
		GlassCheckMenuItem(m, v.icon(), v.label(), v == viewPreview).OnClick(func() {
			e.switchPDFView(id, raw, v)
		})
	}
}

func (e *Editor) pdfViewButton(id, raw string, shown *ui.Signal[bool], bg, border s.Color, compact bool) {
	parts := ui.MenuBase(shown)
	btn := parts.Trigger.Key("pdf-view:" + id).KeepFocus().Label(i18n.T("切换 PDF 视图")).Tooltip(i18n.T("显示为"))
	btn.Style(s.Height(26), s.Padding(0, 8), s.Gap(4), s.Align(s.Center), s.Radius(7), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Cursor(s.CursorPointer), s.Hover(s.Background(ui.Current().Theme().Background)))
	btn.Children(func() {
		ui.Icon(iconFileDoc).Style(s.FontSize(13), s.TextColor(e.page.Caption))
		if !compact {
			ui.Text(i18n.T("显示为")).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(e.page.Caption), s.NoWrap(true))
		}
		ui.Icon(iconChevron).Style(s.FontSize(12), s.TextColor(e.page.Caption))
	})
	opts := GlassPopoverMenuButtonOptions(ui.Current().Theme(), e.page, ui.PopoverMenuButtonOptions{Open: shown})
	GlassPopupPage(parts, opts, func() Page { return e.page }, nil, nil, func(m *PopupMenu) { e.pdfViewMenu(m, id, raw) })
}

func (card *webCardLayout) paintPDF(p *ui.Painter, box ui.Rect, t *ui.Theme, label, raw string, z float32) {
	x, width := box.X+16*z, box.W-32*z
	mid := box.Y + box.H/2
	if width >= 96*z {
		p.Fill(ui.Rect{X: x, Y: mid - 18*z, W: 36 * z, H: 36 * z}, t.Accent.Alpha(.09), 8*z)
		p.Icon(iconFileDoc, ui.Rect{X: x + 8*z, Y: mid - 10*z, W: 20 * z, H: 20 * z}, t.Accent)
		x += 48 * z
		width -= 48 * z
	}
	if width >= 120*z {
		p.Icon(iconExternalLink, ui.Rect{X: x + width - 16*z, Y: mid - 8*z, W: 16 * z, H: 16 * z}, t.TextMuted)
		width -= 28 * z
	}
	if width <= 0 {
		return
	}
	title := card.title.shape(label, 14*z, s.Semibold, width)
	_, h := title.Size()
	title.Draw(p, x, mid-10*z-h/2, t.Text)
	clean, page := ParsePDFURLPage(raw)
	detail := "PDF"
	if page > 0 {
		detail += "  ·  " + fmt.Sprintf(i18n.T("第 %d 页"), page)
	}
	if name := imageName(clean); name != label {
		detail += "  ·  " + name
	}
	sub := card.url.shape(detail, 12*z, s.Regular, width)
	_, h = sub.Size()
	sub.Draw(p, x, mid+10*z-h/2, t.TextMuted)
}
