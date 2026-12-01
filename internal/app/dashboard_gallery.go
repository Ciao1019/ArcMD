package app

import (
	"fmt"
	"slices"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

// openWidgetGallery opens the dedicated Space Dashboard widget gallery modal.
func (a *App) openWidgetGallery() {
	if !dashboardWidgetsCustomizable {
		return
	}
	a.dashboard.galleryOpen = true
	a.dashboard.galleryScroll = ui.ScrollState{}
}

// dashboardWidgetGalleryView renders the dedicated modal window for browsing,
// previewing widget skeletons, and adding/removing synced dashboard widgets.
func (a *App) dashboardWidgetGalleryView(c *ui.Context) {
	if !dashboardWidgetsCustomizable || !a.dashboard.galleryOpen {
		return
	}
	sp := a.state.ActiveSpace()
	if sp == nil {
		a.dashboard.galleryOpen = false
		return
	}
	w, h := c.Size()
	dl := dashboardColors(a.paperDark, a.look)
	modalW := min(float32(740), max(320, w-48))
	modalH := min(float32(680), max(340, h-64))

	panel := ui.Modal(c.Key("dashboard-widget-gallery"), &a.dashboard.galleryOpen, func() {
		ui.Themed(c.Key("dash-gallery-theme"), documentTheme(a.paperDark)).Size(modalW, modalH).Clip().Children(func() {
			t := c.Theme()
			ui.Column(c.Key("dash-gallery-root")).Fill().Background(dl.sectionBg).Children(func() {
				// Header
				ui.Row(c.Key("dash-gallery-hdr")).Padding(16, 20, 14, 20).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(34, 34).Shrink(0).Radius(9).Center().
						Background(dl.iconBg).Border(1, dl.iconBorder).Children(func() {
						ui.Icon(c, iconDashboard).FontSize(16).TextColor(dl.accent)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, i18n.T("空间首页小组件")).FontSize(15.5).FontWeight(600).TextColor(t.Text).SingleLine()
						ui.Text(c, i18n.T("所有空间共享同一套布局，各空间独立展示各自内容")).
							FontSize(12).TextColor(t.TextMuted).SingleLine().MinWidth(0)
					})
					if dashGhostPill(c, "dash-gallery-reset", iconRefresh, i18n.T("恢复默认"), dl).Clicked() {
						a.state.ResetDashboardWidgets()
						a.saveState()
					}
					closeBtn := ui.Box(c.Key("dash-gallery-close")).Size(28, 28).Radius(7).Shrink(0).Center().
						Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(i18n.T("完成"))
					if closeBtn.Hovered() {
						closeBtn.Background(dl.rowHover)
					}
					closeBtn.Children(func() { ui.Icon(c, iconX).FontSize(14).TextColor(t.TextMuted) })
					if closeBtn.Clicked() {
						a.dashboard.galleryOpen = false
					}
				})
				ui.Box(c).Height(1).Background(dl.divider)

				// Gallery Grid Body
				cols := 2
				if modalW < 540 {
					cols = 1
				}
				widgets := a.state.Widgets()
				ui.Scroll(c.Key("dash-gallery-scroll")).Grow(1).MinHeight(0).Background(dl.canvasBg).
					TrackScroll(&a.dashboard.galleryScroll).Children(func() {
					ui.Column(c.Key("dash-gallery-grid")).Padding(16, 20).Gap(14).Children(func() {
						for start := 0; start < len(dashboardWidgetCatalog); start += cols {
							ui.Row(c.Key(fmt.Sprintf("gal-row-%d", start))).Gap(14).AlignItems(ui.Stretch).Children(func() {
								for col := 0; col < cols; col++ {
									i := start + col
									if i >= len(dashboardWidgetCatalog) {
										ui.Box(c).Grow(1).MinWidth(0)
										continue
									}
									a.dashboardGalleryCard(c, dl, dashboardWidgetCatalog[i], widgets)
								}
							})
						}
					})
				})

				// Footer
				ui.Box(c).Height(1).Background(dl.divider)
				ui.Row(c.Key("dash-gallery-ftr")).Padding(12, 20).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf(i18n.T("当前已启用 %d 个小组件"), len(widgets))).
						FontSize(12).TextColor(t.TextMuted).SingleLine()
					ui.Spacer(c)
					if sp.Dashboard {
						offBtn := ui.Box(c.Key("dash-gallery-disable")).Height(30).PaddingX(10).Radius(7).Center().
							Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(i18n.T("关闭空间首页"))
						ink := t.TextMuted
						if offBtn.Hovered() {
							offBtn.Background(t.Danger.Alpha(0.10))
							ink = t.Danger
						}
						offBtn.Children(func() { ui.Text(c, i18n.T("关闭空间首页")).FontSize(12).TextColor(ink).NoWrap() })
						if offBtn.Clicked() {
							a.dashboard.galleryOpen = false
							a.toggleSpaceDashboard(sp)
						}
					}
					if dashPrimaryPill(c, "dash-gallery-done", iconCheck, i18n.T("完成"), dl).Clicked() {
						a.dashboard.galleryOpen = false
					}
				})
			})
		})
	})
	panel.Padding(0).Radius(14).Clip()
}

