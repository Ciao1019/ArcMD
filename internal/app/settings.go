package app

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

// Settings tabs.
const (
	tabGeneral    = "general"
	tabAppearance = "appearance"
	tabSpaces     = "spaces"
	tabShortcuts  = "shortcuts"
	tabAI         = "ai"
	tabAbout      = "about"
)

// openSettings shows the settings on a tab.
func (a *App) openSettings(tab string) {
	a.settingsOpen = true
	a.settingsTab = tab
	a.refreshAgentSkillsCache()
	a.refreshClipperTargets()
}

// moreMenu keeps document actions at hand. Library and settings lead to
// app-wide tools without repeating their individual pages here.
func (a *App) moreMenu(c *ui.Context) {
	b := iconButton(c, "more", iconEllipsis, i18n.T("更多"), i18n.T("更多"), false).Role(ui.RoleMenuButton)
	a.menuButton(c, b, func(m *ui.Menu) {
		d := a.doc
		noDoc := d == nil || d.loadErr != nil
		wb := a.doc != nil && a.doc.isWhiteboard()
		isPDF := a.doc != nil && a.doc.isPDF()
		isBook := a.doc != nil && a.doc.isBook()
		isMDZ := a.doc != nil && a.doc.isMDZ()
		isDB := a.doc != nil && a.doc.isDatabase()
		if a.menuKey(menuItem(m, iconMaximize2, i18n.T("专注模式")), "focus").Checked(a.focus).Chosen() {
			a.toggleFocus()
		}
		if a.menuKey(menuItem(m, iconAlignJustify, i18n.T("目录")), "outline").Checked(a.outlineOpen()).Disabled(noDoc || a.doc.source || wb || isDB || (isMDZ && !a.doc.mdz.hasActivePage())).Chosen() {
			a.toggleOutline()
		}

		mode := i18n.T("Markdown 源码模式")
		if a.doc != nil && a.doc.source {
			mode = i18n.T("返回富文本编辑")
		}
		if a.menuKey(menuItem(m, iconCode, mode), "source").Disabled(noDoc || wb || isPDF || isBook || isMDZ || isDB).Chosen() {
			a.toggleSource()
		}
		if a.menuKey(menuItem(m, iconColumns2, i18n.T("添加分屏")), "split-add").Disabled(a.doc == nil).Chosen() {
			a.addSplitPane()
		}
		m.Separator()
		if a.menuKey(menuItem(m, iconHistory, i18n.T("版本历史…")), "history").Disabled(noDoc || isPDF || isBook || isMDZ).Chosen() {
			a.openVersions()
		}
		sp := a.state.ActiveSpace()
		if !noDoc && d.space != nil {
			sp = d.space
		}
		submenuItem(m, iconUpload, i18n.T("导出"), func(sub *ui.Menu) {
			if wb {
				if menuItem(sub, iconWhiteboard, i18n.T("导出 SVG 文件")).Disabled(noDoc).Chosen() {
					a.exportWhiteboardSVG(d)
				}
			}
			if isDB {
				if menuItem(sub, iconDatabase, i18n.T("导出 CSV 文件")).Disabled(noDoc).Chosen() {
					_, _ = a.exportDatabaseCSV(d)
				}
			}
			if menuItem(sub, iconFile, i18n.T("导出 Markdown 文件")).Disabled(noDoc || wb || isPDF || isBook || isMDZ || isDB).Chosen() {
				a.exportMarkdown()
			}
			if a.menuKey(menuItem(sub, iconFilePDF, i18n.T("导出 PDF")), "export-pdf").Disabled(noDoc || isPDF || isBook || isMDZ || isDB).Chosen() {
				a.exportPDF()
			}
			if menuItem(sub, iconFileCode, i18n.T("导出 HTML 网页")).Disabled(noDoc || wb || isPDF || isBook || isMDZ || isDB).Chosen() {
				a.exportHTML()
			}
			if menuItem(sub, iconFileArchive, i18n.T("导出 MDZip (.mdz)")).Disabled(noDoc || wb || isPDF || isBook || isMDZ || isDB).Chosen() {
				a.exportMDZ()
			}
		}).Disabled(noDoc || isPDF || isBook || isMDZ)
		submenuItem(m, iconDownload, i18n.T("导入数据"), func(sub *ui.Menu) {
			if menuItem(sub, iconDatabase, i18n.T("从 CSV 导入数据库…")).Chosen() {
				a.pickAndImportCSV(nil)
			}
			if isDB {
				if menuItem(sub, iconDatabase, i18n.T("向当前数据库导入 CSV…")).Chosen() {
					a.pickAndImportCSV(d)
				}
			}
			sub.Separator()
			if menuItem(sub, iconFileArchive, i18n.T("从 Notion 导出导入 (ZIP)…")).Chosen() {
				a.pickAndImportNotionZIP()
			}
			if menuItem(sub, iconFolder, i18n.T("从 Notion 导出导入 (文件夹)…")).Chosen() {
				a.pickAndImportNotionFolder()
			}
		}).Disabled(sp == nil || sp.IsExternal())
		if a.menuKey(menuItem(m, iconMindMap, i18n.T("思维导图")), "mindmap").Checked(!noDoc && d.mindMap != nil).Disabled(noDoc || wb || isPDF || isBook || isMDZ || isDB || d.source).Chosen() {
			a.toggleDocumentMap(d)
		}
		submenuItem(m, iconUnfoldHorizontal, i18n.T("页面宽度"), a.pageWidthMenu).Disabled(!a.canAdjustPageWidth(d))
		submenuItem(m, iconZoomIn, i18n.T("页面缩放"), a.pageZoomMenu).Disabled(!a.canZoomPage(d))
		if menuItem(m, iconPrinter, i18n.T("打印…")).Disabled(noDoc || isBook || isMDZ || isDB).Chosen() {
			a.printDoc()
		}
		if menuItem(m, iconFolderOpen, i18n.RevealDocumentInFileManager()).Disabled(noDoc).Chosen() {
			a.revealIn(a.doc.space, a.doc.rel)
		}
		m.Separator()
		if a.menuKey(menuItem(m, iconSpaces, i18n.T("资料库")), "library").Chosen() {
			a.toggleLibrary()
		}
		if a.menuKey(menuItem(m, iconSettings, i18n.T("设置…")), "settings").Chosen() {
			a.openSettings(tabGeneral)
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
}

// settingsView is the settings window: its tabs down the left, as Zen's
// settings, and the tab chosen on the right.
func (a *App) settingsView(c *ui.Context) {
	if !a.settingsOpen {
		return
	}
	t := c.Theme()
	w, h := c.Size()
	ui.Modal(c.Key("settings"), &a.settingsOpen, func() {
		// Leave room for the modal's outer margins and inner padding.
		ui.Row(c.Key("settings-body")).Size(min(660, w-t.Space(20)), min(460, h-t.Space(20))).Gap(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("settings-tabs")).Width(156).Gap(2).Padding(4, 12, 4, 0).Role(ui.RoleTabList).Label(i18n.T("设置")).
				FocusGroup(ui.Vertical).Children(func() {
				ui.Text(c, i18n.T("设置")).FontSize(16).FontWeight(600).Padding(4, 10, 12, 10)
				for _, tab := range []struct {
					id, label string
					icon      string
				}{
					{tabGeneral, i18n.T("通用"), "settings"},
					{tabAppearance, i18n.T("外观"), "type"},
					{tabSpaces, i18n.T("空间"), "layers"},
					{tabAI, i18n.T("AI 问答"), "ask"},
					{tabShortcuts, i18n.T("快捷键"), "keyboard"},
					{tabAbout, i18n.T("关于"), "info"},
				} {
					on := a.settingsTab == tab.id
					row := ui.Row(c.Key("settings-tab-" + tab.id)).Height(32).PaddingX(10).Gap(10).Radius(8).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleTab).Label(tab.label).Selected(on)
					switch {
					case on:
						row.Background(t.Accent.Alpha(0.14))
					case row.Hovered():
						row.Background(t.Text.Alpha(0.05))
					}
					row.Children(func() {
						color := t.Text.Alpha(0.6)
						if on {
							color = t.Accent
						}
						ui.Icon(c, settingsIcons[tab.icon]).FontSize(15).TextColor(color)
						label := ui.Text(c, tab.label).TextColor(t.Text)
						if on {
							label.FontWeight(600)
						}
					})
					if row.Clicked() {
						a.settingsTab = tab.id
					}
				}
			})
			ui.Box(c).Width(1).Background(t.Text.Alpha(0.08))
			ui.Scroll(c.Key("settings-page-"+a.settingsTab)).Grow(1).MinWidth(0).Padding(8, 8, 8, 24).Gap(14).Children(func() {
				switch a.settingsTab {
				case tabAppearance:
					a.settingsAppearance(c)
				case tabSpaces:
					a.settingsSpaces(c)
				case tabShortcuts:
					a.settingsShortcuts(c)
				case tabAI:
					a.settingsAI(c)
				case tabAbout:
					a.settingsAbout(c)
				default:
					a.settingsGeneral(c)
				}
			})
		})
	})
}

