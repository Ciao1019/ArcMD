package editor

import (
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/textlayout"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The page's header, as Notion's: an optional cover across the top of the
// card and an optional icon, an emoji, above the title. Pointing at the top
// of the page offers to add whichever is missing.

const (
	// coverHeight is a gradient cover's height, and the least of a picture
	// cover's, which follows the picture's proportions up to coverMax.
	coverHeight = 200
	coverMax    = 360
	iconSize    = 64
)

// headerState is where the header was laid out and which of its pickers
// is open.
type headerState struct {
	// iconRect is the icon's box and coverRect the cover's, empty when
	// there is none; titleTop is where the first block starts.
	iconRect, coverRect ui.Rect
	titleTop            float32
	coverImage          *ui.Bitmap
	coverRes            ImageResource
	icon                *emojiPickerState
	coverOpen           bool
	pickCover           func(done func(url string))
	// moving is set while the picture cover is being repositioned, movingY
	// the part shown so far (Document.CoverY), saved or dropped at the end.
	moving  bool
	movingY float64

	fmRect         ui.Rect
	fmLayout       *textlayout.TextLayout
	fmBarH         float32
	fmBodyY        float32
	fmCollapsed    bool
	fmEditing      bool
	fmDraft        string
	fmFocusPending bool
	fmCopiedAt     time.Time
}

// layoutHeader lays the cover and the icon out and returns where the
// blocks start.
func (e *Editor) layoutHeader(o Options) float32 {
	h := &e.header
	h.iconRect, h.coverRect, h.coverImage, h.coverRes = ui.Rect{}, ui.Rect{}, nil, ImageResource{}
	if e.noteSectionChild {
		return sectionInsetY
	}
	if e.hideHeader {
		top := float32(4)
		if e.headerSlotH > 0 {
			top = e.headerSlotH + 10
		}
		h.titleTop = top
		return top
	}
	y := float32(pageTop)
	if cover := e.Doc.Cover; cover != "" {
		h.coverRect = ui.Rect{X: 0, Y: 0, W: o.Width, H: coverHeight}
		if !strings.HasPrefix(cover, "gradient:") {
			res := e.layoutImageResource(cover, 0, o)
			h.coverImage = res.Bitmap
			h.coverRes = res
			// As much of the picture as its proportions ask for, within
			// bounds: a wide one whole, a tall one a band of it.
			if iw, ih := res.IntrinsicSize(); iw > 0 && ih > 0 {
				h.coverRect.H = min(max(o.Width*ih/iw, coverHeight), coverMax)
			}
		}
		y = h.coverRect.H + 40
	}
	if !h.coverMovable() {
		h.moving = false
	}
	if e.Doc.Icon != "" || h.icon != nil && !e.printing {
		top := y
		if e.Doc.Cover != "" {
			top = h.coverRect.H - iconSize/2
		}
		h.iconRect = ui.Rect{X: e.padding - 4, Y: top, W: iconSize + 8, H: iconSize + 8}
		y = top + iconSize + 24
	}
	y = e.layoutFrontmatter(o, y)
	h.titleTop = y
	return y
}

// coverPlace is where the picture cover is drawn for r, the band: scaled to
// fill it, centred across, and moved up or down by y (Document.CoverY) as
// far as the picture reaches past it.
func coverPlace(b *ui.Bitmap, r ui.Rect, y float64) ui.Rect {
	iw, ih := b.Size()
	if iw <= 0 || ih <= 0 {
		return r
	}
	s := max(r.W/float32(iw), r.H/float32(ih))
	w, h := float32(iw)*s, float32(ih)*s
	return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)*float32(y+1)/2, W: w, H: h}
}

// coverOverflow is how much taller than its band the picture cover is
// drawn, which repositioning moves through.
func (h *headerState) coverOverflow() float32 {
	if h.coverImage == nil {
		return 0
	}
	return coverPlace(h.coverImage, h.coverRect, 0).H - h.coverRect.H
}

// coverMovable reports whether the cover is a picture with more of it than
// its band shows.
func (h *headerState) coverMovable() bool { return h.coverOverflow() > 1 }

