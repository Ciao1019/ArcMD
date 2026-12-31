package help

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/pinyin"
)

// Match is the strongest section of a distinct article, in the reader's
// locale even when another language supplied the best keyword match.
type Match struct {
	Article *Article
	Section Section
	score   int
}

type entry struct {
	aliases          []string
	cues             [3][]string
	pages            map[string]*Article
	title            string
	headings, bodies []string
}

func (e *entry) add(lang string, a *Article) {
	if e.pages == nil {
		e.pages = map[string]*Article{}
	}
	e.pages[lang] = a
	e.title += " " + normalize(a.Title) + " "
	for i, s := range a.Sections {
		if len(e.headings) <= i {
			e.headings = append(e.headings, "")
			e.bodies = append(e.bodies, "")
		}
		e.headings[i] += " " + normalize(s.Heading) + " "
		e.bodies[i] += " " + normalize(s.Text) + " "
	}
}

var releaseRE = regexp.MustCompile(`\b[vV]?([0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?)\b`)

// Multi-word aliases are written with hyphens in the topic table.
func keywords(text string) []string {
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = normalize(w)
	}
	return words
}

var separators = strings.NewReplacer("’", "'", "‑", " ", "-", " ", "_", " ")

func normalize(s string) string {
	return separators.Replace(strings.ToLower(s))
}

func limited(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 256 {
		n := 0
		for i := range s {
			if n >= 256 {
				s = s[:i]
				break
			}
			n++
		}
	}
	return strings.ToLower(s)
}

