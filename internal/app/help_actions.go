package app

import (
	"runtime"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Only the application maps a verified article ID to a navigation target.
// A model cannot specify a command, file, URL or mutation through a button.
func (a *App) helpButtons(article *help.Article) {
	add := func(key, label string, run func()) {
		a.button("help-go-"+key, i18n.T(label), sbtnSecondary, false).OnClick(func() {
			a.qa.help.open = false
			run()
			a.modelChanged()
		})
	}
	settings := func(tab, label string) { add(tab, label, func() { a.openSettings(tab) }) }
	if query := a.helpCommandQuery(article.ID); query != "" {
		add("commands", "查看相关命令", func() {
			// The active document may have changed since this answer first
			// appeared. Resolve the command again, never execute it directly.
			query := a.helpCommandQuery(article.ID)
			if query == "" {
				a.openHelpCitation(agent.Citation{Path: article.Path, From: 1, To: 1})
				return
			}
			a.openPaletteWithQuery(commandPrefix + query)
		})
	}
	versions := func() {
		if d := a.doc; d != nil && d.loadErr == nil && !d.isBook() && !d.isPDF() && !d.isMDZ() {
			add("versions", "查看版本历史", a.openVersions)
		}
	}
	switch article.ID {
	case "files":
		add("trash", "打开最近删除", a.openTrash)
	case "recovery":
		add("trash", "打开最近删除", a.openTrash)
		versions()
	case "history":
		versions()
	case "settings", "writing", "tabs":
		settings(tabGeneral, "通用设置")
	case "saving":
		settings(tabGeneral, "通用设置")
		versions()
	case "model", "model-errors", "assistant", "acp", "capabilities", "accounts":
		settings(tabAI, "AI 问答设置")
	case "plugins":
		add("plugins", "打开插件", a.openPlugins)
	case "sync-errors", "cloud":
		if !a.cfg.Phone && a.state.ActiveSpace() != nil {
			add("cloud", "查看变更和冲突", a.openCloudPanel)
		}
		add("plugins", "打开插件", a.openPlugins)
	case "git":
		if a.state.ActiveSpace() != nil && !a.state.ActiveSpace().IsExternal() {
			add("git", "版本控制", a.openGitPanel)
		}
		settings(tabSpaces, "空间设置")
	case "spaces", "backup", "images":
		settings(tabSpaces, "空间设置")
	case "pictures":
		add("trash", "打开最近删除", a.openTrash)
	case "appearance", "sidebar", "language":
		if article.ID == "appearance" && a.state.ActiveSpace() != nil {
			add("theme", "编辑主题颜色…", func() {
				if sp := a.state.ActiveSpace(); sp != nil {
					a.editSpace(sp)
				}
			})
		}
		settings(tabAppearance, "外观设置…")
	case "start":
		add("tour", "新手教程", a.startTour)
		settings(tabShortcuts, "键盘快捷键")
	case "navigation", "keyboard":
		settings(tabShortcuts, "键盘快捷键")
		add("palette", "命令栏", a.openPalette)
	case "updates", "release":
		ver := Version
		if article.ID == "release" {
			ver = strings.TrimPrefix(article.Path, help.Prefix+"release/")
		}
		add("changelog", "查看更新日志", func() { a.openWhatsNew(ver) })
	case "support":
		settings(tabGeneral, "通用设置")
	case "cli":
		settings(tabAI, "AI 问答设置")
	}
}

// Match the command palette's document and space restrictions without
// enumerating documents, templates or plugin commands just to render help.
func (a *App) helpCommandQuery(id string) string {
	sp := a.state.ActiveSpace()
	if sp == nil {
		return ""
	}
	switch id {
	case "replace":
		return i18n.T("查找和替换")
	case "comments":
		return i18n.T("书签")
	case "knowledge", "reading":
		return i18n.T("知识卡片库…")
	}
	if !sp.IsExternal() {
		switch id {
		case "files":
			return i18n.T("新建文件夹")
		case "import":
			return i18n.T("导入")
		case "daily":
			return i18n.T("今日笔记")
		case "projects", "database":
			return i18n.T("新建数据库")
		case "whiteboard":
			return i18n.T("新建白板")
		}
	}
	d := a.doc
	if d == nil || d.loadErr != nil || d.isPDF() || d.isBook() || d.isMDZ() {
		return ""
	}
	if id == "export" {
		return i18n.T("导出")
	}
	if d.isWhiteboard() || d.isDatabase() || d.ed == nil {
		return ""
	}
	if id == "source" {
		return i18n.T("源码")
	}
	if d.source || d.ed.ReadOnly || a.coverFor(d) != nil {
		return ""
	}
	switch id {
	case "metadata":
		return i18n.T("元数据")
	case "diagrams", "editing", "code":
		return i18n.T("插入")
	case "tasks":
		return i18n.T("任务列表")
	case "tables":
		return i18n.T("插入表格")
	case "links":
		return i18n.T("插入双链…")
	}
	return ""
}

func (t *qaTurn) citedHelp() *help.Article {
	for _, ref := range t.view.refs {
		if strings.HasPrefix(ref.cite.Path, help.Prefix) {
			if a := help.Lookup(ref.cite.Path); a != nil {
				return a
			}
		}
	}
	return nil
}

func (a *App) qaHelpActions(turn *qaTurn) {
	article := turn.citedHelp()
	if article == nil && turn.helpQuery != "" {
		if hits := help.Search(turn.helpQuery, i18n.Language(), 1); len(hits) > 0 {
			article = hits[0].Article
		}
	}
	ui.Column().Key("help-actions").Style(s.Gap(7)).Children(func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Icon(iconBookOpen).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			label := i18n.T("相关帮助")
			if turn.localHelp {
				label = i18n.T("来自离线帮助")
			}
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			if article != nil {
				a.helpButtons(article)
			}
			// The standalone reader already offers checks in its header.
			if article == nil || offersHelpChecks(article.ID) {
				a.button("qa-checks", i18n.T("检查本机状态"), sbtnSecondary, false).OnClick(a.openHelpChecks)
			}
			label := i18n.T("查看帮助原文")
			if article == nil {
				label = i18n.T("浏览全部帮助")
			}
			a.button("qa-open-help", label, sbtnGhost, false).OnClick(func() {
				if article == nil {
					a.openHelp("")
					return
				}
				for _, ref := range turn.view.refs {
					if ref.cite.Path == article.Path {
						a.openHelpCitation(ref.cite)
						return
					}
				}
				a.openHelpCitation(agent.Citation{Path: article.Path, From: 1, To: 1})
			})
		})
	})
}