// coverY is the part of the picture cover shown: the document's, or the
// one being chosen.
func (e *Editor) coverY() float64 {
	if e.header.moving {
		return e.header.movingY
	}
	return e.Doc.CoverY
}

// paintHeader draws the cover and the icon.
func (e *Editor) paintHeader(p *ui.Painter, bounds ui.Rect) {
	h := &e.header
	if h.coverRect.H > 0 && h.coverRect.Y+h.coverRect.H >= e.Scroll.Y() {
		r := h.coverRect
		r.X += bounds.X
		r.Y += bounds.Y
		switch {
		case h.coverImage != nil:
			bitmap := h.coverImage
			if !e.printing && !e.reduceMotion && !e.windowInactive && r.Y+r.H > bounds.Y+e.Scroll.Y() && r.Y < bounds.Y+e.Scroll.Y()+e.viewport {
				bitmap = h.coverRes.playbackBitmap(p, bitmap)
			}
			place := coverPlace(bitmap, r, e.coverY())
			p.Clip(r, 0, func() { p.Image(bitmap, place, ui.Cover) })
		default:
			colors, ok := e.page.Covers[strings.TrimPrefix(e.Doc.Cover, "gradient:")]
			if !ok {
				colors = [2]style.Color{e.page.Hover, e.page.Hover}
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 120, From: colors[0], To: colors[1], Oklab: true}, 0)
		}
	}
	if h.iconRect.H > 0 {
		r := h.iconRect
		r.X += bounds.X
		r.Y += bounds.Y
		if !e.printing && (h.icon != nil || e.hovered(h.iconRect, 0)) {
			p.Fill(r, e.page.Hover, 8)
		}
		glyph := e.Doc.Icon
		if h.icon != nil && !e.printing {
			glyph = h.icon.glyph.Peek()
		}
		if glyph == "" {
			p.Icon(iconSmile, ui.Rect{X: r.X + 16, Y: r.Y + 16, W: r.W - 32, H: r.H - 32}, e.page.Caption)
		} else {
			span := ui.Span{Text: glyph, Style: style.FontSize(iconSize * .82)}
			w, th := measureSpan(p, span)
			p.RichText(r.X+(r.W-w)/2, r.Y+(r.H-th)/2, 0, span)
		}
	}
	e.paintFrontmatter(p, bounds)
}

// hasPictureCover reports whether the page currently displays a picture cover
// (rather than no cover or a gradient) with decoded visuals ready to zoom.
func (e *Editor) hasPictureCover() bool {
	return e.Doc.Cover != "" && !strings.HasPrefix(e.Doc.Cover, "gradient:") && e.header.coverRes.HasVisual()
}

// headerShown reports whether the pointer is at the top of the page, where
// the header offers its buttons.
func (e *Editor) headerShown() bool {
	if e.hideHeader {
		return false
	}
	return e.header.icon != nil || e.header.coverOpen || e.header.moving ||
		e.pointerInside && e.pointer.Y < e.header.titleTop+56 && e.pointer.Y >= e.Scroll.Y()-1
}

// headerButton is a quiet text button of the header.
func (e *Editor) headerButton(key string, icon *ui.SVG, label string, solid bool) ui.Element {
	b := ui.ButtonBase().Key(key).Style(style.Height(28), style.Padding(0, 8, 0, 8), style.Gap(6), style.Radius(6), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(label).KeepFocus()
	if solid {
		b.Style(style.Background(style.Palette.Background.Alpha(.86)))
	}
	hover := e.page.Hover
	if solid {
		hover = style.Palette.Background
	}
	b.Style(style.Hover(style.Background(hover)))
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14), style.TextColor(e.page.Caption))
		ui.Text(label).Style(style.FontSize(13), style.TextColor(e.page.Caption))
	})
	return b
}

