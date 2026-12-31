package app

import (
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) helpMenu() *mygo.MenuItem {
	item := func(label string, run func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: i18n.T(label), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showMainWindow()
			a.win.Update(func() {
				if a.modalOwnsKeyboard() && !a.qa.help.open {
					return
				}
				run()
			})
		}}
	}
	return &mygo.MenuItem{Role: mygo.RoleHelp, Submenu: []*mygo.MenuItem{
		item("ArcMD 帮助", func() { a.openHelp("") }),
		item("问助手怎么用", func() { a.askForHelp("") }),
		mygo.Separator(),
		item("检查本机状态", a.openHelpChecks),
	}}
}

func (a *App) openHelpChecks() {
	a.openHelp("")
	a.qa.help.checks = true
}

func (a *App) askForHelp(topic string) {
	if a.state.ActiveSpace() == nil {
		a.openHelp(topic)
		return
	}
	a.qa.help.open = false
	if !a.qa.open || a.focus || a.library.open {
		a.toggleQA()
	}
	a.closeQAHistory()
	if strings.TrimSpace(a.qa.input) == "" {
		a.qa.input = strings.TrimSpace("/help "+topic) + " "
	}
	a.qa.focusInput = true
	a.modelChanged()
}

type helpFilter struct {
	query    string
	category help.Category
}

// The manual is a native read-only surface, not a synthetic note. In
// particular, reading it cannot save, replace or select text in the editor.
type helpState struct {
	open, detail, checks bool
	helpFilter
	searched   helpFilter
	lang       string
	index      int
	items      []help.Match
	list, page *ui.ScrollState
}

func (h *helpState) refresh() {
	if h.searched == h.helpFilter && h.lang == i18n.Language() {
		return
	}
	h.lang, h.searched, h.index = i18n.Language(), h.helpFilter, 0
	h.list, h.page = ui.NewScrollState(), ui.NewScrollState()
	if strings.TrimSpace(h.query) != "" {
		h.items = help.Search(h.query, h.lang, 40)
		return
	}
	h.items = nil
	for _, a := range help.List(h.lang) {
		if h.category == "" || h.category == a.Category {
			h.items = append(h.items, help.Match{Article: a})
		}
	}
	if h.category == help.Releases {
		for _, a := range help.ReleaseNotes() {
			h.items = append(h.items, help.Match{Article: a})
		}
	}
}

func (a *App) openHelp(query string) {
	a.clearPendingDocumentFocus()
	a.qa.help = helpState{open: true, helpFilter: helpFilter{query: query}}
	a.qa.help.refresh()
	a.modelChanged()
}

func (a *App) openHelpCitation(c agent.Citation) {
	article := help.Lookup(c.Path)
	if !article.Range(c.From, c.To) {
		a.notify("这条帮助引用已失效，请重新搜索。")
		return
	}
	a.openHelp("")
	h := &a.qa.help
	h.index = slices.IndexFunc(h.items, func(m help.Match) bool { return m.Article == article })
	if h.index < 0 {
		// A release note, or a citation in a previously selected language.
		h.index = 0
		h.items = append([]help.Match{{Article: article}}, h.items...)
	}
	if c.From > 1 {
		h.items[h.index].Section = article.SectionAt(c.From)
	}
	h.detail = true
}

func helpCategory(k help.Category) string {
	switch k {
	case help.Troubleshooting:
		return i18n.T("常见问题")
	case help.Tips:
		return i18n.T("使用技巧")
	case help.Releases:
		return i18n.T("版本说明")
	default:
		return i18n.T("使用指南")
	}
}