func offersHelpChecks(id string) bool {
	switch id {
	case "model-errors", "acp", "accounts", "install", "support":
		return true
	}
	return false
}

type helpCheck struct {
	title, detail string
	attention     bool
	page          string
}

// Diagnostics are user-initiated, read-only and displayed locally. Expose
// categorical states only, never a path, credential, endpoint or note text.
func (a *App) helpChecks() []helpCheck {
	var out []helpCheck
	add := func(title, detail string, attention bool, page string) {
		out = append(out, helpCheck{i18n.T(title), i18n.T(detail), attention, page})
	}
	backend, guide := "API", "model-errors"
	if a.isACPBackend() {
		backend, guide = "ACP", "acp"
	}
	if err := a.qaReady(); err != nil {
		reason := err.Error()
		if backend == "API" && a.qa.keyErr != nil {
			reason = i18n.T("无法读取已存储的密钥")
		}
		add(i18n.T("助手")+" · "+backend, reason, true, guide)
	} else {
		add(i18n.T("助手")+" · "+backend, "基本配置完整，尚未测试连接", false, guide)
	}
	if d := a.doc; d != nil {
		switch {
		case d.loadErr != nil:
			add("当前文档", "文档未能加载，请检查文件位置和读取权限", true, "saving")
		case d.isPDF() || d.isBook():
			add("当前文档", "此格式使用只读阅读器", false, "reading")
		case d.isMDZ() && (d.mdz == nil || !d.mdz.writable):
			add("当前文档", "此格式使用只读阅读器", false, "export")
		case d.locked():
			add("当前文档", "文档已锁定，解锁后才能修改", true, "saving")
		default:
			add("当前文档", "文档未锁定", false, "saving")
		}
	}
	if a.autosaveEnabled() {
		add("自动保存", "已开启", false, "saving")
	} else {
		add("自动保存", "已关闭，请手动保存修改", true, "saving")
	}
	sp := a.state.ActiveSpace()
	switch {
	case sp == nil || sp.IsExternal():
		add("云端同步", "需要使用普通空间", false, "spaces")
	case a.findInstalledPlugin(cloudSyncPluginID) == nil:
		add("云端同步", "未安装云端同步插件", false, "cloud")
	case a.cloudPlugin() == nil:
		add("云端同步", "云端同步插件未启用", false, "cloud")
	case !a.cloudSyncs(sp.ID):
		add("云端同步", "当前空间未加入同步", false, "cloud")
	default:
		add("云端同步", "当前空间已加入同步，尚未测试连接", false, "sync-errors")
	}
	return out
}