// headerControls are the header's buttons, in the surface's coordinates:
// add an icon or a cover above the title, change or remove the cover on
// it, and the icon itself, which opens its picker.
func (e *Editor) headerControls(surface ui.Element, o Options) {
	if e.printing || e.hideHeader {
		return
	}
	h := &e.header
	if !e.ReadOnly && h.iconRect.H > 0 {
		b := ui.ButtonBase().Key("page-icon").Style(style.Position(style.Absolute), style.Left(h.iconRect.X), style.Top(h.iconRect.Y), style.Radius(8), style.Cursor(style.CursorPointer)).Style(style.Width(h.iconRect.W), style.Height(h.iconRect.H)).
			Label(i18n.T("更换图标")).Tooltip(i18n.T("更换图标")).KeepFocus()
		b.OnClick(e.EditPageIcon)
	}
	if !e.headerShown() {
		return
	}
	if !e.ReadOnly && h.moving {
		e.coverMover()
		return
	}
	isPictureCover := e.Doc.Cover != "" && !strings.HasPrefix(e.Doc.Cover, "gradient:") && h.coverRes.HasVisual()
	if h.coverRect.H > 0 && (e.hovered(h.coverRect, 0) || h.coverOpen) && (!e.ReadOnly || isPictureCover) {
		hudLook := ImageHUDLookOf(ui.Current().Theme(), e.page)
		ui.Row().Key("cover-buttons").Style(style.Position(style.Absolute), style.Right(e.rightPadding), style.Top(h.coverRect.H-40), style.Gap(6)).Children(func() {
			if isPictureCover {
				ImageHUDButton("cover-zoom", iconMaximize, i18n.T("放大查看"), hudLook, ImageHUDButtonOpts{KeepFocus: true}).OnClick(func() {
					sb := e.surfaceBounds(surface)
					origin := ui.Rect{
						X: sb.X + h.coverRect.X,
						Y: sb.Y + h.coverRect.Y,
						W: h.coverRect.W,
						H: h.coverRect.H,
					}
					e.openImageLightbox(coverGalleryID, imageName(e.Doc.Cover), h.coverRes, origin, e.Doc.Cover, o)
					e.invalidate()
				})
			}
			if !e.ReadOnly {
				if h.coverMovable() {
					ImageHUDButton("cover-move", iconMove, i18n.T("调整位置"), hudLook, ImageHUDButtonOpts{KeepFocus: true}).OnClick(func() {
						h.moving, h.movingY, h.coverOpen = true, e.Doc.CoverY, false
						e.invalidate()
					})
				}
				ImageHUDButton("cover-change", iconImage, i18n.T("更换封面"), hudLook, ImageHUDButtonOpts{KeepFocus: true}).OnClick(func() {
					h.coverOpen = !h.coverOpen
					e.invalidate()
				})
				ImageHUDButton("cover-remove", iconTrash, i18n.T("移除封面"), hudLook, ImageHUDButtonOpts{KeepFocus: true}).OnClick(func() {
					e.Engine.SetCover("")
					h.coverOpen = false
				})
			}
		})
	}
	if e.ReadOnly {
		return
	}
	hasFM := strings.TrimSpace(e.Doc.Frontmatter) != "" || h.fmEditing
	canAddFM := !e.hideFrontmatter && !hasFM
	if h.iconRect.H > 0 && e.Doc.Cover != "" && !canAddFM {
		return
	}
	top := float32(12)
	left := e.padding - 8
	switch {
	case e.Doc.Cover != "" && h.iconRect.H > 0:
		left = h.iconRect.X + h.iconRect.W + 8
		top = h.coverRect.H + 8
	case e.Doc.Cover != "":
		top = h.coverRect.H + 8
	case h.iconRect.H > 0:
		top = h.iconRect.Y - 36
	}
	ui.Row().Key("header-add").Style(style.Position(style.Absolute), style.Left(left), style.Top(max(4, top)), style.Gap(4)).Children(func() {
		if h.iconRect.H == 0 {
			e.headerButton("icon-add", iconSmile, i18n.T("添加图标"), false).OnClick(e.EditPageIcon)
		}
		if e.Doc.Cover == "" {
			e.headerButton("cover-add", iconImage, i18n.T("添加封面"), false).OnClick(func() {
				e.Engine.SetCover("gradient:" + document.CoverGradients[0])
				h.coverOpen = true
			})
		}
		if canAddFM {
			e.headerButton("frontmatter-add", iconFileCode, i18n.T("添加元数据"), false).OnClick(func() {
				e.startFrontmatterEdit()
			})
		}
	})
}

