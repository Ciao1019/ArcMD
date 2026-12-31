// Package help provides ArcMD's bundled user manual. Paths are opaque keys
// in an immutable catalog, never resolved against the user's space or disk.
package help

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	arcmd "github.com/Ciao1019/ArcMD"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/update"
)

//go:embed articles/*/*.md
var articles embed.FS

const Prefix = "help://"

type Category string

const (
	Guide           Category = "guide"
	Troubleshooting Category = "troubleshooting"
	Tips            Category = "tips"
	Releases        Category = "releases"
)

// The same stable IDs are used in all locales and by the
// desktop's allowlist of navigation buttons. Synonyms include symptoms people
// type before they know the name of the feature.
type topic struct {
	id       string
	category Category
	aliases  string
}

var topics = []topic{
	{"start", Guide, "入门 上手 新手 教程 怎么开始 使用说明 使用手册 如何開始 入門指南 getting-started 开始使用 刚安装完 剛安裝好 第一次 新建笔记 新建文档 创建笔记 创建文档 记录笔记 写笔记 新增文件 新增筆記 建立筆記 建立文件 create-note create-document start-note write-note get-started 入門 教學 初次使用 tour beginner"},
	{"install", Guide, "安装包 下载安装 安装软件 安装arcmd 下载arcmd 处理器要求 系统要求 安裝套件 系統需求 處理器 desktop-installer download-arcmd install-arcmd gtk macos-13 arm64 appimage"},
	{"settings", Guide, "偏好设置 打开设置 设置在哪 设置在哪里 设置入口 配置文件夹 设置目录 设定在哪 偏好設定 開啟設定 設定在哪 設定檔 preferences open-settings where-are-settings settings config-folder configuration-folder"},
	{"spaces", Guide, "空间 新建空间 空间改名 重命名空间 移除空间 删除空间 重新命名空間 移除空間 刪除空間 rename-space delete-space remove-space create-space add-space new-space 作为空间 作為空間 打开文件夹 開啟資料夾 工作区 空間 文件夹 存在哪里 文件位置 保存在哪 保存路径 存到哪 放在哪个目录 本地文件 外部文件 本機檔案 外部檔案 local-file external-file 資料夾 存放位置 工作區 space spaces workspace folder location stored notes-saved notes-stored"},
	{"sidebar", Guide, "侧边栏 侧栏 收藏 置顶 側邊欄 側欄 置頂 sidebar favorites favourites pins pin"},
	{"files", Guide, "新建文件夹 创建文件夹 重命名 改名 创建副本 复制笔记 复制文档 移动笔记 移动文档 移到空间 移到文件夹 删除文档 删除笔记 删除文件 删除文件夹 新增資料夾 建立資料夾 重新命名 建立副本 複製筆記 移動筆記 移到空間 移到資料夾 刪除筆記 刪除文件 刪除資料夾 rename duplicate new-folder create-folder copy-note copy-document copy-file move-note move-document move-file move-folder delete-note delete-file delete-folder delete-document"},
	{"tabs", Guide, "顶部标签栏 标签栏 顶部标签页 收起时自动弹出 侧边栏自动弹出 自动弹出侧边栏 頂部標籤列 頂部分頁列 側邊欄自動彈出 top-tabs top-tab-bar sidebar-peek"},
	{"navigation", Guide, "命令栏 命令面板 快捷键 搜索 全文检索 搜不到 命令列 快速鍵 搜尋 全文檢索 shortcut shortcuts hotkeys command-bar search"},
	{"editing", Guide, "富文本 斜杠菜单 斜杠 段落 标题 加粗 颜色 高亮 折叠 内容块 富文字 斜線選單 標題 摺疊 slash formatting headings bold highlight"},
	{"writing", Guide, "小海狸 海狸 伙伴 宠物 寫作習慣 夥伴 寵物 打字机 打字機 自动配对 自動配對 自动补全括号 默认标题 默认一级标题 默认使用一级标题 预设标题 預設標題 一階標題 淡化其他段落 beaver typewriter pet auto-pairing auto-pair default-heading"},
	{"tasks", Guide, "待办 待办事项 任务列表 任务清单 复选框 勾选框 待辦 核取方塊 任務清單 todo checkbox checkboxes checklist task-list tasks"},
	{"links", Guide, "双链 双向链接 反向链接 标签 双向连接 内链 嵌入章节 雙鏈 雙向連結 反向連結 標籤 wikilink wikilinks backlinks tags embeds"},
	{"source", Guide, "源码 源代码 分屏 分栏 预览 左右对照 原始碼 分割畫面 分欄 預覽 split preview source"},
	{"appearance", Guide, "主题 外观 深色 暗色 暗黑模式 夜间模式 黑夜模式 夜晚模式 夜間模式 字体 字号 调宽 纸面 目录 小地图 专注模式 全宽 工具栏 佈景主題 外觀 字型 字級 目錄 小地圖 專注模式 工具列 appearance theme dark font fonts zoom outline minimap focus toolbar"},
	{"images", Guide, "插入图片 添加图片 粘贴截图 插图 截图 图片批注 附件目录 裁剪 旋转 插入圖片 貼上截圖 附件目錄 裁切 image images insert-image add-image attachments assets screenshot crop rotate"},
	{"language", Guide, "界面语言 切换语言 显示语言 改语言 中文 英文 简体 繁体 助手字号 介面語言 切換語言 語言 繁體 簡體 助手字型大小 language languages english chinese assistant-font"},
	{"metadata", Guide, "元数据 文档属性 标题编号 列表编号 字数统计 字数目标 字数 后设资料 後設資料 文件屬性 標題編號 字數目標 字數 yaml frontmatter metadata numbering word-count word-goal"},
	{"replace", Guide, "查找和替换 批量替换 替换文字 全部替换 查找替换 替换错了 尋找和取代 批次取代 取代文字 全部取代 replace replacement find-and-replace"},
	{"clipboard", Guide, "复制为纯文本 纯文本 粘贴代码 粘贴格式 复制格式 粘贴富文本 保留格式 代码缩进 複製為純文字 純文字 貼上程式碼 貼上格式 貼上富文字 縮排 clipboard plain-text paste-code indentation"},
	{"tables", Guide, "表格 合并单元格 拆分单元格 合併儲存格 單元格 table tables cells"},
	{"database", Guide, "数据库 多维表格 看板 日历 甘特 属性 关联 汇总 資料庫 看板 行事曆 屬性 關聯 database databases kanban calendar rollup formula"},
	{"whiteboard", Guide, "白板 画布 手绘 畫布 手繪 whiteboard excalidraw"},
	{"diagrams", Guide, "思维导图 流程图 时序图 图表 心智圖 思維導圖 流程圖 循序圖 mermaid mindmap flowchart diagram diagrams"},
	{"code", Guide, "代码块 代码高亮 代码换行 自动换行 自動換行 公式 数学 行内计算 程式碼 程式碼區塊 數學 latex tex equation math code-block code-wrap"},
	{"reading", Guide, "阅读器 电子书 摘录 知识卡片 閱讀器 電子書 摘錄 知識卡片 pdf epub html reader cards highlights"},
	{"comments", Guide, "批注 评论 书签 註解 評論 書籤 comment comments bookmark bookmarks"},
	{"export", Guide, "导出 打印 分享 转成 另存为 转为pdf 导出成 导出为 导出长图 匯出 列印 轉成 export exporting print docx word mdz mdzip"},
	{"import", Guide, "导入 迁移 网页剪藏 剪藏 导入文件夹 匯入 移轉 網頁剪藏 import migrate notion obsidian csv clipper"},
	{"capabilities", Guide, "你能做什么 你可以做什么 你能干嘛 助手能做什么 你是谁 你是誰 你是什么 你是什麼 只读问答 仅问答有什么区别 离线帮助 离线使用 没有网络 不联网 没有密钥 没有api 没有-api 没有配置模型 未配置模型 没有设置密钥 有网吗 你能做什麼 你可以做什麼 離線使用 離線說明 沒有網路 沒有金鑰 沒有-api 沒有api no-api-key don't-have-a-model don't-have-an-api-key without-a-key who-are-you what-can-you-do what-can-the-assistant-do offline without-a-model without-an-api-key"},
	{"assistant", Guide, "助手 问答 帮助中心 支持ai 支持-ai 支援ai 支援-ai 內建說明 說明中心 仅问答 发送给模型 笔记隐私 写入前询问 自动写入 历史对话 选区 写入权限 隐私 助理 問答 僅問答 歷史對話 隱私 assistant privacy permissions use-ai use-the-ai help-center"},
	{"model", Guide, "模型 配置ai 配置-ai 设置ai 设置-ai 設定ai 設定-ai 配置助手 设置助手 設定助手 configure-ai set-up-ai ai-settings 配置模型 设置模型 接入模型 本地模型 本机模型 本機模型 服务地址 密钥 金钥 金鑰 設定模型 服務位址 api-key local-model ollama apikey base-url openai anthropic deepseek model models"},
	{"acp", Guide, "本地代理 本地智能体 本地智能體 acp codex claude-code coding-agent npx"},
	{"plugins", Guide, "插件 插件市场 图床 外掛 圖床 plugin plugins marketplace"},
	{"cloud", Guide, "云端同步 云同步 同步 多端同步 跨设备 雲端同步 雲同步 同步設定 cloud sync syncing webdav s3"},
	{"git", Guide, "版本控制 仓库 提交 推送 拉取 分支 git同步 git-sync git-push git-pull 检查点 儲存庫 版本庫 檢查點 git github commit push pull branch"},
	{"cli", Guide, "命令行 终端 脚本 命令列工具 終端機 腳本 cli mcp terminal"},
	{"recovery", Troubleshooting, "误删 删了 删除了 删除的 删掉了 不见了 消失了 弄丢了 找回 恢复笔记 恢复整篇 恢复昨天 恢复内容 文字被删 刪掉了 找回笔记 回收站 最近删除 废纸篓 丢了 丢失 没了 误删除 撤销 重做 復原操作 誤刪 刪了 刪除的 不見了 遺失 最近刪除 垃圾桶 資源回收筒 recover recovery undelete deleted trash recycle-bin lost disappeared missing-note missing-notes undo redo"},
	{"history", Troubleshooting, "版本历史 历史版本 恢复旧版本 恢复上一版 里程碑 旧版本 回退 被覆盖 覆盖了 版本歷史 歷史版本 舊版本 覆蓋 version-history milestone snapshots overwritten"},
	{"saving", Troubleshooting, "只读 锁定 解锁 写不了 不能编辑 无法编辑 无法保存 保存失败 自动保存 手动保存 立即保存 保存笔记 保存文件 保存文档 怎么保存 如何保存 忘记保存 儲存筆記 儲存文件 儲存檔案 手動儲存 立即儲存 save-note save-document save-file save-now 外部修改 文件在别处 唯讀 鎖定 解鎖 無法編輯 儲存失敗 自動儲存 read-only readonly locked unlock autosave auto-save save-failed can't-edit cannot-edit unable-to-edit can't-save unable-to-save"},
	{"pictures", Troubleshooting, "图片不显示 图片打不开 图片丢失 图片路径 图片加载 裂图 图片挂了 附件丢失 图片显示不出来 圖片不顯示 破圖 圖片路徑 附件遺失 broken-image missing-image missing-images images-missing image-not-showing"},
	{"sync-errors", Troubleshooting, "同步失败 同步不了 同步报错 同步不上 同步冲突 同步出错 两台电脑都改 两边都修改 同一份文件怎麼合併 兩臺電腦都改 兩台電腦都改 兩邊都修改 同步不成功 没有同步 不同步 冲突 合并冲突 同步失敗 衝突 sync-failed sync-conflict sync-error sync-isn't-working sync-not-working sync-fails conflicts"},
	{"model-errors", Troubleshooting, "模型报错 助手连不上 助手没反应 助手不回复 助手没回复 助手没响应 助手沒有回應 没有设置模型 还没有设置模型 还没有设置api 无法连接 连接失败 还没有设置 超时 模型列表 认证失败 请求失败 無法連線 連線失敗 逾時 401 403 404 429 timeout unauthorized rate-limit"},
	{"accounts", Troubleshooting, "账号 账户 登录 登陆 注册账号 需要注册 注册吗 註冊帳號 需要登录 无法登录 登录失败 登入失敗 帳號 帳戶 登入 註冊 需要登入 無法登入 account registration register sign-in log-in login sign-up"},
	{"keyboard", Troubleshooting, "快捷键失效 快捷键冲突 快捷键不生效 按键冲突 快捷键没反应 快速鍵失效 快速鍵衝突 快速鍵無效 快捷键不管用 f1 hotkey-conflict shortcut-conflict shortcut-not-working"},
	{"support", Troubleshooting, "反馈问题 反馈 报告问题 联系开发者 联系客服 报错怎么办 白屏 黑屏 啟動白畫面 聯絡開發者 聯絡客服 启动失败 闪退 崩溃 卡死 软件打不开 本机状态 本机诊断 诊断 无响应 回報問題 回報 啟動失敗 閃退 當機 本機狀態 診斷 crash crashes crashing frozen startup diagnostics report-bug report-an-issue report-a-bug bug-report contact-support touch-with-support feedback"},
	{"daily", Tips, "今日笔记 每日笔记 日记 模板 範本 今日筆記 每日筆記 日記 daily templates template journal"},
	{"knowledge", Tips, "知识库 知识管理 读书笔记 卡片笔记 知識庫 知識管理 讀書筆記 knowledge-base pkm"},
	{"projects", Tips, "项目管理 项目计划 管理待办 周报 專案管理 專案計畫 週報 project-management weekly-review"},
	{"backup", Tips, "备份 防止笔记丢失 避免笔记丢失 备份空间 备份整个空间 换电脑 数据迁移 搬家 備份 換電腦 backup backups"},
	{"updates", Releases, "更新日志 更新记录 版本号 当前版本 目前版本 版本號 升级 检查更新 更新失敗 更新日誌 更新紀錄 升級 檢查更新 current-version what-version version-number update upgrade releases changelog"},
}

