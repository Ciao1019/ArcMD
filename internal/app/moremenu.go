package app

import (
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	moreMenuWidth    float32 = 272
	moreSubMenuWidth float32 = 216
	morePanelRadius          = editor.GlassMenuRadius
	moreRowRadius            = editor.GlassMenuRowRadius
	moreRowHeight            = editor.GlassMenuRowHeight
	// Parent padding (6) + border (1) + visible gap (4) = 11 DIP, as the
	// editor's submenus.
	moreSubMenuOffset float32 = 11
)

func moreSubmenuOpenedLeft(at, self s.Anchor) bool {
	return at == s.AnchorTopStart || at == s.AnchorBottomStart || at == s.AnchorTopLeft || at == s.AnchorBottomLeft ||
		self == s.AnchorTopEnd || self == s.AnchorBottomEnd || self == s.AnchorTopRight || self == s.AnchorBottomRight
}

func moreSubmenuOpenedBottom(at s.Anchor) bool {
	return at == s.AnchorBottomEnd || at == s.AnchorBottomStart || at == s.AnchorBottomLeft || at == s.AnchorBottomRight
}

// styleMorePanel gives the "⋯" menu and its submenus the surface of every
// glass menu. A width > 0 fixes the panel to it; a width <= 0 leaves the
// panel to size itself to its content, which MyGo computes for an AttachTo
// overlay that has no fixed Width, and only floors it at moreSubMenuWidth.
func styleMorePanel(panel ui.Element, width float32, t *ui.Theme, pg editor.Page, drawExtra func(*ui.Painter, ui.Rect)) {
	if width > 0 {
		panel.Style(s.Width(width))
	} else {
		panel.Style(s.MinWidth(moreSubMenuWidth))
	}
	editor.StyleGlassMenuPanel(panel, t, pg, drawExtra)
}

type moreMenuSubKey struct{}

type moreMenuSubState struct {
	openRow int
	subHi   bool
}

