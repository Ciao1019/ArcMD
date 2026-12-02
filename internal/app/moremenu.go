package app

import (
	"fmt"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	uiglass "github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	moreMenuWidth    float32 = 272
	moreSubMenuWidth float32 = 216
	morePanelRadius  float32 = 15
	moreRowRadius    float32 = 8
	moreRowHeight    float32 = 28
	// Parent padding (7) + border (1) + visible gap (4) = 12 DIP.
	moreSubMenuOffset float32 = 12
)

var moreMenuTransition = ui.ElementTransition{
	Duration: 115 * time.Millisecond,
	Position: true,
	Size:     true,
	Colors:   true,
	Enter:    &ui.Motion{Opacity: 0.90, Scale: 0.96, Y: -3},
}

func moreSubmenuOpenedLeft(at, self ui.Anchor) bool {
	return at == ui.AnchorTopStart || at == ui.AnchorBottomStart || at == ui.AnchorTopLeft || at == ui.AnchorBottomLeft ||
		self == ui.AnchorTopEnd || self == ui.AnchorBottomEnd || self == ui.AnchorTopRight || self == ui.AnchorBottomRight
}

func moreSubmenuOpenedBottom(at ui.Anchor) bool {
	return at == ui.AnchorBottomEnd || at == ui.AnchorBottomStart || at == ui.AnchorBottomLeft || at == ui.AnchorBottomRight
}

func styleMorePanel(panel ui.Element, width float32, pal moreMenuLook, drawExtra ...func(*ui.Painter, ui.Rect)) {
	var extra func(*ui.Painter, ui.Rect)
	if len(drawExtra) > 0 {
		extra = drawExtra[0]
	}
	panel.Width(width).Background(ui.Transparent).NoShadow().Radius(morePanelRadius).Padding(7).Gap(3).
		Material(uiglass.Glass{Style: uiglass.Regular, Tint: pal.glassTint, Clarity: pal.clarity}).
		BorderWidth(1).BorderLinearGradient(pal.rimGrad).
		Shadow(0, 18, 42, -8, pal.shadow).
		Draw(func(pt *ui.Painter, r ui.Rect) {
			paintMoreMenuPanel(pt, r, morePanelRadius, pal)
			if extra != nil {
				extra(pt, r)
			}
		}).
		Transition(moreMenuTransition)
}

type moreMenuSubKey struct{}

type moreMenuSubState struct {
	openRow int
	subHi   bool
}

// moreSubmenuRowInset is what a more-menu submenu row takes from the panel
// around its label: the panel's padding (7 each side) and border (1), the
// row's own ((0, 9)), and the icon and its gap (14.5 + 9). A row also
// spends 13 + 9 on the chevron that opens a submenu of its own, which the
// rows moreSubmenuWidth measures are leaves of theirs.
const moreSubmenuRowInset float32 = 2*(7+1) + 2*9 + 14.5 + 9

// moreSubmenuWidth returns the width a submenu of at least width holds its
// rows in whole: the wider of width, and what the widest of labels takes at
// the size actionRow draws them, plus moreSubmenuRowInset. It is measured
// when the menu is built rather than fixed, so that the Notion imports,
// whose labels a narrower menu cut to an ellipsis, and the longer labels of
// other languages, widen their menu instead: what a label takes depends on
// the font the reader's system draws it in, which a fixed width cannot
// know.
func moreSubmenuWidth(c *ui.Context, width float32, labels ...string) float32 {
	var widest float32
	for _, label := range labels {
		if w, _ := c.MeasureText(0, ui.Span{Text: label, Font: "system-ui", Size: 13}); w > widest {
			widest = w
		}
	}
	return max(width, widest+moreSubmenuRowInset)
}

func applyMoreSubmenuGap(panel ui.Element) {
	panel.Attach(ui.AnchorTopStart, ui.AnchorTopEnd).AttachEdgeMargin(12)
	at, self := panel.AttachedAnchors()
	openedLeft := moreSubmenuOpenedLeft(at, self)
	openedBottom := moreSubmenuOpenedBottom(at)
	dx := moreSubMenuOffset
	if openedLeft {
		dx = -moreSubMenuOffset
	}
	dy := float32(-7)
	if openedBottom {
		dy = 4
	}
	panel.Left(dx).Top(dy).DrawOver(func(pt *ui.Painter, _ ui.Rect) {
		curAt, curSelf := panel.AttachedAnchors()
		if moreSubmenuOpenedLeft(curAt, curSelf) != openedLeft || moreSubmenuOpenedBottom(curAt) != openedBottom {
			pt.After(0)
		}
	})
}