func (a *App) dashboardGalleryCard(c *ui.Context, dl dashboardLook, def dashboardWidgetDef, active []space.DashboardWidget) {
	t := c.Theme()
	count := 0
	for _, w := range active {
		if w.Kind == def.kind {
			count++
		}
	}
	added := count > 0 && !def.allowMulti
	sizeText := i18n.T("半宽")
	if space.DefaultWidgetSpan(def.kind) >= 2 {
		sizeText = i18n.T("通栏")
	}

	borderColor := dl.sectionBorder
	if added {
		borderColor = dl.accent.Alpha(0.36)
	}
	card := ui.Column(c.Key("gal-card-"+def.kind)).Grow(1).MinWidth(0).Radius(12).
		Background(dl.sectionBg).Border(1, borderColor).Shadow(0, 1, 3, 0, dl.cardShadow).
		Padding(12, 12).Gap(10)
	card.Children(func() {
		// Skeleton preview stage
		stage := ui.Box(c.Key("gal-skel-"+def.kind)).Height(112).Radius(9).
			Background(dl.canvasBg).Border(1, dl.divider).Clip()
		kind := def.kind
		stage.Draw(func(p *ui.Painter, r ui.Rect) {
			drawWidgetSkeleton(p, r, kind, dl, t)
		})
		stage.Children(func() {
			ui.Row(c).Padding(7, 8).AlignItems(ui.Center).Children(func() {
				if added {
					ui.Row(c).Height(20).PaddingX(7).Gap(4).Radius(99).AlignItems(ui.Center).
						Background(dl.accentSoft).Children(func() {
						ui.Icon(c, iconCheck).FontSize(10.5).TextColor(dl.accent)
						ui.Text(c, i18n.T("已添加")).FontSize(10.5).FontWeight(500).TextColor(dl.accent).NoWrap()
					})
				} else if def.allowMulti && count > 0 {
					ui.Box(c).Height(20).PaddingX(7).Radius(99).Center().Background(dl.accentSoft).Children(func() {
						ui.Text(c, fmt.Sprintf(i18n.T("已添加 %d"), count)).FontSize(10.5).FontWeight(500).TextColor(dl.accent).NoWrap()
					})
				}
				ui.Spacer(c)
				ui.Box(c).Height(20).PaddingX(7).Radius(99).Center().
					Background(dl.cardBg.Alpha(0.92)).Border(1, dl.divider).Children(func() {
					ui.Text(c, sizeText).FontSize(10.5).FontWeight(500).TextColor(t.TextMuted).NoWrap()
				})
			})
		})

		// Widget metadata + add/remove button
		ui.Row(c).Gap(10).AlignItems(ui.Center).PaddingX(2).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, def.icon).FontSize(13.5).TextColor(dl.accent).Shrink(0)
					ui.Text(c, i18n.T(def.title)).FontSize(13.5).FontWeight(600).TextColor(t.Text).SingleLine().MinWidth(0)
				})
				ui.Text(c, i18n.T(def.description)).FontSize(11.5).LineHeight(1.35).TextColor(t.TextMuted).MaxLines(2).MinWidth(0)
			})
			if added {
				btn := ui.Row(c.Key("gal-rm-" + def.kind)).Height(28).PaddingX(10).Gap(4).Radius(7).Shrink(0).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
					Label(i18n.T("移除") + " " + i18n.T(def.title)).Background(dl.pillBg)
				hovered := btn.Hovered()
				ink := t.TextMuted
				label := i18n.T("移除")
				if hovered {
					btn.Background(t.Danger.Alpha(0.13))
					ink = t.Danger
				}
				btn.Children(func() {
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(ink).NoWrap()
				})
				if btn.Clicked() {
					for _, w := range slices.Clone(a.state.Widgets()) {
						if w.Kind == def.kind {
							a.state.RemoveWidget(w.ID)
						}
					}
					a.saveState()
				}
			} else {
				btn := ui.Row(c.Key("gal-add-" + def.kind)).Height(28).PaddingX(10).Gap(4).Radius(7).Shrink(0).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
					Label(i18n.T("添加") + " " + i18n.T(def.title)).Background(dl.accentBtnBg)
				if btn.Hovered() {
					btn.Background(dl.accentBtnHover)
				}
				btn.Children(func() {
					ui.Icon(c, iconPlus).FontSize(12).TextColor(dl.accentBtnInk)
					ui.Text(c, i18n.T("添加")).FontSize(12).FontWeight(500).TextColor(dl.accentBtnInk).NoWrap()
				})
				if btn.Clicked() {
					if _, ok := a.state.AddWidget(def.kind); ok {
						a.saveState()
					}
				}
			}
		})
	})
}