// Article and Section are immutable. Line numbers are one-based and include
// blank Markdown lines, just like citations in a space.
type Article struct {
	ID, Path, Title string
	Category        Category
	Sections        []Section
	lines           []string
}

type Section struct {
	Heading, Text string
	From, To      int
}

func (a *Article) LineCount() int { return len(a.lines) }

func (a *Article) Range(from, to int) bool {
	return a != nil && from >= 1 && to >= from && to <= len(a.lines)
}

func (a *Article) SectionAt(line int) Section {
	if !a.Range(line, line) {
		return Section{}
	}
	for _, section := range a.Sections {
		if section.To >= line {
			return section
		}
	}
	return Section{}
}

func (a *Article) Excerpt(from, to int) string {
	if !a.Range(from, to) {
		return ""
	}
	var parts []string
	for _, line := range a.lines[from-1 : to] {
		if line != "" && !strings.HasPrefix(line, "#") {
			parts = append(parts, line)
		}
	}
	if len(parts) == 0 {
		return a.SectionAt(from).Text
	}
	return strings.Join(parts, " ")
}

// ReadPage returns complete numbered lines up to both limits, with the
// last delivered line for a subsequent read. Single long lines are clipped
// on rune boundaries so malformed or unusually long release notes cannot
// consume the model's entire context.
func (a *Article) ReadPage(from, to, maxBytes int) (string, int) {
	if !a.Range(from, to) || maxBytes < 16 {
		return "", 0
	}
	var b strings.Builder
	for n := from; n <= to; n++ {
		line := fmt.Sprintf("%d→%s\n", n, a.lines[n-1])
		if b.Len()+len(line) > maxBytes {
			if n > from {
				return b.String(), n - 1
			}
			return Clip(line, maxBytes-1) + "\n", n
		}
		b.WriteString(line)
	}
	return b.String(), to
}