// moreMenu renders the top-right "⋯" document quick-control popover:
// a 4-tile view switcher, inline page width & zoom controls (keep-open for
// live preview), and compact grouped document & application actions.
func (a *App) moreMenu() {
	c := ui.Current()
	t := c.Theme()

	open := ui.NewSignal(a.moreMenuOpen)
	ui.Watch(open.Get, func(v, _ bool) { a.moreMenuOpen = v; a.modelChanged() })
	m := ui.MenuBase(open)
	m.Trigger.Key("more")

	trig := m.Trigger
	trig.Style(s.Width(30), s.Height(30)).Style(s.Radius(8)).Style(s.Align(s.Center), s.Justify(s.Center)).Style(s.Cursor(s.CursorPointer)).
		Label(i18n.T("更多")).Tooltip(i18n.T("更多"))
	iconCol := s.Palette.Text.Alpha(0.72)
	switch {
	case open.Get():
		trig.Style(s.Background(glass(t)))
		iconCol = s.Palette.Text
	default:
		trig.Style(s.Hover(s.Background(hoverFill(t))))
	}
	trig.Children(func() {

		ui.Icon(iconEllipsis).Style(s.FontSize(16), s.TextColor(iconCol))
	})

	m.Popup(func(panel ui.Element) {
		pg := a.pageStyle(t.Dark)
		pal := moreMenuColors(t, pg)
		d := a.doc
		if a.updates.whatsNewOpen {
			d = nil
		}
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
		if a.updates.whatsNewOpen {
			canOutline = true
			canWidth = true
			canZoom = true
		}

		divider := func() {

			ui.Box().Style(s.Height(1), s.Margin(3, 6), s.Background(pal.Separator), s.NoShrink(true))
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

		actionRow := func(item ui.Element, icon *ui.SVG, label, shortcut string, disabled, submenu bool) (ui.Element, int) {
			item.Style(s.Height(moreRowHeight)).Style(s.Padding(0, 10)).Style(s.Radius(moreRowRadius)).
				Style(s.Align(s.Center)).Style(s.Gap(9)).Label(label).Disabled(disabled).Style(s.NoShrink(true))
			if !disabled {
				item.Style(s.Cursor(s.CursorPointer))
			}
			rowID := allocID()
			fg, ic, mut := pal.Text, pal.Icon, pal.Muted
			if disabled {
				fg, ic, mut = pal.Disabled, pal.Disabled, pal.Disabled
			}
			if !disabled {
				curPill.Bind(item, pal.Accent, moreRowRadius)
			}
			item.Children(func() {
				if icon != nil {

					ui.Icon(icon).Style(s.FontSize(14.5), s.TextColor(ic), s.When(item.Focused, s.TextColor(pal.OnAccent)), s.NoShrink(true))
				}

				ui.Text(label).Style(s.FontSize(13), s.TextColor(fg), s.When(item.Focused, s.TextColor(pal.OnAccent)), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
				if shortcut != "" {

					ui.Text(shortcut).Style(s.FontSize(11), s.TextColor(mut), s.When(item.Focused, s.TextColor(pal.OnAccentMuted)), s.NoWrap(true), s.NoShrink(true), s.MarginStart(10))
				}
				if submenu {

					ui.Icon(iconChevronRight).Style(s.FontSize(13), s.TextColor(mut), s.When(item.Focused, s.TextColor(pal.OnAccentMuted)), s.NoShrink(true))
				}
			})
			return item, rowID
		}

		mainPill := editor.NewGlassMenuPanel(panel, morePanelRadius)
		curPill = mainPill
		curHover = editor.LocalGlassMenuHover(panel)
		curLevel = 0
		nextID = 0

		subState = &moreMenuSubState{openRow: -1}
		styleMorePanel(panel, moreMenuWidth, t, pg, func(pt *ui.Painter, r ui.Rect) {
			mainPill.Paint(pt, r, pal.Accent)
		})

		// 1. Quick view toggle tiles (single compact 4-column row).
		m.Group(func(row ui.Element) {
			row.Label(i18n.T("视图切换")).Style(s.Gap(5)).Style(s.Padding(0.5, 0)).Style(s.Align(s.Stretch))
			quickTile := func(icon *ui.SVG, shortLabel, label, tip string, active, disabled bool, run func()) {
				tileID := allocID()

				tile := m.CheckItem(ui.NewSignal(active)).Style(s.Basis(0), s.Grow(1)).Style(s.MinWidth(0)).Style(s.Height(46)).Style(s.Radius(9.5)).
					Label(label).Tooltip(tip).Disabled(disabled)
				if !disabled {
					tile.Style(s.Cursor(s.CursorPointer))
				}
				icCol, txtCol := pal.Icon, pal.Text.Alpha(0.84)
				switch {
				case disabled:
					tile.Style(s.Background(pal.tileBg)).Style(s.BorderWidth(1), s.BorderColor(pal.tileBorder)).Style(ui.LiveOpacity(0.42))
					icCol, txtCol = pal.Disabled, pal.Disabled
				case curHover.ItemActive(tile, tileID, disabled, false):
					if active {
						tile.Style(s.Background(pal.tileActiveBg)).Style(s.BorderWidth(1), s.BorderColor(pal.Accent))
						icCol, txtCol = pal.tileActiveInk, pal.tileActiveInk
					} else {
						tile.Style(s.Background(pal.tileHover)).Style(s.BorderWidth(1), s.BorderColor(pal.Accent.Alpha(0.36)))
						icCol, txtCol = pal.Text, pal.Text
					}
				case active:
					tile.Style(s.Background(pal.tileActiveBg)).Style(s.BorderWidth(1), s.BorderColor(pal.tileActiveRim))
					icCol, txtCol = pal.tileActiveInk, pal.tileActiveInk
				default:
					tile.Style(s.Background(pal.tileBg)).Style(s.BorderWidth(1), s.BorderColor(pal.tileBorder))
				}
				tile.Children(func() {
					if active && !disabled {

						ui.Box().Style(s.Position(s.Absolute), s.Top(5), s.Right(5), s.Radius(2.5), s.Background(pal.tileDot)).Style(s.Width(4.5), s.Height(4.5)).PassThrough(true)
					}
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(3)).Children(func() {

						ui.Icon(icon).Style(s.FontSize(15), s.TextColor(icCol))

						lbl := ui.Text(shortLabel).Style(s.FontSize(11), s.TextColor(txtCol), s.SingleLine(true))
						if active && !disabled {

							lbl.Style(s.FontWeight(s.Weight(600)))
						} else {

							lbl.Style(s.FontWeight(s.Weight(500)))
						}
					})
				})
				tile.OnClick(func() {
					run()
				})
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
		ui.Column().Key("more-page-width").Style(s.Gap(4), s.Padding(0.5, 0, 1, 0)).Children(func() {
			ui.Row().Style(s.Padding(0, 4), s.Gap(6), s.Align(s.Center)).Children(func() {
				lblCol := pal.sectionInk
				if !canWidth {
					lblCol = pal.Disabled
				}

				ui.Icon(iconUnfoldHorizontal).Style(s.FontSize(12), s.TextColor(lblCol))

				ui.Text(i18n.T("页面宽度")).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(lblCol), s.Grow(1))

				if key := a.firstKey("full-width"); key != "" && canWidth {

					ui.Text(key).Style(s.FontSize(10.5), s.TextColor(pal.Muted.Alpha(0.78)), s.NoWrap(true))
				}
			})
			m.Group(func(row ui.Element) {
				row.Label(i18n.T("页面宽度")).Style(s.Height(28)).Style(s.Padding(2.5)).Style(s.Gap(2)).Style(s.Radius(8.5)).
					Style(s.Background(pal.trackBg)).Style(s.BorderWidth(1), s.BorderColor(pal.trackBorder)).Style(s.Align(s.Stretch))
				if !canWidth {
					row.Style(ui.LiveOpacity(0.45))
				}

				pageWidth := ui.NewSignal(a.prefs.Page)
				for _, opt := range pageWidthChoices {
					val := opt.value
					lbl := i18n.T(opt.label)
					selected := a.prefs.Page == val
					segID := allocID()

					seg := m.RadioItem(pageWidth, val).KeepOpen().Disabled(!canWidth).
						Style(s.Basis(0), s.Grow(1)).Style(s.MinWidth(0)).Style(s.Radius(6.5)).Style(s.Align(s.Center), s.Justify(s.Center)).Label(lbl)
					if canWidth {
						seg.Style(s.Cursor(s.CursorPointer))
					}
					if val == "full" {
						seg.Tooltip(a.withKey(i18n.T("全宽"), "full-width"))
					}
					segActive := curHover.ItemActive(seg, segID, !canWidth, false)
					txtCol := pal.Muted
					switch {
					case !canWidth:
						if selected {
							seg.Style(s.Background(pal.segActiveBg))
							txtCol = pal.Disabled
						} else {
							txtCol = pal.Disabled
						}
					case selected:
						seg.Style(s.Background(pal.segActiveBg)).Style(s.BorderWidth(1), s.BorderColor(pal.segActiveRim)).Style(s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: pal.segActiveShadow}))
						if segActive {
							seg.Style(s.BorderWidth(1), s.BorderColor(pal.Accent.Alpha(0.65)))
						}
						txtCol = pal.segActiveInk
					case segActive:
						seg.Style(s.Background(pal.segHoverBg))
						txtCol = pal.Text
					}
					seg.Children(func() {

						txt := ui.Text(lbl).Style(s.FontSize(12), s.TextColor(txtCol), s.SingleLine(true))
						if selected {

							txt.Style(s.FontWeight(s.Weight(600)))
						} else {

							txt.Style(s.FontWeight(s.Weight(500)))
						}
					})
					seg.OnClick(func() {
						a.setPageWidth(val)
					})
				}
			})
		})

		// 3. Inline Page Zoom stepper control (KeepOpen for repeated taps).
		z := a.pageZoom()
		pct := pageZoomPercent(z)
		m.Group(func(row ui.Element) {
			row.Label(i18n.T("页面缩放")).Style(s.Height(30)).Style(s.Padding(0, 2, 0, 4)).Style(s.Gap(8)).Style(s.Align(s.Center))
			lblCol, icCol := pal.Text, pal.Icon
			if !canZoom {
				lblCol, icCol = pal.Disabled, pal.Disabled
			}

			ui.Icon(iconZoomIn).Style(s.FontSize(14), s.TextColor(icCol), s.NoShrink(true))

			ui.Text(i18n.T("页面缩放")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(lblCol), s.Grow(1), s.SingleLine(true))

			capsule := ui.Row().Key("more-zoom-capsule").Style(s.Height(28), s.Padding(2), s.Gap(1), s.Radius(7.5), s.Background(pal.trackBg), s.BorderWidth(1), s.BorderColor(pal.trackBorder), s.Align(s.Center), s.NoShrink(true))
			if !canZoom {

				capsule.Style(ui.LiveOpacity(0.45))
			}
			capsule.Children(func() {
				stepBtn := func(icon *ui.SVG, label, tip string, disabled bool, run func()) {
					btnID := allocID()

					btn := m.Item().KeepOpen().Disabled(disabled).Style(s.Width(25), s.Height(22)).Style(s.Radius(5.5)).Style(s.Align(s.Center), s.Justify(s.Center)).
						Label(label).Tooltip(tip)
					ic := pal.Icon
					switch {
					case disabled:
						ic = pal.Disabled
					case curHover.ItemActive(btn, btnID, disabled, false):
						btn.Style(s.Background(pal.stepperBtnHover))
						ic = pal.Text
						btn.Style(s.Cursor(s.CursorPointer))
					default:
						btn.Style(s.Cursor(s.CursorPointer))
					}
					btn.Children(func() {

						ui.Icon(icon).Style(s.FontSize(12.5), s.TextColor(ic))
					})
					btn.OnClick(func() {
						run()
					})
				}

				stepBtn(iconMinus, i18n.T("缩小页面"), a.withKey(i18n.T("缩小页面"), "zoom-out"), !canZoom || z <= prefs.MinPageZoom, func() {
					a.stepPageZoom(-1)
				})

				modified := z != prefs.DefaultPageZoom
				resetDisabled := !canZoom || !modified
				resetID := allocID()

				reset := m.Item().KeepOpen().Disabled(resetDisabled).Style(s.MinWidth(50)).Style(s.Height(22)).Style(s.PaddingX(6)).Style(s.Radius(5.5)).Style(s.Align(s.Center), s.Justify(s.Center)).
					Label(i18n.T("重置为 100%")).Tooltip(a.withKey(i18n.T("重置为 100%"), "zoom-reset"))
				pctCol := pal.Text.Alpha(0.84)
				switch {
				case !canZoom:
					pctCol = pal.Disabled
				case modified && curHover.ItemActive(reset, resetID, resetDisabled, false):
					reset.Style(s.Background(pal.Accent)).Style(s.Cursor(s.CursorPointer))
					pctCol = pal.OnAccent
				case modified:
					reset.Style(s.Background(pal.badgeBg)).Style(s.Cursor(s.CursorPointer))
					pctCol = pal.badgeInk
				}
				reset.Children(func() {

					ui.Textf("%d%%", pct).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pctCol), s.NoWrap(true))
				})
				reset.OnClick(func() {
					a.resetPageZoom()
				})

				stepBtn(iconPlus, i18n.T("放大页面"), a.withKey(i18n.T("放大页面"), "zoom-in"), !canZoom || z >= prefs.MaxPageZoom, func() {
					a.stepPageZoom(1)
				})
			})
		})

		divider()

		// 4. Document & workspace actions.
		{
			splitRow, _ := actionRow(m.Item(), iconColumns2, i18n.T("添加分屏"), a.firstKey("split-add"), d == nil, false)
			splitRow.OnClick(func() {
				a.addSplitPane()
			})
		}
		{
			histRow, _ := actionRow(m.Item(), iconHistory, i18n.T("版本历史…"), a.firstKey("history"), noDoc || isPDF || isBook || isMDZ, false)
			histRow.OnClick(func() {
				a.openVersions()
			})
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
			styleMorePanel(subPanel, width, t, pg, func(pt *ui.Painter, r ui.Rect) {
				subPill.Paint(pt, r, pal.Accent)
			})

			build()
			curSubHi = subPill.HasHighlight()
		}

		exportMenu := m.Submenu()
		_, exportRowID := actionRow(exportMenu.Trigger, iconUpload, i18n.T("导出"), "", noDoc || isPDF || isBook || isMDZ, true)
		exportMenu.Popup(func(subPanel ui.Element) {
			withSubmenuPanel(exportRowID, subPanel, 0, func() {
				switch {
				case wb:
					{
						r, _ := actionRow(exportMenu.Item(), iconImage, i18n.T("导出 PNG 图片"), "", noDoc, false)
						r.OnClick(func() {
							a.exportWhiteboardPNG(d)
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconCopy, i18n.T("复制为 PNG 图片"), "", noDoc, false)
						r.OnClick(func() {
							a.copyWhiteboardPNG(d)
						})
					}
					divider()
					{
						r, _ := actionRow(exportMenu.Item(), iconWhiteboard, i18n.T("导出 SVG 文件"), "", noDoc, false)
						r.OnClick(func() {
							a.exportWhiteboardSVG(d)
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconFilePDF, i18n.T("导出 PDF"), a.firstKey("export-pdf"), noDoc, false)
						r.OnClick(func() {
							a.exportPDF()
						})
					}
				case isDB:
					{
						r, _ := actionRow(exportMenu.Item(), iconDatabase, i18n.T("导出 CSV 文件"), "", noDoc, false)
						r.OnClick(func() {
							_, _ = a.exportDatabaseCSV(d)
						})
					}
				default:
					mdDisabled := noDoc || isPDF || isBook || isMDZ || isDB
					{
						r, _ := actionRow(exportMenu.Item(), iconFilePDF, i18n.T("导出 PDF"), a.firstKey("export-pdf"), mdDisabled, false)
						r.OnClick(func() {
							a.exportPDF()
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconFileType, i18n.T("导出 Word (.docx)"), "", mdDisabled, false)
						r.OnClick(func() {
							a.exportDOCX()
						})
					}
					divider()
					{
						r, _ := actionRow(exportMenu.Item(), iconImage, i18n.T("导出长图片…"), "", mdDisabled, false)
						r.OnClick(func() {
							a.openLongImageExport()
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconCopy, i18n.T("复制为长图片"), "", mdDisabled, false)
						r.OnClick(func() {
							a.copyLongImage()
						})
					}
					divider()
					{
						r, _ := actionRow(exportMenu.Item(), iconFileCode, i18n.T("导出 HTML 网页"), "", mdDisabled, false)
						r.OnClick(func() {
							a.exportHTML()
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconFile, i18n.T("导出 Markdown 文件"), "", mdDisabled, false)
						r.OnClick(func() {
							a.exportMarkdown()
						})
					}
					{
						r, _ := actionRow(exportMenu.Item(), iconFileArchive, i18n.T("导出 MDZip (.mdz)"), "", mdDisabled, false)
						r.OnClick(func() {
							a.exportMDZ()
						})
					}
				}
			})
		}, ui.Placement{Side: ui.SideRight, Offset: moreSubMenuOffset, EdgeMargin: 12})

		importMenu := m.Submenu()
		_, importRowID := actionRow(importMenu.Trigger, iconDownload, i18n.T("导入数据"), "", sp == nil || sp.IsExternal(), true)
		importMenu.Popup(func(subPanel ui.Element) {
			withSubmenuPanel(importRowID, subPanel, 0, func() {
				{
					r, _ := actionRow(importMenu.Item(), iconLink, i18n.T("从网页链接导入…"), "", false, false)
					r.OnClick(func() {
						a.openWebClipModal(a.currentDir(), "")
					})
				}
				divider()
				{
					r, _ := actionRow(importMenu.Item(), iconFolder, i18n.T("导入文件夹…"), "", false, false)
					r.OnClick(func() {
						a.pickAndImportFolder()
					})
				}
				{
					r, _ := actionRow(importMenu.Item(), iconFolderOpen, i18n.T("打开文件夹作为空间…"), "", false, false)
					r.OnClick(func() {
						a.openFolderAsSpace()
					})
				}
				divider()
				{
					r, _ := actionRow(importMenu.Item(), iconDatabase, i18n.T("从 CSV 导入数据库…"), "", false, false)
					r.OnClick(func() {
						a.pickAndImportCSV(nil)
					})
				}
				if isDB {
					{
						r, _ := actionRow(importMenu.Item(), iconDatabase, i18n.T("向当前数据库导入 CSV…"), "", false, false)
						r.OnClick(func() {
							a.pickAndImportCSV(d)
						})
					}
				}
				divider()
				{
					r, _ := actionRow(importMenu.Item(), iconFileArchive, i18n.T("从 Notion 导出导入 (ZIP)…"), "", false, false)
					r.OnClick(func() {
						a.pickAndImportNotionZIP()
					})
				}
				{
					r, _ := actionRow(importMenu.Item(), iconFolder, i18n.T("从 Notion 导出导入 (文件夹)…"), "", false, false)
					r.OnClick(func() {
						a.pickAndImportNotionFolder()
					})
				}
			})
		}, ui.Placement{Side: ui.SideRight, Offset: moreSubMenuOffset, EdgeMargin: 12})

		{
			printRow, _ := actionRow(m.Item(), iconPrinter, i18n.T("打印…"), "", noDoc || isBook || isMDZ || isDB, false)
			printRow.OnClick(func() {
				a.printDoc()
			})
		}
		{
			revealRow, _ := actionRow(m.Item(), iconFolderOpen, i18n.RevealDocumentInFileManager(), "", noDoc, false)
			revealRow.OnClick(func() {
				a.revealIn(d.space, d.rel)
			})
		}

		divider()

		// 5. App-wide destinations.
		{
			libRow, _ := actionRow(m.Item(), iconSpaces, i18n.T("资料库"), a.firstKey("library"), false, false)
			libRow.OnClick(func() {
				a.toggleLibrary()
			})
		}
		{
			setRow, _ := actionRow(m.Item(), iconSettings, i18n.T("设置…"), a.firstKey("settings"), false, false)
			setRow.OnClick(func() {
				a.openSettings(tabGeneral)
			})
		}
		if subState != nil && (subState.openRow != curSubOpen || subState.subHi != curSubHi) {
			subState.openRow = curSubOpen
			subState.subHi = curSubHi

			a.wakeModelAfter(time.Second / 60)
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6, EdgeMargin: 12})
}