func containsAny(text string, parts ...string) bool {
	for _, s := range parts {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// Short overlapping Han terms let a full question match a heading without a
// dictionary. English words are matched with boundaries (e.g. "ai" vs "mail").
func tokens(q string) []string {
	var out []string
	var run []rune
	var han bool
	add := func(s string) {
		switch s {
		case "arcmd", "a", "an", "i", "my", "in", "do", "is", "can", "how", "what", "where", "why", "to", "it", "on", "for", "the", "of",
			"and", "with", "use", "using", "are", "you", "your", "help", "please", "this", "me", "does", "get", "from", "have", "about",
			"not", "or", "at", "if", "support", "find", "am", "set", "up", "note", "notes", "document", "documents",
			"怎么", "怎样", "什么", "如何", "哪里", "为什么", "为何", "请问", "可以", "我的", "这个", "一下",
			"么办", "请教", "要怎", "为什", "么样", "麼辦", "為什", "麼樣", "使用", "一个", "在哪", "能否",
			"文档", "笔记", "怎麼", "怎樣", "什麼", "哪裡", "為什麼", "為何", "請問", "這個", "一個", "文件",
			"筆記":
			return
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	flush := func() {
		if len(run) == 0 {
			return
		}
		if han {
			if len(run) == 1 && len(q) == len(string(run)) {
				add(string(run))
			}
			for i := range len(run) - 1 {
				add(string(run[i : i+2]))
			}
		} else {
			add(string(run))
		}
		run = run[:0]
	}
	for _, r := range q {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		h := unicode.Is(unicode.Han, r)
		if h != han {
			flush()
			han = h
		}
		run = append(run, r)
	}
	flush()
	return out
}

func hasTerm(s, term string) bool {
	if term == "" {
		return false
	}
	if term[0] >= utf8.RuneSelf {
		return strings.Contains(s, term)
	}
	isWord := func(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }
	for {
		i := strings.Index(s, term)
		if i < 0 {
			return false
		}
		j := i + len(term)
		if (i == 0 || !isWord(s[i-1])) && (j == len(s) || !isWord(s[j])) {
			return true
		}
		s = s[j:]
	}
}

// Section cues distinguish common branches within a topic, for example
// recovering the whole file vs. restoring just a paragraph. They only
// participate once the article matches, so "another device" cannot by
// itself route a question to cloud sync.
var sectionCues = map[string][3]string{
	"install":      {"安装包 下载 安裝套件 下載 installer download", "要求 芯片 系统 系統 處理器 arm64 intel gtk appimage linux macos windows requirements", "已有 打开 現有 開啟 existing"},
	"settings":     {"打开 在哪 入口 開啟 open preferences", "空间 空間 助手 space assistant", "配置 文件夹 設定檔 資料夾 configuration folder"},
	"writing":      {"伙伴 宠物 海狸 夥伴 寵物 beaver pet", "打字机 段落 淡化 滚动 捲動 打字機 typewriter dim", "标题 标点 配对 標題 配對 heading pairing brackets"},
	"tabs":         {"顶部 开启 頂部 開啟 top tabs", "悬停 边缘 停留 邊緣 peek", "不要 不想 关闭自动 關閉自動 disable"},
	"tasks":        {"复选框 新建 插入 核取方塊 checkbox create", "助手 所有 整理 查找 跨文档 跨文件 review across", "截止 日期 进度 負責人 進度 due progress"},
	"capabilities": {"做什么 干嘛 做什麼 what-can", "网络 离线 密钥 網路 離線 金鑰 offline without", "区别 权限 仅问答 差別 僅問答 difference read-only"},
	"language":     {"语言 中文 英文 語言 language english chinese", "字号 字型 字級 字号 font size", "翻译 翻譯 translate"},
	"metadata":     {"元数据 後設資料 yaml frontmatter metadata", "编号 編號 numbering", "字数 字數 word"},
	"clipboard":    {"网页 富文本 網頁 formatted", "纯文本 純文字 plain", "代码 缩进 程式碼 縮排 indentation code"},
	"replace":      {"当前 目前 current", "批量 批次 多篇 所有 空间 all multiple batch", "错了 撤销 錯了 復原 undo"},
	"keyboard":     {"命令 command", "冲突 失效 衝突 無效 conflict binding", "f1 fn"},
	"support":      {"启动 闪退 卡住 崩溃 啟動 閃退 當機 crash startup", "状态 诊断 狀態 診斷 diagnostics", "反馈 报告 回報 feedback report"},
	"start":        {"新建 新增 第一 初次 create first", "命令 入口 command", "教程 教學 tour"},
	"spaces":       {"保存 存放 存在 文件位置 stored saved location", "作为空 作為空 打开文件夹 開啟資料夾 new-space add create", "移除 外部 external remove"},
	"sidebar":      {"收起 隐藏 不见 隱藏 不見 sidebar-missing", "区别 收藏 置顶 區別 置頂 favorites pin", "移动 批量 移動 move"},
	"navigation":   {"正文 全文 所有 search-all", "快捷键 快速鍵 shortcut hotkey", "搜索不到 搜不到 找不到 搜尋不到 no-results"},
	"source":       {"源码 原始碼 source", "分栏 对照 预览 分欄 預覽 preview", "分屏 两篇 两个文档 兩篇 分割畫面 two-documents two-notes"},
	"appearance":   {"模式 深色 暗黑 主题 佈景 dark theme", "字体 字号 字型 字級 宽度 zoom font fonts", "目录 专注 目錄 專注 outline minimap focus"},
	"images":       {"粘贴 插入 貼上 insert paste", "目录 文件夹 目錄 資料夾 assets folder", "裁剪 批注 旋转 裁切 註解 crop rotate"},
	"database":     {"创建数据库 新建数据库 新增資料庫 new-database", "看板 甘特 日历 行事曆 视图 檢視 kanban calendar board", "不见了 是空的 空白 空的 不見了 empty missing"},
	"whiteboard":   {"新建 插入 新增 create embed", "找不到 只读 唯讀 fit locked", "导出 匯出 png svg export"},
	"diagrams":     {"展开 文档 文章 展開 文件 document", "插入 时序 流程 循序 insert flowchart", "失败 不显示 报错 失敗 不顯示 error render"},
	"code":         {"高亮 insert-code", "换行 換行 wrap wrapping", "公式 数学 數學 formula latex"},
	"reading":      {"查找 旋转 尋找 rotate", "编辑 摘录 編輯 摘錄 edit convert", "打不开 不显示 打不開 無法預覽 drm scanned"},
	"comments":     {"书签 書籤 bookmark", "加批注 添加批注 新增註解 selection", "未保存 恢复 未儲存 復原 pending"},
	"export":       {"pdf word docx 打印 列印 print", "图片 附件 圖片 mdz mdzip markdown", "找不到 失败 失敗 missing fails failed"},
	"import":       {"文件夹 迁移 資料夾 markdown obsidian", "notion csv", "网页 剪藏 網頁 clipper"},
	"assistant":    {"怎么问 查帮助 查說明 help", "隐私 发给 发送给 隱私 傳送 privacy send", "写入 权限 修改 寫入 權限 permissions write"},
	"model":        {"api-key 密钥 金鑰 地址 base-url", "获取 列表 协议 取得 清單 protocol", "本机 本地 本機 local ollama"},
	"acp":          {"接入 连接 串接 connect", "失败 启动 找不到 失敗 啟動 failed missing", "权限 權限 permissions"},
	"plugins":      {"安装 下载 市场 安裝 下載 install download", "设置 配置 設定 settings", "失败 没有出现 失敗 failed missing"},
	"cloud":        {"开启 开通 设置 webdav 啟用 enable setup", "另一台 第二台 换电脑 新电脑 换设备 另一臺 第二臺 拉取 another-device new-computer second-device", "状态 冲突 狀態 衝突 status conflict"},
	"git":          {"开启 设置 开通 啟用 set-up enable setup", "提交 commit", "失败 拒绝 冲突 失敗 衝突 failed rejected conflict"},
	"recovery":     {"误删 删了 刪了 回收站 废纸篓 誤刪 垃圾桶 deleted-note deleted-file trash", "昨天写 内容 文字 段落 覆盖 还在 昨天寫 內容 覆蓋 還在 text paragraph overwritten", "找不到 清空 没有找到 清空了 不在 trash-empty not-in-trash"},
	"history":      {"查看 历史在哪 版本历史在哪 檢視 版本歷史在哪 version-history", "里程碑 milestone", "没有 恢复不了 无法恢复 沒有 missing disabled"},
	"saving":       {"编辑 只读 解锁 編輯 唯讀 解鎖 edit locked unlock", "保存 儲存 autosave save", "别处 外部 冲突 別處 衝突 external conflict"},
	"pictures":     {"不显示 裂图 加载 不顯示 破圖 broken", "路径 移动 路徑 移動 path moved", "网络 设备 網路 裝置 remote device"},
	"sync-errors":  {"另一台 另一臺 收到 丢了 遺失 missing", "失败 不上 不了 不同步 报错 失敗 error failed working fails", "合并 冲突 合併 衝突 conflict merge"},
	"model-errors": {"没有设置 未设置 列表 金鑰 清單 missing", "401 403 404 429", "没反应 没响应 超时 连不上 沒有回應 逾時 timeout connection"},
	"daily":        {"今日 每天 每日 daily today", "自定义 存为模板 占位符 用模板 创建模板 添加模板 新建模板 自訂 用範本 建立範本 新增範本 placeholder use-a-template create-a-template", "日记模板 日記範本 套用 日記模板 daily-template"},
	"backup":       {"备份 備份 backup", "设置 历史 設定 歷史 history", "新电脑 换电脑 移到 新電腦 換電腦 restore move"},
	"updates":      {"当前版本 目前版本 current-version", "升级 检查更新 升級 檢查更新 check-for-updates upgrade", "失败 报错 失敗 failed"},
}

func (e entry) rank(q string, terms []string, lang, trouble string) Match {
	a := e.pages[lang]
	if a == nil {
		a = e.pages["zh-Hans"]
	}
	if a == nil || len(a.Sections) == 0 {
		return Match{}
	}
	score := 0
	for _, alias := range e.aliases {
		if hasTerm(q, alias) {
			score = max(score, 22+min(12, utf8.RuneCountInString(alias))*4)
		}
	}
	if trouble == a.ID {
		score += 80
	}
	if strings.Contains(e.title, q) {
		score += 30
	}
	for _, p := range e.pages {
		if normalize(p.Title) == q {
			return Match{a, a.Sections[0], 500}
		}
	}
	if score == 0 && len(q) >= 3 && plainLatin(q) && pinyin.ContainsToken(a.Title, q) {
		score = 15
	}
	for _, term := range terms {
		if hasTerm(e.title, term) {
			score += 6
		}
	}
	var best Section
	bestScore := -1
	for i, s := range a.Sections {
		sub := 0
		if strings.Contains(e.headings[i], q) {
			sub += 35
		}
		if strings.Contains(e.bodies[i], q) {
			sub += 8
		}
		for _, term := range terms {
			if hasTerm(e.headings[i], term) {
				sub += 10
			}
			if hasTerm(e.bodies[i], term) {
				sub += 2
			}
		}
		// Cues choose a section, without boosting an unrelated article.
		if i < len(e.cues) && score > 0 {
			for _, cue := range e.cues[i] {
				if hasTerm(q, cue) {
					sub += 24
					break
				}
			}
		}
		if sub > bestScore {
			bestScore, best = sub, s
		}
	}
	return Match{a, best, score + bestScore}
}

// Symptoms can be separated from the feature by several words, even
// across languages ("why isn't sync working?", "图片为什么不显示了").
func troubleTopic(q string) string {
	if !isSymptom(q) && !anyTerm(q, "isn't", "won't", "doesn't", "didn't") {
		return ""
	}
	switch {
	case containsAny(q, "快捷键", "快速鍵") || anyTerm(q, "shortcut", "shortcuts", "hotkey", "f1"):
		return "keyboard"
	case hasTerm(q, "git") || containsAny(q, "推送", "拉取失败", "拉取失敗"):
		return "git"
	case containsAny(q, "同步") || anyTerm(q, "sync", "syncing"):
		return "sync-errors"
	case anyTerm(q, "acp", "npx"):
		return "acp"
	case containsAny(q, "助手", "模型", "助理") || anyTerm(q, "assistant", "model", "api", "api key"):
		return "model-errors"
	case (containsAny(q, "图片", "圖片", "附件") || anyTerm(q, "image", "images", "attachments")) && !containsAny(q, "上传", "上傳", "导出", "匯出", "插入"):
		return "pictures"
	case anyTerm(q, "pdf", "epub", "html") && !containsAny(q, "导出", "匯出") && !hasTerm(q, "export"):
		return "reading"
	case hasTerm(q, "arcmd") && containsAny(q, "打不开", "打不開", "闪退", "卡住", "閃退", "啟動", "启动", "崩溃",
		"無回應", "没反应", "start", "crash", "won't open"):
		return "support"
	}
	return ""
}

func plainLatin(s string) bool {
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// Search is a local, bounded scan of the small pre-normalized manual. Empty
// queries are handled by List. Only an explicit release query includes history.
func Search(query, lang string, limit int) []Match {
	q := limited(query)
	if q == "" {
		return nil
	}
	if limit <= 0 {
		limit = 6
	}
	terms := tokens(q)
	var out []Match
	version := ""
	if v := releaseRE.FindStringSubmatch(q); v != nil {
		version = v[1]
	}
	q = normalize(q)
	// People often paste an app or OS version alongside a symptom. Search
	// the current troubleshooting guide in that case, not the old changelog.
	if version != "" && isSymptom(q) {
		version = ""
	}
	if version != "" || containsAny(q, "更新日志", "更新日誌", "新功能", "更新了", "新版", "版本变化",
		"版本變更", "changelog", "release notes", "what's new", "what’s new", "what changed", "new features") {
		for _, a := range changes().order {
			if version != "" && !strings.HasSuffix(a.Path, "/"+version) {
				continue
			}
			section := a.Sections[0]
			best := 0
			if len(terms) > 0 {
				for _, s := range a.Sections {
					score := 0
					line := normalize(s.Text)
					for _, term := range terms {
						if hasTerm(line, term) {
							score++
						}
					}
					if score > best {
						best, section = score, s
					}
				}
			}
			out = append(out, Match{a, section, 100 + best})
			break
		}
	}
	if version != "" {
		return out
	}
	if isGettingStarted(q) {
		q = "入门"
		terms = tokens(q)
	}
	trouble := troubleTopic(q)
	for _, e := range catalog().search {
		m := e.rank(q, terms, lang, trouble)
		if m.score >= 6 || m.score > 0 && len(terms) == 1 {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b Match) int { return b.score - a.score })
	return out[:min(len(out), limit)]
}