// Clip bounds a display string or a model excerpt without splitting UTF-8.
func Clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	if limit < len("…") {
		return ""
	}
	end := limit - len("…")
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…"
}

func parseArticle(id, path string, kind Category, md string) *Article {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(md, "\r\n", "\n")), "\n")
	a := &Article{ID: id, Path: path, Category: kind, Title: strings.TrimPrefix(lines[0], "# "), lines: lines}
	for i := 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			a.Sections = append(a.Sections, Section{Heading: strings.TrimPrefix(lines[i], "## "), From: i + 1, To: i + 1})
		} else if lines[i] != "" && len(a.Sections) > 0 {
			sec := &a.Sections[len(a.Sections)-1]
			if sec.Text != "" {
				sec.Text += "\n\n"
			}
			sec.Text += lines[i]
			sec.To = i + 1
		}
	}
	return a
}

type library struct {
	paths         map[string]*Article
	titleLanguage map[string]string
	guides        map[string][]*Article
	search        []entry
}

var catalog = sync.OnceValue(func() library {
	lib := library{
		paths:         map[string]*Article{},
		titleLanguage: map[string]string{},
		guides:        map[string][]*Article{},
	}
	for _, t := range topics {
		e := entry{aliases: keywords(t.aliases)}
		for i, line := range sectionCues[t.id] {
			e.cues[i] = keywords(line)
		}
		for _, lang := range i18n.Languages {
			data, err := articles.ReadFile("articles/" + lang + "/" + t.id + ".md")
			if err != nil {
				panic("incomplete embedded ArcMD manual: " + err.Error())
			}
			a := parseArticle(t.id, Prefix+lang+"/"+t.id, t.category, i18n.Keys(string(data)))
			lib.paths[a.Path] = a
			// Titles can be pasted into the CLI or supplied by Ask Assistant.
			// A title shared by multiple languages is ambiguous.
			title := strings.ToLower(a.Title)
			if prev, exists := lib.titleLanguage[title]; exists && prev != lang {
				lib.titleLanguage[title] = ""
			} else {
				lib.titleLanguage[title] = lang
			}
			lib.guides[lang] = append(lib.guides[lang], a)
			e.add(lang, a)
		}
		lib.search = append(lib.search, e)
	}
	return lib
})

