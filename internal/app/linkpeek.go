package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A peek owns no navigation history. A document joins the resident set only
// while needed, so save, file watching and promotion all see the same edits.
type linkPeek struct {
	open, full          bool
	from, doc           *document
	target              editor.PeekTarget
	title, detail, file string
	snapshot            *editor.Editor
}

func (a *App) peekLink(from *document, target editor.PeekTarget) bool {
	if a.cfg.Phone || a.linkPeek != nil || from == nil || from.isMDZ() || !a.activateDocument(from) {
		return false
	}
	p := &linkPeek{open: true, from: from, target: target}
	var sp *space.Space
	var rel string
	var page int
	var anchor string
	switch {
	case target.Footnote != "":
		ed := from.activeRichEditor()
		if ed == nil {
			return false
		}
		leaf, ok := ed.LeafByID(target.Footnote)
		if !ok {
			return false
		}
		p.title = i18n.T("脚注")
		p.detail = leaf.Block.Text()
	case target.Wiki != "":
		var found bool
		sp, rel, found = a.findWiki(from.space.ID, from.rel, target.Wiki)
		if !found {
			p.title = target.Wiki
			p.detail = i18n.T("尚未创建这篇笔记")
		}
	case target.URL != "":
		u := target.URL
		if target.Image && isRemoteImageURL(u) {
			p.title = filepath.Base(u)
			break
		}
		if target.Embed {
			u = from.shownURL(u)
		}
		raw, file, fragment, doc := splitDocumentLink(u)
		if file == "" {
			return false
		}
		switch {
		case editor.IsPDFURL(u):
			sp, rel, p.file, page, _ = a.resolvePDFRef(from, u)
		case editor.IsBookURL(u):
			sp, rel, p.file, page, anchor, _ = a.resolveBookRef(from, u)
		case doc:
			if r, h, ok := from.resolveLink(u); ok {
				sp, rel, p.target.Heading = from.space, r, h
			} else if from.space.IsExternal() {
				p.file, _ = from.localImage(raw)
				p.target.Heading = fragment
			}
		default:
			if target.Image {
				p.file, _ = from.displayImage(raw)
			} else {
				p.file, _ = from.localImage(raw)
			}
			p.target.Image = target.Image || isImage(file)
		}
		if sp == nil {
			info, err := os.Stat(p.file)
			if err != nil || !info.Mode().IsRegular() {
				return false
			}
			p.title = filepath.Base(p.file)
			p.detail = formatAttachmentBytes(info.Size())
			if !doc {
				p.target.URL = raw
			}
		}
	default:
		return false
	}
	if sp != nil && !a.prepareLinkPeek(p, sp, rel, page, anchor) {
		return true
	}
	a.linkPeek = p
	a.modelChanged()
	return true
}

// Reuse live edits and position the preview before its first layout.
func (a *App) prepareLinkPeek(p *linkPeek, sp *space.Space, rel string, page int, anchor string) bool {
	if !sp.IsExternal() {
		rel = vault.Spelling(sp.Root, rel)
	}
	d := a.residentDocument(sp.ID, rel)
	if d == nil {
		text, err := readDocSource(sp, rel)
		if err != nil {
			a.notify("打开 %s 失败。%v", vault.Title(rel), err)
			return false
		}
		d = a.openDoc(sp, rel, text, false)
	} else if d.source || slices.Contains(a.visibleDocuments(), d) || a.inWindow(d) {
		// Never mount one editor twice. In particular a self-link must not move
		// the original selection, or toggle an existing source editor.
		if !d.isPDF() && !d.isBook() && !d.isWhiteboard() && !d.isDatabase() && !d.isMDZ() {
			doc := d.committedForRead().Clone()
			p.snapshot = editor.FromOwnedDocument(doc)
			p.snapshot.SetReadOnly(true)
			if p.target.Heading != "" {
				if id := findHeadingByFragment(doc, p.target.Heading); id != "" {
					p.snapshot.Engine.Reveal(id)
					p.snapshot.ScrollToBlock(id)
				}
			}
		} else {
			p.detail = d.plainText()
			if p.detail == "" {
				p.detail = d.title()
			}
		}
	}
	p.doc, p.title = d, d.title()
	if d.loadErr != nil {
		p.detail = d.loadErr.Error()
	} else if p.snapshot == nil && p.detail == "" {
		switch {
		case d.isPDF() && page > 0:
			d.pdf.GoToPage(page-1, true)
		case d.isBook() && anchor != "":
			d.book.GoToChapterAnchor(max(0, page-1), anchor, true)
		case d.isBook() && page > 0:
			d.book.GoToChapter(page-1, true)
		default:
			a.jumpToHeading(d, p.target.Heading)
		}
	}
	return true
}