// A cover can leave too little vertical room for the minimum picker height.
// Keep the entire preview visible, including in the right pane of a split.
func pageIconPanelBounds(anchor ui.Rect, window ui.Size) ui.Rect {
	const gap, margin, height = 6, 8, 350
	r := emojiPanelBounds(anchor, window.Width, window.Height, height)
	if r.Y+r.H+gap <= anchor.Y || r.Y >= anchor.Y+anchor.H+gap {
		return r
	}
	left, right := anchor.X-gap-margin, window.Width-margin-anchor.X-anchor.W-gap
	if room := max(left, right); room >= 280 {
		r.W = min(r.W, room)
		r.X = anchor.X + anchor.W + gap
		if left > right {
			r.X = anchor.X - gap - r.W
		}
		r.H = min(height, window.Height-2*margin)
		r.Y = max(margin, min(anchor.Y+(anchor.H-r.H)/2, window.Height-margin-r.H))
		return r
	}
	// In a narrow pane keep the larger vertical space and scroll the grid.
	above, below := anchor.Y-gap-margin, window.Height-margin-anchor.Y-anchor.H-gap
	r.H = max(0, max(above, below))
	r.Y = margin
	if below > above {
		r.Y = anchor.Y + anchor.H + gap
	}
	return r
}

// The preview belongs to this mounted editor. A press on the page (including
// its icon) confirms without moving the caret or activating a link underneath.
func (e *Editor) pageIconPicker(anchor ui.Rect, window ui.Size) {
	state := e.header.icon
	doc := e.Doc
	finish := func(commit, focus bool) {
		if e.header.icon != state {
			return
		}
		e.dismissPageIcon()
		glyph := state.glyph.Peek()
		if commit && e.Doc == doc {
			e.commitPageIcon(glyph)
		}
		if focus {
			e.Focus()
		}
		e.invalidate()
	}
	themedOverlay(func() {
		r := e.scrollBounds
		ui.Box().Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Width(r.W), style.Height(r.H)).
			OnPointerMove(func(float32, float32) {}).KeepFocus().OnPressInside(e.Focus)
	})
	e.emojiPanel(*state, "page-icons", pageIconPanelBounds(anchor, window), finish, func(pal glassMenuPalette, pick func(string)) {
		ui.Row().Style(style.Height(22), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(i18n.T("页面图标")).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(pal.muted))
			if doc.Icon != "" {
				e.headerButton("icon-remove", iconTrash, i18n.T("移除图标"), false).Style(style.Height(22), style.Hover(style.Background(pal.highlight))).OnClick(func() { pick(""); finish(true, true) })
			}
		})
	})
}

func (e *Editor) commitPageIcon(glyph string) {
	if e.ReadOnly || e.mount == nil || glyph == e.Doc.Icon {
		return
	}
	opts := e.mount.options
	e.Engine.SetPageIcon(glyph)
	rememberEmoji(opts, glyph)
}

func (e *Editor) dismissPageIcon() {
	if e.header.icon != nil {
		e.header.icon = nil
		if e.Doc.Icon == "" {
			e.ready = false
		}
	}
}