// settingsHeading is a tab's title and what it is for.
func settingsHeading(c *ui.Context, title, note string) {
	t := c.Theme()
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, title).FontSize(18).FontWeight(600)
		if note != "" {
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

// settingsGroup is a rounded group of rows, as macOS' settings.
func settingsGroup(c *ui.Context, key string, rows func()) {
	t := c.Theme()
	ui.Column(c.Key(key)).Radius(10).Background(t.Text.Alpha(0.04)).Border(1, t.Text.Alpha(0.06)).Children(rows)
}

// folderRow is a labeled folder with a button that opens it.
func folderRow(c *ui.Context, key, label, dir string) {
	t := c.Theme()
	ui.Row(c.Key(key)).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Clip().Gap(2).Children(func() {
			ui.Text(c, label)
			ui.Text(c, shortPath(dir)).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(dir)
		})
		if ui.Button(c.Key("open"), i18n.RevealInFileManager()).Clicked() {
			os.MkdirAll(dir, 0o755)
			revealDir(dir)
		}
	})
}

func (a *App) settingsGeneral(c *ui.Context) {
	t := c.Theme()
	settingsHeading(c, i18n.T("通用"), i18n.T("ArcMD 把文档保存在你的文件夹里，设置与空间列表保存在配置文件夹。"))
	settingsGroup(c, "places", func() {
		folderRow(c, "documents", i18n.T("新空间的默认位置"), a.cfg.DocumentsDir)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		folderRow(c, "config", i18n.T("配置文件夹（spaces.json、插件）"), a.cfg.ConfigDir)
	})
	ui.Text(c, i18n.T("颜色、外观与图标按空间设置：在侧边栏的空间名称上右键，选择要修改的属性。")).
		FontSize(12).TextColor(t.TextMuted)
	settingsHeading(c, i18n.T("写作"), "")
	settingsGroup(c, "writing", func() {
		defaultTitle := !a.prefs.NoDefaultTitle
		toggleRow(c, "default-title", i18n.T("新建文档默认使用一级标题"), i18n.T("关闭后新建文档从空正文开始，可直接输入 ## 使用二级或其他级别标题。"), &defaultTitle, nil)
		if defaultTitle == a.prefs.NoDefaultTitle {
			a.prefs.NoDefaultTitle = !defaultTitle
			a.savePrefs()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		autosave := !a.prefs.NoAutosave
		toggleRow(c, "autosave", i18n.T("自动保存"), fmt.Sprintf(i18n.T("编辑后自动写入文件；关闭后需按 %s 手动保存。"), a.keyLabel("save")), &autosave, nil)
		if autosave == a.prefs.NoAutosave {
			a.toggleAutosave()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		toggleRow(c, "typewriter", i18n.T("打字机滚动"), i18n.T("正在写的一行始终停在页面中间。"), &a.prefs.Typewriter, a.savePrefs)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		toggleRow(c, "draw-annotations", i18n.T("打开文档时画出手绘标注"), i18n.T("页面上的标注依次画出来；减弱动态效果时直接显示。"), &a.prefs.DrawAnnotations, a.savePrefs)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		dim := !a.prefs.NoDim
		toggleRow(c, "dim", i18n.T("专注模式淡化其他段落"), i18n.T("专注模式（")+a.keyLabel("focus")+i18n.T("）下只突出光标所在的段落。"), &dim, nil)
		if dim == a.prefs.NoDim {
			a.toggleDim()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		pair := !a.prefs.NoAutoPair
		toggleRow(c, "auto-pair", i18n.T("括号与引号自动配对"), i18n.T("支持中文符号、包裹选区和成对删除。"), &pair, nil)
		if pair == a.prefs.NoAutoPair {
			a.prefs.NoAutoPair = !pair
			a.savePrefs()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		toggleRow(c, "auto-space", i18n.T("中英文之间自动加空格"), i18n.T("输入时在汉字与英文字母、数字之间加一个空格；代码与公式不受影响。"), &a.prefs.AutoSpace, a.savePrefs)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		toggleRow(c, "copy-plain-text", i18n.T("默认复制去除 Markdown 格式"), i18n.T("常规复制到其他应用时去除列表符号、标题与样式标记；在 ArcMD 内粘贴仍保留格式。"), &a.prefs.CopyPlainText, a.savePrefs)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		codeWrap := !a.prefs.CodeNoWrap
		toggleRow(c, "code-wrap", i18n.T("代码块自动换行"), i18n.T("关闭后长代码行横向滚动，也可在单个代码块右上角单独切换。"), &codeWrap, nil)
		if codeWrap == a.prefs.CodeNoWrap {
			a.prefs.CodeNoWrap = !codeWrap
			a.savePrefs()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		a.compactHeightRow(c, "code-max-h", i18n.T("代码块最大高度"), i18n.T("超出高度时折叠并支持块内滚动，可随时展开完整代码。"),
			[]float32{0, 300, 480, 640}, &a.prefs.CodeMaxHeight, &a.codeMaxHBuf, &a.codeMaxHSynced)
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		a.compactHeightRow(c, "image-max-h", i18n.T("图片最大高度"), i18n.T("超出高度时折叠并支持块内滚动，可随时展开完整图片。"),
			[]float32{0, 320, 480, 640}, &a.prefs.ImageMaxHeight, &a.imageMaxHBuf, &a.imageMaxHSynced)
	})
	a.settingsUpdates(c)
}

func formatHeightSetting(h float32) string {
	if !(h > 0) {
		return ""
	}
	return strconv.Itoa(int(math.Round(float64(h))))
}

func (a *App) compactHeightRow(c *ui.Context, key, label, note string, presets []float32, current *float32, buf *string, synced *float32) {
	t := c.Theme()
	formatted := formatHeightSetting(*current)
	if *synced != *current || (*synced == 0 && *current > 0 && *buf == "") {
		*buf = formatted
		*synced = *current
	}

	at := len(presets) // custom
	for i, p := range presets {
		if *current == p {
			at = i
			break
		}
	}
	segLabels := make([]string, 0, len(presets)+1)
	for _, p := range presets {
		if p == 0 {
			segLabels = append(segLabels, i18n.T("完整"))
		} else {
			segLabels = append(segLabels, strconv.Itoa(int(p)))
		}
	}
	segLabels = append(segLabels, i18n.T("自定义"))

	ui.Column(c.Key(key)).Padding(10, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, label)
				ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				inp, menuOpen := a.textInputMenu(c.Key("input"), buf)
				inp.Width(64).Placeholder("0").Label(label + " (px)")
				ui.Text(c, "px").FontSize(12).TextColor(t.TextMuted)
				commit := func() {
					raw := strings.TrimSpace(*buf)
					var next float32
					if raw != "" {
						v, err := strconv.Atoi(raw)
						if err != nil {
							*buf = formatHeightSetting(*current)
							return
						}
						if v <= 0 {
							next = 0
						} else {
							if v < 120 {
								v = 120
							}
							if v > 2000 {
								v = 2000
							}
							next = float32(v)
						}
					}
					*buf = formatHeightSetting(next)
					*synced = next
					if next != *current {
						*current = next
						a.savePrefs()
					}
				}
				if !menuOpen && inp.Submitted() {
					commit()
				} else if !inp.Focused() && !menuOpen && strings.TrimSpace(*buf) != formatted {
					commit()
				}
			})
		})
		before := at
		ui.Segmented(c.Key("choice"), &at, segLabels...).Label(label)
		if at != before {
			var next float32
			if at < len(presets) {
				next = presets[at]
			} else {
				if *current > 0 {
					next = *current
				} else {
					next = 400
				}
			}
			*current = next
			*buf = formatHeightSetting(next)
			*synced = next
			a.savePrefs()
		}
	})
}