func (a *App) dismissLinkPeek(p *linkPeek) {
	if p != a.linkPeek {
		return
	}
	p.open = false
	a.linkPeek = nil
	if p.snapshot != nil && a.peekBeside != p {
		p.snapshot.ClearImages()
	}
	if d := p.doc; d != nil && !a.isResidentDocument(d) {
		if inPins(d.space, d.rel) || d.loadErr == nil && d.hasUnsavedChanges() {
			a.stayOpen(d)
		} else {
			a.retireClosedDocuments(d)
		}
	}
	a.modelChanged()
}

func (a *App) leaveLinkPeek(p *linkPeek) {
	if a.linkPeek != p {
		return
	}
	// Embedded media are focusable controls. Restoring modal focus alone
	// would send the next keystroke to the picture instead of the editor.
	closeAndFocus := func() {
		a.dismissLinkPeek(p)
		if a.doc == p.from && p.from != nil {
			if ed := p.from.activeRichEditor(); ed != nil {
				ed.Focus()
			}
		}
	}
	if d := p.doc; d != nil && p.snapshot == nil && p.detail == "" && d.loadErr == nil && d != p.from {
		if a.autosaveEnabled() {
			if !a.flushDocs([]*document{d}) {
				return
			}
		} else if !inPins(d.space, d.rel) && !a.confirmLeaveDocs([]*document{d}, closeAndFocus) {
			return
		}
	}
	closeAndFocus()
}

func (a *App) expandLinkPeek(p *linkPeek, split bool) {
	if a.linkPeek != p || !a.activateDocument(p.from) {
		return
	}
	if d := p.doc; d != nil && d != p.from {
		if split {
			a.openSplit(d.space, d.rel, false, false)
			if a.doc == d {
				a.dismissLinkPeek(p)
				if p.snapshot != nil {
					a.jumpToHeading(d, p.target.Heading)
				}
			}
		} else {
			a.openAnywhere(d.space.ID, d.rel, func(opened *document) {
				a.dismissLinkPeek(p)
				if a.split != nil && a.doc == opened {
					a.suspendSplit()
					a.session(a.state.ActiveSpace().ID).splitShown = false
				}
				if p.snapshot != nil {
					a.jumpToHeading(opened, p.target.Heading)
				}
			})
		}
		return
	}
	if split {
		a.focus = false
		a.closePeekBeside()
		a.peekBeside = p
		a.dismissLinkPeek(p)
		return
	}
	switch {
	case p.target.Footnote != "":
		a.dismissLinkPeek(p)
		if ed := p.from.activeRichEditor(); ed != nil {
			at := p.target.Reference
			ed.SetSelection(at, at)
			ed.FollowFootnote()
		}
	case p.doc == p.from:
		a.dismissLinkPeek(p)
		a.jumpToHeading(p.from, p.target.Heading)
	case p.target.Wiki != "":
		a.dismissLinkPeek(p)
		a.navigateInPane(p.from, func() { a.openWiki(p.target.Wiki) })
	case p.target.Image:
		if p.target.OpenImage != nil {
			a.dismissLinkPeek(p)
			p.target.OpenImage()
			return
		}
		p.full = true
		a.modelChanged()
	case p.file != "":
		a.dismissLinkPeek(p)
		a.followLink(p.target.URL)
	}
}

func (a *App) linkPeekModal() {
	p := a.linkPeek
	size := ui.Current().Size()
	small := p.target.Footnote != ""
	width := func() float32 {
		a.watchModel()
		w := size.Get().Width - 40
		if small {
			return min(w, 370)
		}
		if p.full {
			return w
		}
		return min(w, 820)
	}
	height := func() float32 {
		a.watchModel()
		h := size.Get().Height - 40
		if small {
			return min(h, min(232, 118+float32(len([]rune(p.detail))/20)*22))
		}
		if p.full {
			return h
		}
		if p.doc == nil && !p.target.Image {
			return min(h, 152)
		}
		return min(h, h*.88)
	}
	a.spaceModalWithDismiss("link-peek", &p.open, func() { a.leaveLinkPeek(p) }, func(t *ui.Theme) {
		ui.Column().Style(style.Width(width), style.Height(height), style.Overflow(style.Clip), style.Radius(a.uiRadius(14))).Children(func() {
			a.linkPeekToolbar(p, false)
			modelView(a, func() *document { return p.doc }, func() {
				dt := a.documentTheme(a.paperDarkForDoc(p.from))
				ui.Themed(dt).Style(style.Grow(1), style.MinHeight(0), style.Background(dt.Background), style.Overflow(style.Clip)).Children(func() {
					a.linkPeekBody(p)
				})
			})
		})
	}, func(panel ui.Element) {
		panel.Style(style.Padding(0), style.Gap(0))
		if small {
			panel.Style(style.Position(style.Absolute), style.Left(func() float32 { return max(20, min(p.target.Point.X-24, size.Get().Width-width()-20)) }), style.Top(func() float32 {
				y := p.target.Point.Y + 18
				if y+height() > size.Get().Height-20 {
					y = p.target.Point.Y - 18 - height()
				}
				return max(20, y)
			}))
		}
	})
}