func (a *App) helpView() {
	h := &a.qa.help
	size := ui.Current().Size()
	width := func() float32 { return min(860, max(0, size.Get().Width-84)) }
	height := func() float32 { return min(560, max(0, size.Get().Height-84)) }
	modelView(a, a.currentShade, func() {
		a.spaceModal("help-center", &h.open, func(t *ui.Theme) {
			ui.Column().Key("help-body").Style(s.Width(width), s.Height(height), s.Gap(14)).Children(func() {
				type layout struct{ narrow, detail, checks, compact bool }
				modelView(a, func() layout {
					narrow := width() < 630
					return layout{narrow, narrow && h.detail, h.checks, width() < 405}
				}, func() {
					narrow := width() < 630
					h.refresh()
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
						if h.checks || narrow && h.detail {
							iconButton("help-back", iconBack, i18n.T("返回帮助"), i18n.T("返回帮助"), false).OnClick(func() {
								if h.checks {
									h.checks = false
								} else {
									h.detail = false
								}
							})
						} else {
							ui.Icon(iconBookOpen).Style(s.FontSize(18), s.TextColor(t.TextMuted))
						}
						heading := i18n.T("ArcMD 帮助")
						if h.checks {
							heading = i18n.T("本机状态")
						}
						ui.Text(heading).Style(s.FontSize(17), s.FontWeight(600), s.Grow(1), s.SingleLine(true), s.MinWidth(0))
						if !h.checks {
							if width() < 405 {
								iconButton("help-checks", iconSliders, i18n.T("检查本机状态"), i18n.T("检查本机状态"), false).OnClick(func() { h.checks = true })
							} else {
								a.button("help-checks", i18n.T("检查本机状态"), sbtnSecondary, false).OnClick(func() { h.checks = true })
							}
						}
						iconButton("help-close", iconX, i18n.T("关闭帮助"), i18n.T("关闭帮助"), false).OnClick(func() { h.open = false })
					})
					if h.checks {
						a.helpDiagnostics(t)
						return
					}
					ui.Row().Style(s.Gap(16), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
						if !narrow || !h.detail {
							a.helpIndex(t, narrow)
						}
						if !narrow || h.detail {
							if !narrow {
								ui.Box().Style(s.Width(1), s.Background(t.Border.Alpha(.5)))
							}
							type articleKey struct {
								helpFilter
								index int
							}
							modelView(a, func() articleKey { return articleKey{h.helpFilter, h.index} }, func() {
								h.refresh()
								if len(h.items) == 0 {
									a.helpEmpty(t)
									return
								}
								a.helpArticle(t, h.items[h.index])
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) helpIndex(t *ui.Theme, narrow bool) {
	h := &a.qa.help
	nav := ui.Column().Key("help-index").Style(s.Gap(10), s.MinWidth(0), s.MinHeight(0))
	if narrow {
		nav.Style(s.Grow(1))
	} else {
		nav.Style(s.Width(245), s.NoShrink(true))
	}
	nav.Children(func() {
		choose := func(i int, detail bool) {
			h.refresh()
			if i < 0 || i >= len(h.items) {
				return
			}
			if i != h.index {
				h.page = ui.NewScrollState()
			}
			h.index, h.detail = i, detail
			a.modelChanged()
		}
		var input *ui.TextInputElement
		ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Background(field(t)), s.Radius(a.uiRadius(9)), s.Padding(0, 9), s.Height(36), s.NoShrink(true)).Children(func() {
			ui.Icon(iconSearch).Style(s.FontSize(15), s.TextColor(t.TextMuted), s.NoShrink(true))
			input = a.textInput(&h.query).Placeholder(i18n.T("搜索功能或描述问题…"))
			input.Label(i18n.T("搜索帮助")).Style(s.Grow(1), s.MinWidth(0), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.FontSize(13))
			input.AutoFocus()
			input.OnSubmit(func() { choose(h.index, true) })
			input.OnTextKey(func(k ui.TextKey) bool {
				if input.Composing() || k.Mods != 0 {
					return false
				}
				switch k.Key {
				case ui.KeyUp:
					choose(h.index-1, false)
				case ui.KeyDown:
					choose(h.index+1, false)
				default:
					return false
				}
				return true
			})
			ui.Show(func() bool { a.watchModel(); return h.query != "" }, func() {
				iconButton("help-clear", iconCircleX, i18n.T("清除搜索"), i18n.T("清除搜索"), false).OnClick(func() { h.query = ""; input.Focus() })
			})
		})
		ui.Shortcut(ui.Cmd, ui.KeyF, func() { input.Focus() })
		ui.Show(func() bool { a.watchModel(); return strings.TrimSpace(h.query) == "" }, func() { a.helpCategories(t) })
		modelView(a, func() helpFilter { return h.helpFilter }, func() {
			h.refresh()
			if len(h.items) == 0 {
				if narrow {
					a.helpEmpty(t)
				} else {
					ui.Text(i18n.T("没有匹配的结果")).Style(s.FontSize(13), s.TextColor(t.TextMuted), s.Padding(10))
				}
				return
			}
			uiscroll.Wrap("help-results", uiscroll.Options{Vertical: true, Track: h.list},
				[]s.Attr{s.Grow(1), s.MinHeight(0)}, []s.Attr{s.Gap(2)}, func() {
					var group help.Category
					for i, m := range h.items {
						doc := m.Article
						if h.category == "" && strings.TrimSpace(h.query) == "" && doc.Category != group {
							group = doc.Category
							ui.Text(helpCategory(group)).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(t.TextMuted), s.Padding(9, 9, 4, 9))
						}
						row := ui.Row().Key(doc.Path).Role(ui.RoleButton).Label(doc.Title).Tooltip(doc.Title).Focusable().
							Style(s.Gap(6), s.Align(s.Center), s.Radius(a.uiRadius(8)), s.MinHeight(34), s.Padding(7, 9), s.Cursor(s.CursorPointer), s.Hover(s.Background(hoverFill(t))))
						active := func() bool { a.watchModel(); return i == h.index }
						row.AccessSelected(active).Style(s.Dynamic(func() s.Attr {
							if active() {
								return s.Background(t.Accent.Alpha(.13))
							}
							return s.Background(s.Transparent)
						}))
						if i == h.index && h.index > 0 {
							row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
						}
						ui.Watch(active, func(on, was bool) {
							if on {
								row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
							}
						})
						row.Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0)).Children(func() {
								ui.Text(doc.Title).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true))
								if m.Section.Heading != "" && h.query != "" {
									ui.Text(m.Section.Heading).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.SingleLine(true))
								}
							})
							if narrow {
								ui.Icon(iconChevronRight).Style(s.FontSize(13), s.TextColor(t.TextMuted))
							}
						})
						row.OnClick(func() { choose(i, true) })
					}
				})
		})
	})
}

// Tabs filter the directory. Typing always searches the entire manual.
func (a *App) helpCategories(t *ui.Theme) {
	h := &a.qa.help
	ui.Row().Key("help-categories").Role(ui.RoleTabList).Label(i18n.T("帮助分类")).FocusGroup(ui.Horizontal).
		Style(s.NoShrink(true), s.Align(s.Center), s.Gap(2), s.Padding(2), s.Background(field(t)), s.Radius(a.uiRadius(9))).Children(func() {
		for _, tab := range []struct {
			category help.Category
			label    string
		}{
			{"", "全部"}, {help.Troubleshooting, "常见问题"}, {help.Tips, "技巧"}, {help.Releases, "版本"},
		} {
			label := i18n.T(tab.label)
			selected := func() bool { a.watchModel(); return h.category == tab.category }
			ui.ButtonBase().Key("category:"+string(tab.category)).Role(ui.RoleTab).Label(label).AccessSelected(selected).
				Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.Radius(a.uiRadius(7)), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.TextColor(t.TextMuted),
					s.Hover(s.Background(hoverFill(t)), s.TextColor(t.Text)), s.When(selected, s.TextColor(t.Text), s.Background(glass(t)))).
				OnClick(func() {
					if h.category != tab.category {
						h.category = tab.category
						h.detail = false
						h.refresh()
						a.modelChanged()
					}
				}).
				Children(func() { ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(500), s.SingleLine(true)) })
		}
	})
}