// moreMenu renders the top-right "⋯" document quick-control popover:
// a 4-tile view switcher, inline page width & zoom controls (keep-open for
// live preview), and compact grouped document & application actions.
func (a *App) moreMenu(c *ui.Context) {
	t := c.Theme()
	m := ui.MenuBase(c.Key("more"), &a.moreMenuOpen)

	trig := m.Trigger
	trig.Size(30, 30).Radius(8).Center().Cursor(ui.CursorPointer).
		Label(i18n.T("更多")).Tooltip(i18n.T("更多"))
	iconCol := t.Text.Alpha(0.72)
	switch {
	case m.Open():
		trig.Background(glass(t))
		iconCol = t.Text
	case trig.Hovered():
		trig.Background(hoverFill(t))
	}
	trig.Children(func() {
		ui.Icon(c, iconEllipsis).FontSize(16).TextColor(iconCol)
	})

	if !m.Open() {
		return
	}

	pal := moreMenuColors(t, a.look, a.pageStyle(t.Dark))
	d := a.doc
	noDoc := d == nil || d.loadErr != nil
	wb := d != nil && d.isWhiteboard()
	isPDF := d != nil && d.isPDF()
	isBook := d != nil && d.isBook()
	isMDZ := d != nil && d.isMDZ()
	isDB := d != nil && d.isDatabase()
	sp := a.state.ActiveSpace()
	if !noDoc && d.space != nil {
		sp = d.space
	}

	canOutline := !noDoc && !d.source && !wb && !isDB && !(isMDZ && !d.mdz.hasActivePage())
	canSource := !noDoc && !wb && !isPDF && !isBook && !isMDZ && !isDB
	canMindMap := !noDoc && !wb && !isPDF && !isBook && !isMDZ && !isDB && !d.source
	canWidth := a.canAdjustPageWidth(d)
	canZoom := a.canZoomPage(d)

	divider := func() {
		ui.Box(c).Height(1).Margin(1.5, 4).Background(pal.sep).Shrink(0)
	}

	var (
		curPill  *editor.GlassMenuPanel
		curHover *editor.GlassMenuHover
		curLevel int
		nextID   int
		subState *moreMenuSubState
	)
	curSubOpen := -1
	curSubHi := false

	allocID := func() int {
		id := nextID
		nextID++
		return id
	}

	submenuWidth := func(width float32, labels ...string) float32 {
		return moreSubmenuWidth(c, width, labels...)
	}

	actionRow := func(item ui.Element, icon *ui.SVG, label, shortcut string, disabled, submenu bool) (ui.Element, int) {
		item.Height(moreRowHeight).Padding(0, 9).Radius(moreRowRadius).
			AlignItems(ui.Center).Gap(9).Label(label).Disabled(disabled).Shrink(0)
		if !disabled {
			item.Cursor(ui.CursorPointer)
		}
		rowID := allocID()
		holdSub := submenu && subState != nil && curLevel == 0 && subState.openRow == rowID
		fg, ic, mut := pal.text, pal.icon, pal.muted
		switch {
		case disabled:
			fg, ic, mut = pal.disabled, pal.disabled, pal.disabled
		case curHover.ItemActive(item, rowID, disabled, holdSub):
			dimmed := holdSub && subState.subHi
			pillCol := pal.accent
			if dimmed {
				pillCol = t.SurfaceHover
			}
			if curPill != nil {
				curPill.TrackHighlight(item, rowID, pillCol, moreRowRadius)
			} else {
				item.Background(pillCol)
			}
			if !dimmed {
				fg, ic, mut = pal.onAccent, pal.onAccent, pal.onAccentMuted
			}
		}
		item.Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(14.5).TextColor(ic).Shrink(0)
			}
			// The tooltip tells a label longer than its menu whole, where the
			// single line cuts it to an ellipsis.
			ui.Text(c, label).FontSize(13).TextColor(fg).Grow(1).MinWidth(0).SingleLine().Tooltip(label)
			if shortcut != "" {
				ui.Text(c, shortcut).FontSize(11).TextColor(mut).NoWrap().Shrink(0).MarginStart(10)
			}
			if submenu {
				ui.Icon(c, iconChevronRight).FontSize(13).TextColor(mut).Shrink(0)
			}
		})
		return item, rowID
	}

	m.Popup(func(panel ui.Element) {
		mainPill := editor.NewGlassMenuPanel(panel, morePanelRadius)
		curPill = mainPill
		curHover = editor.LocalGlassMenuHover(panel)
		curLevel = 0
		nextID = 0
		subState = ui.Local(panel, moreMenuSubKey{}, func() moreMenuSubState { return moreMenuSubState{openRow: -1} })
		styleMorePanel(panel, moreMenuWidth, pal, func(pt *ui.Painter, r ui.Rect) {
			mainPill.Paint(pt, r, pal.accent)
		})
		panel.Attach(ui.AnchorBottomEnd, ui.AnchorTopEnd).AttachEdgeMargin(12).Margin(6, 0, 0, 0)

		// 1. Quick view toggle tiles (single compact 4-column row).
		m.Group(func(row ui.Element) {
			row.Label(i18n.T("视图切换")).Gap(5).Padding(0.5, 0).AlignItems(ui.Stretch)
			quickTile := func(icon *ui.SVG, shortLabel, label, tip string, active, disabled bool, run func()) {
				tileID := allocID()
				tile := m.CheckItem(active).Basis(0).Grow(1).MinWidth(0).Height(46).Radius(9.5).
					Label(label).Tooltip(tip).Disabled(disabled)
				if !disabled {
					tile.Cursor(ui.CursorPointer)
				}
				icCol, txtCol := pal.icon, pal.text.Alpha(0.84)
				switch {
				case disabled:
					tile.Background(pal.tileBg).Border(1, pal.tileBorder).Opacity(0.42)
					icCol, txtCol = pal.disabled, pal.disabled
				case curHover.ItemActive(tile, tileID, disabled, false):
					if active {
						tile.Background(pal.tileActiveBg).Border(1, pal.accent)
						icCol, txtCol = pal.tileActiveInk, pal.tileActiveInk
					} else {
						tile.Background(pal.tileHover).Border(1, pal.accent.Alpha(0.36))
						icCol, txtCol = pal.text, pal.text
					}
				case active:
					tile.Background(pal.tileActiveBg).Border(1, pal.tileActiveRim)
					icCol, txtCol = pal.tileActiveInk, pal.tileActiveInk
				default:
					tile.Background(pal.tileBg).Border(1, pal.tileBorder)
				}
				tile.Children(func() {
					if active && !disabled {
						ui.Box(c).Absolute().Top(5).Right(5).Size(4.5, 4.5).Radius(2.5).Background(pal.tileDot).PassThrough()
					}
					ui.Column(c).Fill().Center().Gap(3).Children(func() {
						ui.Icon(c, icon).FontSize(15).TextColor(icCol)
						lbl := ui.Text(c, shortLabel).FontSize(11).TextColor(txtCol).SingleLine()
						if active && !disabled {
							lbl.FontWeight(600)
						} else {
							lbl.FontWeight(500)
						}
					})
				})
				if tile.Clicked() {
					run()
				}
			}

			quickTile(iconMaximize2, i18n.T("专注"), i18n.T("专注模式"), a.withKey(i18n.T("专注模式"), "focus"), a.focus, false, a.toggleFocus)
			quickTile(iconAlignJustify, i18n.T("目录"), i18n.T("目录"), a.withKey(i18n.T("目录"), "outline"), a.outlineOpen(), !canOutline, a.toggleOutline)

			sourceMode := i18n.T("Markdown 源码模式")
			sourceShort := i18n.T("源码")
			sourceOn := d != nil && d.source
			if sourceOn {
				sourceMode = i18n.T("返回富文本编辑")
				sourceShort = i18n.T("富文本")
			}
			quickTile(iconCode, sourceShort, sourceMode, a.withKey(sourceMode, "source"), sourceOn, !canSource, a.toggleSource)
			quickTile(iconMindMap, i18n.T("导图"), i18n.T("思维导图"), a.withKey(i18n.T("思维导图"), "mindmap"), !noDoc && d.mindMap != nil, !canMindMap, func() {
				a.toggleDocumentMap(d)
			})
		})

		divider()

		// 2. Inline Page Width segmented control (KeepOpen for live preview).
		ui.Column(c.Key("more-page-width")).Gap(4).Padding(0.5, 0, 1, 0).Children(func() {
			ui.Row(c).Padding(0, 4).Gap(6).AlignItems(ui.Center).Children(func() {
				lblCol := pal.sectionInk
				if !canWidth {
					lblCol = pal.disabled
				}
				ui.Icon(c, iconUnfoldHorizontal).FontSize(12).TextColor(lblCol)
				ui.Text(c, i18n.T("页面宽度")).FontSize(11.5).FontWeight(500).TextColor(lblCol).Grow(1)
				if key := a.firstKey("full-width"); key != "" && canWidth {
					ui.Text(c, key).FontSize(10.5).TextColor(pal.muted.Alpha(0.78)).NoWrap()
				}
			})
			m.Group(func(row ui.Element) {
				row.Label(i18n.T("页面宽度")).Height(28).Padding(2.5).Gap(2).Radius(8.5).
					Background(pal.trackBg).Border(1, pal.trackBorder).AlignItems(ui.Stretch)
				if !canWidth {
					row.Opacity(0.45)
				}
				for _, opt := range pageWidthChoices {
					val := opt.value
					lbl := i18n.T(opt.label)
					selected := a.prefs.Page == val
					segID := allocID()
					seg := m.RadioItem(selected).KeepOpen().Disabled(!canWidth).
						Basis(0).Grow(1).MinWidth(0).Radius(6.5).Center().Label(lbl)
					if canWidth {
						seg.Cursor(ui.CursorPointer)
					}
					if val == "full" {
						seg.Tooltip(a.withKey(i18n.T("全宽"), "full-width"))
					}
					segActive := curHover.ItemActive(seg, segID, !canWidth, false)
					txtCol := pal.muted
					switch {
					case !canWidth:
						if selected {
							seg.Background(pal.segActiveBg)
							txtCol = pal.disabled
						} else {
							txtCol = pal.disabled
						}
					case selected:
						seg.Background(pal.segActiveBg).Border(1, pal.segActiveRim).Shadow(0, 1, 3, 0, pal.segActiveShadow)
						if segActive {
							seg.Border(1, pal.accent.Alpha(0.65))
						}
						txtCol = pal.segActiveInk
					case segActive:
						seg.Background(pal.segHoverBg)
						txtCol = pal.text
					}
					seg.Children(func() {
						txt := ui.Text(c, lbl).FontSize(12).TextColor(txtCol).SingleLine()
						if selected {
							txt.FontWeight(600)
						} else {
							txt.FontWeight(500)
						}
					})
					if seg.Clicked() {
						a.setPageWidth(val)
					}
				}
			})
		})

		// 3. Inline Page Zoom stepper control (KeepOpen for repeated taps).
		z := a.pageZoom()
		pct := pageZoomPercent(z)
		m.Group(func(row ui.Element) {
			row.Label(i18n.T("页面缩放")).Height(30).Padding(0, 2, 0, 4).Gap(8).AlignItems(ui.Center)
			lblCol, icCol := pal.text, pal.icon
			if !canZoom {
				lblCol, icCol = pal.disabled, pal.disabled
			}
			ui.Icon(c, iconZoomIn).FontSize(14).TextColor(icCol).Shrink(0)
			ui.Text(c, i18n.T("页面缩放")).FontSize(12.5).FontWeight(500).TextColor(lblCol).Grow(1).SingleLine()

			capsule := ui.Row(c.Key("more-zoom-capsule")).Height(28).Padding(2).Gap(1).Radius(7.5).
				Background(pal.trackBg).Border(1, pal.trackBorder).AlignItems(ui.Center).Shrink(0)
			if !canZoom {
				capsule.Opacity(0.45)
			}
			capsule.Children(func() {
				stepBtn := func(icon *ui.SVG, label, tip string, disabled bool, run func()) {
					btnID := allocID()
					btn := m.Item().KeepOpen().Disabled(disabled).Size(25, 22).Radius(5.5).Center().
						Label(label).Tooltip(tip)
					ic := pal.icon
					switch {
					case disabled:
						ic = pal.disabled
					case curHover.ItemActive(btn, btnID, disabled, false):
						btn.Background(pal.stepperBtnHover)
						ic = pal.text
						btn.Cursor(ui.CursorPointer)
					default:
						btn.Cursor(ui.CursorPointer)
					}
					btn.Children(func() {
						ui.Icon(c, icon).FontSize(12.5).TextColor(ic)
					})
					if btn.Clicked() {
						run()
					}
				}

				stepBtn(iconMinus, i18n.T("缩小页面"), a.withKey(i18n.T("缩小页面"), "zoom-out"), !canZoom || z <= prefs.MinPageZoom, func() {
					a.stepPageZoom(-1)
				})

				modified := z != prefs.DefaultPageZoom
				resetDisabled := !canZoom || !modified
				resetID := allocID()
				reset := m.Item().KeepOpen().Disabled(resetDisabled).MinWidth(50).Height(22).PaddingX(6).Radius(5.5).Center().
					Label(i18n.T("重置为 100%")).Tooltip(a.withKey(i18n.T("重置为 100%"), "zoom-reset"))
				pctCol := pal.text.Alpha(0.84)
				switch {
				case !canZoom:
					pctCol = pal.disabled
				case modified && curHover.ItemActive(reset, resetID, resetDisabled, false):
					reset.Background(pal.accent).Cursor(ui.CursorPointer)
					pctCol = pal.onAccent
				case modified:
					reset.Background(pal.badgeBg).Cursor(ui.CursorPointer)
					pctCol = pal.badgeInk
				}
				reset.Children(func() {
					ui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(12).FontWeight(600).TextColor(pctCol).NoWrap()
				})
				if reset.Clicked() {
					a.resetPageZoom()
				}

				stepBtn(iconPlus, i18n.T("放大页面"), a.withKey(i18n.T("放大页面"), "zoom-in"), !canZoom || z >= prefs.MaxPageZoom, func() {
					a.stepPageZoom(1)
				})
			})
		})

		divider()

		// 4. Document & workspace actions.
		if splitRow, _ := actionRow(m.Item(), iconColumns2, i18n.T("添加分屏"), a.firstKey("split-add"), d == nil, false); splitRow.Clicked() {
			a.addSplitPane()
		}
		if histRow, _ := actionRow(m.Item(), iconHistory, i18n.T("版本历史…"), a.firstKey("history"), noDoc || isPDF || isBook || isMDZ, false); histRow.Clicked() {
			a.openVersions()
		}

		withSubmenuPanel := func(parentRowID int, subPanel ui.Element, width float32, build func()) {
			curSubOpen = parentRowID
			savedPill, savedHover, savedLevel, savedNext := curPill, curHover, curLevel, nextID
			subPill := editor.NewGlassMenuPanel(subPanel, morePanelRadius)
			curPill = subPill
			curHover = editor.LocalGlassMenuHover(subPanel)
			curLevel = 1
			nextID = 0
			defer func() {
				curPill, curHover, curLevel, nextID = savedPill, savedHover, savedLevel, savedNext
			}()
			styleMorePanel(subPanel, width, pal, func(pt *ui.Painter, r ui.Rect) {
				subPill.Paint(pt, r, pal.accent)
			})
			applyMoreSubmenuGap(subPanel)
			build()
			curSubHi = subPill.HasHighlight()
		}

		exportTrigger, exportRowID := actionRow(m.SubmenuItem(), iconUpload, i18n.T("导出"), "", noDoc || isPDF || isBook || isMDZ, true)
		exportLabels := []string{
			i18n.T("导出 PNG 图片"),
			i18n.T("复制为 PNG 图片"),
			i18n.T("导出 SVG 文件"),
			i18n.T("导出 PDF"),
			i18n.T("导出 CSV 文件"),
			i18n.T("导出 Word (.docx)"),
			i18n.T("导出长图片…"),
			i18n.T("复制为长图片"),
			i18n.T("导出 HTML 网页"),
			i18n.T("导出 Markdown 文件"),
			i18n.T("导出 MDZip (.mdz)"),
		}
		m.Submenu(exportTrigger, func(subPanel ui.Element) {
			withSubmenuPanel(exportRowID, subPanel, submenuWidth(moreSubMenuWidth, exportLabels...), func() {
				switch {
				case wb:
					if r, _ := actionRow(m.Item(), iconImage, i18n.T("导出 PNG 图片"), "", noDoc, false); r.Clicked() {
						a.exportWhiteboardPNG(d)
					}
					if r, _ := actionRow(m.Item(), iconCopy, i18n.T("复制为 PNG 图片"), "", noDoc, false); r.Clicked() {
						a.copyWhiteboardPNG(d)
					}
					divider()
					if r, _ := actionRow(m.Item(), iconWhiteboard, i18n.T("导出 SVG 文件"), "", noDoc, false); r.Clicked() {
						a.exportWhiteboardSVG(d)
					}
					if r, _ := actionRow(m.Item(), iconFilePDF, i18n.T("导出 PDF"), a.firstKey("export-pdf"), noDoc, false); r.Clicked() {
						a.exportPDF()
					}
				case isDB:
					if r, _ := actionRow(m.Item(), iconDatabase, i18n.T("导出 CSV 文件"), "", noDoc, false); r.Clicked() {
						_, _ = a.exportDatabaseCSV(d)
					}
				default:
					mdDisabled := noDoc || isPDF || isBook || isMDZ || isDB
					if r, _ := actionRow(m.Item(), iconFilePDF, i18n.T("导出 PDF"), a.firstKey("export-pdf"), mdDisabled, false); r.Clicked() {
						a.exportPDF()
					}
					if r, _ := actionRow(m.Item(), iconFileType, i18n.T("导出 Word (.docx)"), "", mdDisabled, false); r.Clicked() {
						a.exportDOCX()
					}
					divider()
					if r, _ := actionRow(m.Item(), iconImage, i18n.T("导出长图片…"), "", mdDisabled, false); r.Clicked() {
						a.openLongImageExport()
					}
					if r, _ := actionRow(m.Item(), iconCopy, i18n.T("复制为长图片"), "", mdDisabled, false); r.Clicked() {
						a.copyLongImage()
					}
					divider()
					if r, _ := actionRow(m.Item(), iconFileCode, i18n.T("导出 HTML 网页"), "", mdDisabled, false); r.Clicked() {
						a.exportHTML()
					}
					if r, _ := actionRow(m.Item(), iconFile, i18n.T("导出 Markdown 文件"), "", mdDisabled, false); r.Clicked() {
						a.exportMarkdown()
					}
					if r, _ := actionRow(m.Item(), iconFileArchive, i18n.T("导出 MDZip (.mdz)"), "", mdDisabled, false); r.Clicked() {
						a.exportMDZ()
					}
				}
			})
		})

		importTrigger, importRowID := actionRow(m.SubmenuItem(), iconDownload, i18n.T("导入数据"), "", sp == nil || sp.IsExternal(), true)
		importLabels := []string{
			i18n.T("导入文件夹…"),
			i18n.T("从 CSV 导入数据库…"),
			i18n.T("从 Notion 导出导入 (ZIP)…"),
			i18n.T("从 Notion 导出导入 (文件夹)…"),
		}
		m.Submenu(importTrigger, func(subPanel ui.Element) {
			withSubmenuPanel(importRowID, subPanel, submenuWidth(moreSubMenuWidth+24, importLabels...), func() {
				if r, _ := actionRow(m.Item(), iconFolder, i18n.T("导入文件夹…"), "", false, false); r.Clicked() {
					a.pickAndImportFolder()
				}
				divider()
				if r, _ := actionRow(m.Item(), iconDatabase, i18n.T("从 CSV 导入数据库…"), "", false, false); r.Clicked() {
					a.pickAndImportCSV(nil)
				}
				if isDB {
					if r, _ := actionRow(m.Item(), iconDatabase, i18n.T("向当前数据库导入 CSV…"), "", false, false); r.Clicked() {
						a.pickAndImportCSV(d)
					}
				}
				divider()
				if r, _ := actionRow(m.Item(), iconFileArchive, i18n.T("从 Notion 导出导入 (ZIP)…"), "", false, false); r.Clicked() {
					a.pickAndImportNotionZIP()
				}
				if r, _ := actionRow(m.Item(), iconFolder, i18n.T("从 Notion 导出导入 (文件夹)…"), "", false, false); r.Clicked() {
					a.pickAndImportNotionFolder()
				}
			})
		})

		if printRow, _ := actionRow(m.Item(), iconPrinter, i18n.T("打印…"), "", noDoc || isBook || isMDZ || isDB, false); printRow.Clicked() {
			a.printDoc()
		}
		if revealRow, _ := actionRow(m.Item(), iconFolderOpen, i18n.RevealDocumentInFileManager(), "", noDoc, false); revealRow.Clicked() {
			a.revealIn(d.space, d.rel)
		}

		divider()

		// 5. App-wide destinations.
		if libRow, _ := actionRow(m.Item(), iconSpaces, i18n.T("资料库"), a.firstKey("library"), false, false); libRow.Clicked() {
			a.toggleLibrary()
		}
		if setRow, _ := actionRow(m.Item(), iconSettings, i18n.T("设置…"), a.firstKey("settings"), false, false); setRow.Clicked() {
			a.openSettings(tabGeneral)
		}
	})
	if subState != nil && (subState.openRow != curSubOpen || subState.subHi != curSubHi) {
		subState.openRow = curSubOpen
		subState.subHi = curSubHi
		c.AnimationFrame()
	}
}