// List returns the manual in reading order, without historical release notes.
func List(lang string) []*Article {
	pages := catalog().guides[lang]
	if len(pages) == 0 {
		pages = catalog().guides["zh-Hans"]
	}
	return slices.Clone(pages)
}

func Lookup(path string) *Article {
	if !strings.HasPrefix(path, Prefix) {
		return nil
	}
	if strings.HasPrefix(path, Prefix+"release/") {
		return changes().byPath[path]
	}
	return catalog().paths[path]
}

// ReleaseNotes lists bundled versions, newest first. Full historical notes
// appear only when the reader explicitly browses releases.
func ReleaseNotes() []*Article { return slices.Clone(changes().order) }

// Release notes are derived lazily from the same changelog as the update
// window. They are intentionally separate from current how-to instructions.
type archive struct {
	byPath map[string]*Article
	order  []*Article
}

var changes = sync.OnceValue(func() archive {
	out := archive{byPath: map[string]*Article{}}
	for _, r := range update.ParseChangelog(arcmd.Changelog) {
		title := "ArcMD " + r.Version
		a := &Article{ID: "release", Path: Prefix + "release/" + r.Version, Title: title, Category: Releases, lines: []string{"# " + title}}
		// Give each paragraph its own target so citation navigation can
		// scroll to a change deep inside the notes.
		for _, line := range update.Lines(r.Notes) {
			if line == "" {
				continue
			}
			a.lines = append(a.lines, "", line)
			n := len(a.lines)
			a.Sections = append(a.Sections, Section{Heading: title, Text: line, From: n, To: n})
		}
		if len(a.Sections) == 0 {
			continue
		}
		out.byPath[a.Path] = a
		out.order = append(out.order, a)
	}
	return out
})