// settingsAppearance is how pages read: the body's typeface, the width
// of the text column, the size and leading of body text, with a sample
// set as the page sets it.
func (a *App) settingsAppearance(c *ui.Context) {
	t := c.Theme()
	settingsHeading(c, i18n.T("外观"), i18n.T("正文的字体、页面宽度、字号与行距，所有文档共用。代码块保持等宽字体。"))
	sep := func() { ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06)) }
	settingsGroup(c, "appearance", func() {
		language := func() {
			at := map[string]int{"": 0, "zh-Hans": 1, "en": 2}[a.prefs.Language]
			ui.Row(c.Key("language")).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, i18n.T("界面语言"))
					ui.Text(c, i18n.T("菜单栏在重新启动后切换。")).FontSize(12).TextColor(t.TextMuted)
				})
				before := at
				ui.Segmented(c.Key("choice"), &at, i18n.T("跟随系统"), "简体中文", "English").Label(i18n.T("界面语言"))
				if at != before {
					a.prefs.Language = []string{"", "zh-Hans", "en"}[at]
					a.savePrefs()
					a.applyLanguage()
				}
			})
		}
		language()
		sep()
		choice := func(key, label string, values []string, names []string, current *string, set func(string)) {
			at := 0
			for i, v := range values {
				if v == *current {
					at = i
				}
			}
			ui.Row(c.Key(key)).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).Grow(1)
				before := at
				ui.Segmented(c.Key("choice"), &at, names...).Label(label)
				if at != before {
					if set != nil {
						set(values[at])
					} else {
						*current = values[at]
						a.savePrefs()
					}
				}
			})
		}
		choice("font", i18n.T("正文字体"), prefs.Fonts, []string{i18n.T("系统"), i18n.T("衬线"), i18n.T("楷体"), i18n.T("等宽")}, &a.prefs.Font, nil)
		sep()
		choice("page", i18n.T("页面宽度"), prefs.Pages, []string{i18n.T("窄"), i18n.T("标准"), i18n.T("宽"), i18n.T("全宽")}, &a.prefs.Page, a.setPageWidth)
		sep()
		choice("sidebar-density", i18n.T("侧边栏行高"), prefs.SidebarDensities, []string{i18n.T("紧凑"), i18n.T("标准"), i18n.T("舒适")}, &a.prefs.SidebarDensity, nil)
		sep()
		curPreset := a.paperPreset()
		ui.Column(c.Key("paper-preset")).Padding(10, 12).Gap(8).Children(func() {
			ui.Text(c, i18n.T("纸面配色")).NoWrap()
			ui.Row(c.Key("paper-preset-swatches")).Gap(6).AlignItems(ui.Center).Role(ui.RoleRadioGroup).Label(i18n.T("纸面配色")).Children(func() {
				for _, opt := range paperPresetChoices {
					presetID := opt.id
					label := i18n.T(opt.label)
					on := curPreset == presetID
					paperCol, inkCol, borderCol := paperPresetSwatchColors(presetID, a.paperDark)
					pill := ui.Row(c.Key("paper-swatch:"+presetID)).Height(30).Padding(0, 9, 0, 7).Gap(6).Radius(8).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().
						Role(ui.RoleRadio).Label(label).Checked(on)
					if on {
						pill.Background(t.Accent.Alpha(0.14)).Border(1.5, t.Accent)
					} else {
						pill.Background(t.Text.Alpha(0.035)).Border(1, t.Text.Alpha(0.08))
						if pill.Hovered() {
							pill.Background(hoverFill(t))
						}
					}
					pill.Children(func() {
						ui.Box(c.Key("swatch")).Size(18, 18).Radius(5).Center().
							Background(paperCol).Border(1, borderCol).Children(func() {
							ui.Text(c, "Aa").FontSize(9.5).FontWeight(600).TextColor(inkCol).NoWrap()
						})
						txt := ui.Text(c, label).FontSize(12.5).NoWrap()
						if on {
							txt.FontWeight(600)
						}
					})
					if pill.Clicked() {
						a.setPaperPreset(presetID)
					}
				}
			})
		})
		sep()
		for _, item := range []struct {
			label string
			value float32
			step  float32
			size  bool
		}{{i18n.T("正文字号"), a.prefs.ReadingSize(), 1, true}, {i18n.T("行距"), a.prefs.ReadingLine(), .1, false}} {
			ui.Row(c.Key(item.label)).Padding(10, 12).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, item.label).Grow(1)
				change := float32(0)
				if ui.Button(c, "−").Label(i18n.T("减小") + item.label).Clicked() {
					change = -item.step
				}
				ui.Text(c, fmt.Sprintf("%.2g", item.value)).Width(42).TextAlign(ui.Center)
				if ui.Button(c, "+").Label(i18n.T("增大") + item.label).Clicked() {
					change = item.step
				}
				if change != 0 {
					if item.size {
						a.prefs.FontSize = max(12, min(28, item.value+change))
					} else {
						a.prefs.LineHeight = max(1.2, min(2.2, item.value+change))
					}
					a.savePrefs()
				}
			})
		}
	})
	// The sample, set in the chosen face, size, leading, and active paper look.
	family := a.prefs.BodyFamily()
	if family == "" {
		family = "system-ui"
	}
	sampleTheme := a.documentTheme(a.paperDark)
	samplePage := a.pageStyle(a.paperDark)
	sampleHeading := sampleTheme.Text
	if samplePage.HeadingText.A != 0 {
		sampleHeading = samplePage.HeadingText
	}
	sampleHeadingWeight := 500
	if samplePage.HeadingWeight > 0 {
		sampleHeadingWeight = samplePage.HeadingWeight
	}
	ui.Column(c.Key("appearance-sample")).Padding(14, 16).Gap(6).Radius(10).
		Background(sampleTheme.Background).Border(1, sampleTheme.Border).Children(func() {
		ui.Text(c, i18n.T("预览")).FontSize(11).TextColor(sampleTheme.TextMuted)
		size := a.prefs.ReadingSize()
		ui.Text(c, i18n.T("留一点空白")).Font(family).FontSize(size * 1.3).FontWeight(sampleHeadingWeight).TextColor(sampleHeading)
		ui.Text(c, i18n.T("写作可以很简单。打开一页，记下此刻的想法，让文字慢慢成为自己的形状。Quiet words, written slowly.")).
			Font(family).FontSize(size).LineHeight(a.prefs.ReadingLine()).TextColor(sampleTheme.Text)
	})
	settingsGroup(c, "appearance-customize", func() {
		ui.Row(c.Key("toolbar-row")).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, i18n.T("文档快捷工具栏"))
				note := i18n.T("在文档右上角放置表格、代码块、链接、公式等常用按钮。")
				if n := len(a.activeToolbarItems()); n > 0 {
					note = fmt.Sprintf(i18n.T("已启用 %d 个快捷按钮"), n)
				}
				ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Button(c.Key("customize-toolbar"), i18n.T("自定义工具栏…")).Clicked() {
				a.openCustomToolbar()
			}
		})
		sep()
		ui.Row(c.Key("style-config-row")).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, i18n.T("自定义样式配置 (style.json)"))
				ui.Text(c, i18n.T("配置浅色与深色纸面配色、标题与粗体字重、表格对齐及高亮颜色，保存后自动生效。")).FontSize(12).TextColor(t.TextMuted)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c.Key("reload-style"), i18n.T("重新载入样式配置")).Clicked() {
					a.reloadStyleConfigAction()
				}
				if ui.Button(c.Key("open-style"), i18n.T("打开样式配置文件")).Clicked() {
					a.openStyleConfigFile()
				}
			})
		})
	})
	if ui.Button(c.Key("appearance-reset"), i18n.T("恢复默认外观")).AlignSelf(ui.Start).Clicked() {
		a.prefs.FontSize, a.prefs.LineHeight, a.prefs.Font, a.prefs.Page, a.prefs.SidebarDensity, a.prefs.PaperPreset = 0, 0, "", "", "", ""
		a.styleCfg.mergedValid = false
		a.pageWidthBeforeFull = ""
		a.savePrefs()
	}
}