func (a *App) helpEmpty(t *ui.Theme) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Icon(iconSearch).Style(s.FontSize(24), s.TextColor(t.TextMuted))
		ui.Text(i18n.T("内置帮助里没有找到相关内容。试试功能名称、报错关键词或版本号。")).Style(s.TextAlign(s.Center), s.MaxWidth(310), s.FontSize(13), s.TextColor(t.TextMuted), s.LineHeight(1.55))
		a.button("help-all", i18n.T("浏览全部帮助"), sbtnSecondary, false).OnClick(func() { a.qa.help.helpFilter = helpFilter{} })
		a.button("help-support", i18n.T("反馈问题"), sbtnGhost, false).OnClick(func() {
			a.openHelpCitation(agent.Citation{Path: help.Prefix + i18n.Language() + "/support", From: 11, To: 13})
		})
	})
}

func (a *App) helpArticle(t *ui.Theme, m help.Match) {
	h := &a.qa.help
	doc := m.Article
	ui.Column().Key("help-page:"+doc.Path).Style(s.MinWidth(0), s.Grow(1), s.Gap(12)).Children(func() {
		uiscroll.Wrap("help-article", uiscroll.Options{Vertical: true, Track: h.page},
			[]s.Attr{s.Grow(1), s.MinHeight(0)}, []s.Attr{s.Gap(8), s.Padding(4, 0)}, func() {
				ui.Text(helpCategory(doc.Category)).Style(s.FontSize(12), s.TextColor(t.TextMuted), s.FontWeight(500))
				ui.Text(doc.Title).Style(s.FontSize(21), s.FontWeight(650), s.LineHeight(1.32), s.Padding(0, 0, 4, 0)).Selectable()
				for _, sec := range doc.Sections {
					target := m.Section.From >= sec.From && m.Section.From <= sec.To
					block := ui.Column().Key(sec.From).Style(s.Gap(5), s.Padding(8, 10), s.Radius(a.uiRadius(9)))
					if target {
						block.Style(s.Background(t.Accent.Alpha(.085)))
						block.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
					}
					block.Children(func() {
						if sec.Heading != doc.Title {
							ui.Text(sec.Heading).Style(s.FontSize(14), s.FontWeight(600), s.LineHeight(1.4)).Selectable()
						}
						ui.Text(sec.Text).Style(s.FontSize(13.5), s.LineHeight(1.65), s.TextColor(t.Text.Alpha(.86))).Selectable()
					})
				}
			})
		ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
			a.helpButtons(doc)
			ui.Spacer()
			if a.state.ActiveSpace() != nil {
				a.button("help-ask", i18n.T("继续问助手"), sbtnGhost, false).OnClick(func() {
					a.askForHelp(doc.Title)
				})
			}
		})
	})
}