func (e *Editor) coverPopup(bounds ui.Rect) {
	h := &e.header
	themedOverlay(func() {
		if h.coverOpen {
			x := bounds.X + bounds.W - e.rightPadding - 300
			y := bounds.Y + h.coverRect.H - e.Scroll.Y() + 2
			panel := ui.Column().Key("page-covers").Style(style.Position(style.Absolute), style.Left(max(8, x)), style.Top(y), style.Width(300), style.Padding(10), style.Gap(10))
			e.popover(panel).Children(func() {
				ui.Text(i18n.T("封面")).Style(style.FontSize(12), style.TextColor(style.Palette.Text))
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
					for _, name := range document.CoverGradients {
						colors := e.page.Covers[name]
						value := "gradient:" + name
						sw := ui.ButtonBase().Key("cover:"+name).Style(style.Width(82), style.Height(44)).Style(style.Radius(6), style.Cursor(style.CursorPointer)).Label(i18n.T("封面：") + coverName(name)).
							Tooltip(coverName(name)).KeepFocus()
						on := e.Doc.Cover == value

						sw.Draw(func(p *ui.Painter, r ui.Rect) {
							p.FillGradient(r, ui.LinearGradient{Angle: 120, From: colors[0], To: colors[1], Oklab: true}, 6)
							if on {
								p.Border(r, style.Palette.Accent, 2, 6)
							} else if p.Hovered() {
								p.Border(r, style.Palette.Text.Alpha(.25), 1, 6)
							}
						})
						sw.OnClick(func() {
							e.Engine.SetCover(value)
						})
					}
				})
				if h.pickCover != nil {
					e.headerButton("cover-upload", iconImage, i18n.T("使用图片…"), false).OnClick(func() {
						h.coverOpen = false
						e.invalidate()
						e.header.pickCover(func(url string) {
							if url != "" {
								e.Engine.SetCover(url)
							}
						})
					})
				}
			})
		}
	})
}

// coverName names a cover gradient for people.
func coverName(name string) string {
	switch name {
	case "dawn":
		return i18n.T("晨光")
	case "sea":
		return i18n.T("海")
	case "forest":
		return i18n.T("森林")
	case "dusk":
		return i18n.T("暮色")
	case "sand":
		return i18n.T("沙")
	case "ink":
		return i18n.T("墨")
	}
	return name
}

// closeHeader puts the header's pickers away.
func (e *Editor) closeHeader() bool {
	open := e.header.icon != nil || e.header.coverOpen || e.header.moving || e.header.fmEditing
	e.dismissPageIcon()
	e.header.coverOpen, e.header.moving = false, false
	e.header.fmEditing, e.header.fmFocusPending = false, false
	return open
}

// coverMover repositions the picture cover, as Notion's: the picture
// follows the pointer dragging it up or down, and is kept with 保存位置 or
// dropped with 取消 or Escape.
func (e *Editor) coverMover() {
	h := &e.header
	r := h.coverRect
	hudLook := ImageHUDLookOf(ui.Current().Theme(), e.page)
	pad := ui.Box().Key("cover-mover").Style(style.Position(style.Absolute), style.Left(r.X), style.Top(r.Y), style.Cursor(style.CursorGrab), style.BorderWidth(1.5), style.BorderColor(hudLook.Accent.Alpha(0.85))).Style(style.Width(r.W), style.Height(r.H)).
		Role(ui.RoleSlider).Label(i18n.T("封面位置")).KeepFocus()
	pad.Style(style.Pressed(style.Cursor(style.CursorGrabbing)))
	dragBy(pad, func(_, dy float32) {
		if over := h.coverOverflow(); over > 0 {
			// The picture moves with the pointer: dragging it down shows
			// more of its top.
			h.movingY = min(max(h.movingY-2*float64(dy/over), -1), 1)
			e.repaintSurfaces()
		}
	}, nil)
	pad.Children(func() {
		ImageHUDHint("cover-mover-hint", iconMove, i18n.T("拖动图片以调整位置"), hudLook, false).
			Style(style.Position(style.Absolute), style.Left(max(12, e.padding)), style.Top(12))
	})
	ui.Row().Key("cover-buttons").Style(style.Position(style.Absolute), style.Right(e.rightPadding), style.Top(r.H-40), style.Gap(6)).Children(func() {
		CoverPositionBar("cover", hudLook, false,
			func() {
				h.movingY = 0
				e.repaintSurfaces()
			},
			func() {
				h.moving = false
				e.invalidate()
			},
			func() {
				h.moving = false
				e.Engine.SetCoverY(h.movingY)
			},
		)
	})
}