// toggleRow is a labeled switch; changed runs when it is flipped.
func toggleRow(c *ui.Context, key, label, note string, on *bool, changed func()) {
	t := c.Theme()
	before := *on
	ui.Row(c.Key(key)).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
		col := ui.Column(c.Key("label")).Grow(1).MinWidth(0).Gap(2).Cursor(ui.CursorPointer)
		col.Children(func() {
			ui.Text(c, label)
			ui.Text(c, note).FontSize(12).TextColor(t.TextMuted)
		})
		if col.Clicked() {
			*on = !*on
		}
		ui.Switch(c.Key("switch"), on).Label(label)
	})
	if *on != before && changed != nil {
		changed()
	}
}

func (a *App) settingsSpaces(c *ui.Context) {
	t := c.Theme()
	settingsHeading(c, i18n.T("空间"), i18n.T("从 ArcMD 移除空间只删除记录，不会删除文件夹。"))
	settingsGroup(c, "space-list", func() {
		for i, s := range a.state.Spaces {
			if i > 0 {
				ui.Box(c.Key("sep-"+s.ID)).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
			}
			ui.Row(c.Key("space-row-"+s.ID)).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(30, 30).Radius(8).Center().Background(t.Text.Alpha(0.06)).Children(func() {
					spaceGlyph(c, s.Icon, s.Symbol, s.Name, 15, t.Text)
				})
				ui.Column(c).Grow(1).MinWidth(0).Clip().Gap(2).Children(func() {
					ui.Text(c, s.Name).FontWeight(600).SingleLine()
					if s.IsExternal() {
						ui.Text(c, i18n.T("内置空间 · 文件保留在原位置")).FontSize(12).TextColor(t.TextMuted).SingleLine()
					} else {
						ui.Text(c, shortPath(s.Root)).FontSize(12).TextColor(t.TextMuted).SingleLine().Tooltip(s.Root)
					}
				})
				if ui.Button(c.Key("edit"), i18n.T("编辑")).Label(i18n.T("编辑 ") + s.Name).Clicked() {
					a.settingsOpen = false
					a.editSpace(s)
				}
				if ui.Button(c.Key("reveal"), i18n.T("显示")).Label(i18n.RevealInFileManagerPrefix() + s.Name).Disabled(s.IsExternal()).Clicked() {
					revealDir(s.Root)
				}
				if ui.Button(c.Key("remove"), i18n.T("移除")).Label(i18n.T("从 ArcMD 移除 ") + s.Name).Disabled(s.IsExternal() || len(a.state.Spaces) < 2).
					Tooltip(i18n.T("只删除记录，文件夹保留")).Clicked() {
					a.removeSpace(s.ID)
				}
			})
		}
	})
	if ui.Button(c.Key("settings-new-space"), i18n.T("新建空间…")).AlignSelf(ui.Start).Clicked() {
		a.settingsOpen = false
		a.newSpaceForm()
	}
}