func (a *App) helpDiagnostics(t *ui.Theme) {
	h, c := &a.qa.help, ui.Current()
	platform := runtime.GOOS
	switch platform {
	case "darwin":
		platform = "macOS"
	case "windows":
		platform = "Windows"
	case "linux":
		platform = "Linux"
	}
	header := "ArcMD " + Version + " · " + platform + " / " + runtime.GOARCH
	checks := a.helpChecks()
	uiscroll.Wrap("help-diagnostics", uiscroll.Options{Vertical: true}, []s.Attr{s.Grow(1), s.MinHeight(0)}, []s.Attr{s.Gap(12)}, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Text(header).Style(s.FontSize(14), s.FontWeight(600), s.Grow(1)).Selectable()
			// Use exactly the snapshot the user reviewed, even when a setting
			// changes after opening this page. No logs or raw errors are copied.
			a.button("help-copy", i18n.T("复制排查信息"), sbtnSecondary, false).OnClick(func() {
				var b strings.Builder
				b.WriteString(header)
				for _, check := range checks {
					b.WriteString("\n" + check.title + " · " + check.detail)
				}
				c.WriteClipboardThen(b.String(), func(err error) {
					if err != nil {
						a.notify("无法写入剪贴板，请手动复制。")
						return
					}
					a.notify("已复制排查信息")
				})
			})
		})
		ui.Text(i18n.T("仅检查本机设置，不读取笔记正文、不连接服务，结果不会发送给模型。")).Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(t.TextMuted))
		for _, check := range checks {
			ui.Row().Key(check.title).Style(s.Gap(9), s.Padding(12), s.Align(s.Center), s.Radius(a.uiRadius(10)), s.Background(t.Text.Alpha(.045))).Children(func() {
				icon, ink := iconEye, t.TextMuted
				if check.attention {
					icon, ink = iconAlert, t.Danger
				}
				ui.Icon(icon).Style(s.FontSize(15), s.TextColor(ink), s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(check.title).Style(s.FontSize(13.5), s.FontWeight(600))
					ui.Text(check.detail).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(t.TextMuted)).Selectable()
				})
				a.button("check-"+check.page, i18n.T("查看指南"), sbtnSecondary, false).Label(check.title + " · " + i18n.T("查看指南")).OnClick(func() {
					h.checks = false
					a.openHelpCitation(agent.Citation{Path: help.Prefix + i18n.Language() + "/" + check.page, From: 1, To: 1})
				})
			})
		}
	})
}