// drawWidgetSkeleton paints a crisp miniature wireframe skeleton representing
// each widget's structure using only the active dashboard color tokens.
func drawWidgetSkeleton(p *ui.Painter, r ui.Rect, kind string, dl dashboardLook, t *ui.Theme) {
	padX := float32(14)
	padTop := float32(31) // leave room for top status/size badges
	padBot := float32(8)
	inner := ui.Rect{
		X: r.X + padX,
		Y: r.Y + padTop,
		W: max(0, r.W-2*padX),
		H: max(0, r.H-padTop-padBot),
	}
	if inner.W < 40 || inner.H < 30 {
		return
	}

	barHi := t.Text.Alpha(0.18)
	barMid := t.Text.Alpha(0.10)
	barSoft := t.Text.Alpha(0.065)
	accSoft := dl.accent.Alpha(0.24)
	accStrong := dl.accent.Alpha(0.75)

	drawCard := func(cr ui.Rect, rad float32) {
		p.Fill(cr, dl.cardBg, rad)
		p.Stroke(cr, dl.sectionBorder, rad, 1)
	}

	switch kind {
	case space.WidgetPinned:
		// Tiny section label + 3 lifted miniature pinned tiles.
		p.Fill(ui.Rect{X: inner.X + 2, Y: inner.Y + 2, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 13, Y: inner.Y + 3, W: 44, H: 5}, barHi, 2.5)
		tileY := inner.Y + 15
		tileH := max(36, inner.H-17)
		gap := float32(8)
		tileW := (inner.W - 2*gap) / 3
		for i := range 3 {
			tx := inner.X + float32(i)*(tileW+gap)
			tr := ui.Rect{X: tx, Y: tileY, W: tileW, H: tileH}
			drawCard(tr, 7)
			// Mini icon square
			p.Fill(ui.Rect{X: tr.X + 8, Y: tr.Y + (tr.H-14)/2, W: 14, H: 14}, accSoft, 4)
			// Two mini lines
			lineX := tr.X + 27
			lineW := max(12, tr.W-39)
			p.Fill(ui.Rect{X: lineX, Y: tr.Y + tr.H/2 - 6, W: lineW * 0.82, H: 4.5}, barHi, 2)
			p.Fill(ui.Rect{X: lineX, Y: tr.Y + tr.H/2 + 2, W: lineW * 0.56, H: 3.5}, barMid, 1.75)
			if i == 0 {
				p.Fill(ui.Rect{X: tr.X + tr.W - 10, Y: tr.Y + tr.H/2 - 2.5, W: 5, H: 5}, dl.openDot, 2.5)
			}
		}

	case space.WidgetRecent:
		// One lifted card containing 4 uniform single-line document rows.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 46, H: 5}, barHi, 2.5)
		widths := []float32{0.46, 0.34, 0.52, 0.38}
		rowY := inner.Y + 21
		rowH := (inner.H - 25) / 4
		for i, wf := range widths {
			y := rowY + float32(i)*rowH
			cy := y + rowH/2
			p.Fill(ui.Rect{X: inner.X + 10, Y: cy - 3.5, W: 7, H: 7}, barMid, 2)
			tw := (inner.W - 74) * wf
			p.Fill(ui.Rect{X: inner.X + 22, Y: cy - 2.25, W: tw, H: 4.5}, barHi, 2)
			if i%2 == 1 {
				p.Fill(ui.Rect{X: inner.X + 26 + tw, Y: cy - 1.75, W: 22, H: 3.5}, barSoft, 1.75)
			}
			p.Fill(ui.Rect{X: inner.X + inner.W - 34, Y: cy - 1.75, W: 24, H: 3.5}, barMid, 1.75)
		}

	case space.WidgetTasks:
		// Lifted card with segmented filter tabs, accent progress bar, and task rows.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 40, H: 5}, barHi, 2.5)
		// Mini filter pill group on top right
		pillR := ui.Rect{X: inner.X + inner.W - 62, Y: inner.Y + 6, W: 52, H: 11}
		p.Fill(pillR, barSoft, 4)
		p.Fill(ui.Rect{X: pillR.X + 1.5, Y: pillR.Y + 1.5, W: 20, H: 8}, dl.accentSoft, 3)
		// Slim progress bar
		barR := ui.Rect{X: inner.X + 10, Y: inner.Y + 21, W: inner.W - 20, H: 3}
		p.Fill(barR, dl.progressTrack, 1.5)
		p.Fill(ui.Rect{X: barR.X, Y: barR.Y, W: barR.W * 0.42, H: 3}, dl.progressFill, 1.5)
		// 3 task rows (first checked, next two open)
		widths := []float32{0.44, 0.56, 0.38}
		rowY := inner.Y + 28
		rowH := (inner.H - 32) / 3
		for i, wf := range widths {
			y := rowY + float32(i)*rowH
			cy := y + rowH/2
			cb := ui.Rect{X: inner.X + 10, Y: cy - 4, W: 8, H: 8}
			if i == 0 {
				p.Fill(cb, dl.checkBg, 2.5)
			} else {
				p.Stroke(cb, dl.checkBorder, 2.5, 1.1)
			}
			ink := barHi
			if i == 0 {
				ink = barMid
			}
			p.Fill(ui.Rect{X: inner.X + 23, Y: cy - 2.25, W: (inner.W - 76) * wf, H: 4.5}, ink, 2)
			p.Fill(ui.Rect{X: inner.X + inner.W - 38, Y: cy - 3.5, W: 28, H: 7}, barSoft, 3)
		}

	case space.WidgetActivity:
		// Lifted card with a miniature 5-row theme-colored heatmap grid and right summary lines.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 48, H: 5}, barHi, 2.5)
		gx := inner.X + 10
		gy := inner.Y + 21
		cell := float32(6)
		gap := float32(2.5)
		cols := min(16, max(8, int((inner.W-72)/(cell+gap))))
		for col := range cols {
			for row := range 5 {
				lvl := 0
				switch (col*5 + row*3) % 11 {
				case 1, 5:
					lvl = 1
				case 2, 8:
					lvl = 2
				case 3:
					lvl = 3
				case 9:
					lvl = 4
				}
				p.Fill(ui.Rect{
					X: gx + float32(col)*(cell+gap),
					Y: gy + float32(row)*(cell+gap),
					W: cell,
					H: cell,
				}, dl.heat[lvl], 1.5)
			}
		}
		sx := inner.X + inner.W - 50
		p.Fill(ui.Rect{X: sx - 8, Y: gy, W: 1, H: 38}, dl.divider, 0)
		p.Fill(ui.Rect{X: sx, Y: gy + 2, W: 26, H: 3.5}, barMid, 1.5)
		p.Fill(ui.Rect{X: sx, Y: gy + 9, W: 36, H: 7}, barHi, 2.5)
		p.Fill(ui.Rect{X: sx, Y: gy + 22, W: 28, H: 3.5}, barMid, 1.5)
		p.Fill(ui.Rect{X: sx, Y: gy + 29, W: 32, H: 6}, accStrong, 2.5)

	case space.WidgetStats:
		// Single elevated card with 4 borderless KPI columns divided by hairlines.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 44, H: 5}, barHi, 2.5)
		colY := inner.Y + 22
		colH := max(26, inner.H-29)
		colW := (inner.W - 20) / 4
		for i := range 4 {
			cx := inner.X + 10 + float32(i)*colW
			if i > 0 {
				p.Fill(ui.Rect{X: cx - 3, Y: colY + 2, W: 1, H: colH - 4}, dl.divider, 0)
			}
			numInk := barHi
			if i == 3 {
				numInk = dl.accent.Alpha(0.75)
			}
			p.Fill(ui.Rect{X: cx + 3, Y: colY + 2, W: min(28, colW-10), H: 3.5}, barMid, 1.75)
			p.Fill(ui.Rect{X: cx + 3, Y: colY + 10, W: min(34, colW-10), H: 9}, numInk, 3)
			p.Fill(ui.Rect{X: cx + 3, Y: colY + 23, W: min(38, colW-10), H: 3.5}, barSoft, 1.75)
		}

	case space.WidgetNote:
		// Lifted card with inner scratchpad box and text lines.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 44, H: 5}, barHi, 2.5)
		pad := ui.Rect{X: inner.X + 10, Y: inner.Y + 20, W: inner.W - 20, H: max(22, inner.H-28)}
		p.Fill(pad, dl.emptyBg, 5)
		p.Stroke(pad, dl.divider, 5, 1)
		lineFracs := []float32{0.78, 0.62, 0.42}
		for i, lf := range lineFracs {
			ly := pad.Y + 8 + float32(i)*9
			if ly+4 > pad.Y+pad.H-4 {
				break
			}
			lw := (pad.W - 18) * lf
			p.Fill(ui.Rect{X: pad.X + 9, Y: ly, W: lw, H: 4}, barMid, 2)
			if i == len(lineFracs)-1 {
				p.Fill(ui.Rect{X: pad.X + 11 + lw, Y: ly - 1.5, W: 1.5, H: 7}, accStrong, 0.75)
			}
		}

	case space.WidgetQuick:
		// Lifted card with a 3x2 grid of compact accent-tinted action tiles.
		drawCard(inner, 8)
		p.Fill(ui.Rect{X: inner.X + 10, Y: inner.Y + 8, W: 7, H: 7}, accStrong, 3.5)
		p.Fill(ui.Rect{X: inner.X + 21, Y: inner.Y + 9, W: 44, H: 5}, barHi, 2.5)
		gx := inner.X + 10
		gy := inner.Y + 20
		gw := inner.W - 20
		gh := max(24, inner.H-27)
		gapX, gapY := float32(6), float32(5)
		cw := (gw - 2*gapX) / 3
		ch := (gh - gapY) / 2
		for row := range 2 {
			for col := range 3 {
				tr := ui.Rect{
					X: gx + float32(col)*(cw+gapX),
					Y: gy + float32(row)*(ch+gapY),
					W: cw,
					H: ch,
				}
				p.Fill(tr, barSoft, 5)
				p.Fill(ui.Rect{X: tr.X + 5, Y: tr.Y + (tr.H-10)/2, W: 10, H: 10}, accSoft, 3)
				p.Fill(ui.Rect{X: tr.X + 19, Y: tr.Y + tr.H/2 - 2, W: max(8, tr.W-25), H: 4}, barHi, 2)
			}
		}
	}
}