// settingsUpdates is the general tab's updates: whether ArcMD downloads
// new versions by itself, and the check of "检查更新…".
func (a *App) settingsUpdates(c *ui.Context) {
	t := c.Theme()
	settingsHeading(c, i18n.T("更新"), "")
	settingsGroup(c, "updates", func() {
		auto := !a.prefs.NoAutoUpdate
		toggleRow(c, "auto-update", i18n.T("自动更新 ArcMD"), i18n.T("在后台下载新版本，重新启动后安装。关闭后只提示有新版本。"), &auto, nil)
		if auto == a.prefs.NoAutoUpdate {
			a.toggleAutoUpdate()
		}
		ui.Box(c).Height(1).Margin(0, 12).Background(t.Text.Alpha(0.06))
		ui.Row(c.Key("check")).Padding(10, 12).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, i18n.T("当前版本 ")+Version)
				ui.Text(c, a.updateSummary()).FontSize(12).TextColor(t.TextMuted)
			})
			if ui.Button(c.Key("check-now"), i18n.T("检查更新…")).Clicked() {
				a.checkForUpdates()
			}
		})
	})
}

func (a *App) settingsAbout(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Gap(6).AlignItems(ui.Center).Padding(28, 0, 8, 0).Children(func() {
		ui.Text(c, "ArcMD").FontSize(28).FontWeight(600)
		ui.Text(c, i18n.T("版本 ")+Version).TextColor(t.TextMuted)
		ui.Text(c, i18n.T("安静地写作，有序地整理。")).TextColor(t.TextMuted).Padding(8, 0, 0, 0)
	})
	ui.Column(c.Key("about-intro")).Gap(20).Padding(8, 12).Children(func() {
		for _, section := range [][2]string{
			{i18n.T("专注写作"), i18n.T("从随手笔记到完整长文，用标题、清单、表格和图片自然表达想法。")},
			{i18n.T("按空间整理"), i18n.T("为工作、生活和项目建立空间，用收藏、置顶和搜索快速找到文档。")},
			{i18n.T("文档留在本地"), i18n.T("内容自动保存在你的文件夹里，支持 Markdown 导入导出，也能导出 PDF。")},
		} {
			ui.Column(c.Key(section[0])).Gap(5).Children(func() {
				ui.Text(c, section[0]).FontSize(14).FontWeight(600)
				ui.Text(c, section[1]).FontSize(13).LineHeight(1.6).TextColor(t.TextMuted)
			})
		}
		ui.Column(c.Key("about-github")).Gap(5).Children(func() {
			ui.Link(c.Key("repository"), i18n.T("GitHub 开源仓库"), "https://github.com/Ciao1019/ArcMD").
				FontSize(13).AlignSelf(ui.Start).Tooltip(i18n.T("在浏览器中打开 GitHub 开源仓库"))
			ui.Text(c, "github.com/Ciao1019/ArcMD").FontSize(12).TextColor(t.TextMuted)
		})
		ui.Row(c.Key("about-tour")).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, i18n.T("新手教程")).FontSize(14).FontWeight(600)
				ui.Text(c, i18n.T("再看一遍空间、主题配色、左右滑动、书签、置顶和收藏的介绍。")).FontSize(13).LineHeight(1.6).TextColor(t.TextMuted)
			})
			if ui.Button(c.Key("replay-tour"), i18n.T("重新观看")).Clicked() {
				a.startTour()
			}
		})
	})
}