func (a *App) linkPeekToolbar(p *linkPeek, beside bool) {
	ui.Row().Style(style.Height(46), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 10, 0, 16), style.Gap(4)).Children(func() {
		ui.Text(func() string {
			a.watchModel()
			if p.doc != nil {
				return p.doc.title()
			}
			return p.title
		}).Style(style.FontWeight(600), style.FontSize(14), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Tooltip(p.title)
		button := func(key string, icon *ui.SVG, label string, run func()) {
			label = i18n.T(label)
			b := iconButton("link-peek-"+key, icon, label, label, false).OnClick(run)
			if key == "full" && p.target.Image {
				a.opensOn(b)
			}
		}
		if !beside && p.target.Edit != nil {
			button("edit", iconPencil, "编辑链接", func() { a.dismissLinkPeek(p); p.target.Edit() })
		}
		if p.file != "" && p.doc == nil {
			button("folder", iconFolder, "在文件夹中显示", func() { a.revealImage(p.from, p.target.URL) })
		}
		if beside {
			button("close", iconX, "关闭预览", a.closePeekBeside)
			return
		}
		if (p.doc != nil || p.file != "" || p.target.Image || p.target.Footnote != "") && !a.inWindow(p.doc) {
			button("split", iconColumns2, "在分屏中打开", func() { a.expandLinkPeek(p, true) })
		}
		if p.doc == nil && p.target.Footnote == "" && !p.target.Image {
			label := "用默认应用打开"
			if p.target.Wiki != "" {
				label = "打开笔记"
			}
			button("open", iconExternalLink, label, func() { a.expandLinkPeek(p, false) })
		} else {
			button("full", iconMaximize2, "打开为整页", func() { a.expandLinkPeek(p, false) })
		}
		button("close", iconX, "关闭预览", func() { a.leaveLinkPeek(p) })
	})
}

func (a *App) linkPeekBody(p *linkPeek) {
	switch {
	case p.snapshot != nil:
		opts := a.editorOptionsFor(760, false, p.doc)
		opts.Peek = nil
		opts.Footer = nil
		opts.OnDocumentChange = nil
		editor.View(p.snapshot, opts)
	case p.doc != nil && p.detail == "":
		d := p.doc
		a.documentStrip(func() *document { return d })
		switch {
		case d.isPDF(), d.isBook(), d.isDatabase(), d.isMDZ(), d.isWhiteboard():
			a.documentContent(d, 760)
		default:
			a.documentEditor(d, 760, false)
		}
	case p.target.Image:
		var res editor.ImageResource
		modelView(a, func() bool {
			res = a.imageResourceFor(p.from, p.target.URL)
			return res.Loading
		}, func() {
			if !res.Loading && !res.HasVisual() {
				ui.Text(i18n.T("无法读取图片，请检查文件及访问权限。")).Style(style.Margin(16))
				return
			}
			ui.Box().Key("link-peek-image").Style(style.Grow(1), style.MinHeight(0), style.Margin(12)).Draw(func(pt *ui.Painter, r ui.Rect) {
				if bmp := res.BitmapFor(pt.Theme().Dark); bmp != nil {
					pt.Image(bmp, r, ui.Contain)
				} else if svg := res.SVGFor(pt.Theme().Dark); svg != nil {
					pt.Image(svg, r, ui.Contain)
				}
			})
		})
	default:
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(18)).Children(func() {
			if p.file != "" {
				ui.Text(p.target.URL).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.MaxLines(2))
			}
			ui.Text(strings.TrimSpace(p.detail)).Style(style.FontSize(15))
		})
	}
}

// Attachments and same-note references have no independent document to put
// in a split group. Keep their read-only pane local to the originating page.
func (a *App) linkPeekWorkspace(d *document, width float32) {
	ui.DynamicOn(func() *linkPeek {
		a.watchModel()
		if p := a.peekBeside; p != nil && p.from == d {
			return p
		}
		return nil
	}, func(p *linkPeek) {
		if p == nil {
			a.documentMapWorkspace(d, width)
			return
		}
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			pane := style.Of(style.Width(style.Percent(50)), style.MinWidth(0), style.MinHeight(0), style.Overflow(style.Clip))
			ui.Column().Style(pane).Children(func() { a.documentMapWorkspace(d, width/2) })
			ui.Column().Key("link-peek-side").Style(pane, style.BorderWidth(0, 0, 0, 1), style.BorderColor(style.Palette.Border)).Children(func() {
				a.linkPeekToolbar(p, true)
				a.linkPeekBody(p)
			})
		})
	})
}

func (a *App) closePeekBeside() {
	if p := a.peekBeside; p != nil {
		a.peekBeside = nil
		if p.snapshot != nil {
			p.snapshot.ClearImages()
		}
		a.modelChanged()
	}
}
