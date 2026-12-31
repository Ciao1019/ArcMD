package help

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// AnswerLanguage follows unambiguous question text for offline answers.
// Short product names such as "ACP" keep the interface language.
func AnswerLanguage(question, fallback string) string {
	q := limited(question)
	if lang := catalog().titleLanguage[q]; lang != "" {
		return lang
	}
	if strings.IndexFunc(q, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
		if strings.ContainsAny(q, "麼這裡嗎為讓誤刪檔筆記體鍵匯還儲雲開關啟顯圖標無變聯絡種帳註夾資寫連線報錯應該轉換詢問頁與復顏學機終貼純碼縮歷裝選擇設務辦專閱讀尋敗衝處檢視誌傳載軟範間狀編輯號") {
			return "zh-Hant"
		}
		if fallback == "zh-Hant" && !strings.ContainsAny(q, "么这吗误删档笔记体键导储云开关启显图标无变联络种账注夹资写连线报错应该转换询问页与复颜学机终贴纯码缩历装选择设务办专阅读寻败冲处检视志传载软件间状编辑号") {
			return fallback
		}
		return "zh-Hans"
	}
	if anyTerm(q, "how", "why", "where", "what", "can", "does", "recover", "restore", "please", "deleted", "enable", "install",
		"change", "show", "troubleshoot", "failed", "missing", "broken", "settings", "shortcuts", "working", "crashed",
		"stuck", "get started", "disappeared", "cannot", "lost") || len(strings.Fields(q)) >= 3 {
		return "en"
	}
	return fallback
}

// Override splits an explicit /help or /space prefix if present.
func Override(text string) (body string, manual, ok bool) {
	return override(strings.TrimSpace(text))
}

// Split a one-turn scope override on any whitespace. In particular, pasting
// a tab or an ideographic space after /help cannot expose a selection.
func override(text string) (string, bool, bool) {
	word, rest := text, ""
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		word, rest = text[:i], strings.TrimSpace(text[i:])
	}
	switch strings.ToLower(word) {
	case "/help", "/帮助", "/說明":
		return rest, true, true
	case "/space", "/空间", "/空間":
		return rest, false, true
	}
	return text, false, false
}

func isGettingStarted(q string) bool {
	q = strings.Trim(q, " ？?!！。.，,")
	q = strings.TrimSpace(q)
	for _, suffix := range []string{"教教我", "教我一下"} {
		q = strings.TrimRight(strings.TrimSuffix(q, suffix), " ，,")
	}
	for _, prefix := range []string{"请问", "請問", "请教一下", "please "} {
		q = strings.TrimLeft(strings.TrimPrefix(q, prefix), " ，,")
	}
	if q == "arcmd" || q == "what is arcmd" || q == "what is this app" || q == "arcmd 是什么" || q == "arcmd是什么" || q == "arcmd 是什麼" || q == "arcmd是什麼" {
		return true
	}
	for _, name := range []string{"arcmd", "这个软件", "这软件", "这个系统", "这套系统", "本软件", "这个应用", "这个app", "这款软件", "這個軟體",
		"這款軟體", "這個系統", "這個應用程式", "this software", "this system", "this application", "this app"} {
		q = strings.TrimSpace(strings.ReplaceAll(q, name, ""))
	}
	switch q {
	case "怎么用", "如何使用", "我不会用", "我不會用", "不会用", "不會用", "可以干什么", "刚安装完",
		"能做什么", "能做什麼", "可以做什么", "可以做什麼", "怎么上手",
		"是干什么的", "怎么使用", "怎样使用", "怎麼用", "如何開始使用", "要怎麼開始使用",
		"如何开始使用", "怎么开始使用", "怎麼開始使用", "怎麼使用", "怎樣使用", "how do i use", "how to use",
		"how can i use", "get started", "getting started", "how do i get started", "how can i get started", "how to get started",
		"help", "帮助", "說明", "新手教程", "有什么功能", "有哪些功能",
		"有哪些功能可以用", "有什麼功能", "what can i do with":
		return true
	}
	return false
}

func anyTerm(s string, parts ...string) bool {
	for _, p := range parts {
		if hasTerm(s, p) {
			return true
		}
	}
	return false
}

// Questions that explicitly ask for evidence in notes, or request a change,
// stay in the ordinary conversation even if they mention a product feature.
func asksAboutNotes(q string) bool {
	if containsAny(q, "我的待办", "我的待辦", "我的任务", "我的任務") && !containsAny(q, "怎么", "如何", "怎麼") {
		return true
	}
	if containsAny(q, "今天的待办", "今天的待辦",
		"今天的任务", "我还有哪些", "我還有哪些", "我有哪些", "哪些文档", "哪些笔记", "哪篇文档",
		"哪篇笔记", "哪些文件", "哪些筆記", "哪篇文件", "哪篇筆記", "提到", "说了什么", "写了什么",
		"寫了什麼", "我的笔记里", "我的文档里", "笔记里说", "笔记中说", "我的空间里",
		"在空间里搜", "根据文档", "根据笔记", "根据选区", "搜索笔记中", "我的筆記裡", "我的文件裡",
		"根據文件", "根據筆記", "我的空間裡", "总结", "請比較", "请比较", "總結", "潤飾", "润色", "翻译这",
		"翻譯這", "帮我写", "帮我把", "给我写", "幫我寫", "幫我把", "給我寫", "帮我创建", "帮我新建",
		"帮我删除", "帮我导出", "帮我恢复", "帮我打开", "帮我修改", "帮我生成", "帮我整理", "帮我查找",
		"帮我搜索", "幫我新增", "幫我匯出", "请把", "请将", "请在", "請把", "請將", "請在", "替我", "列出",
		"查一下文档", "从笔记里", "看看我的", "查一下笔记", "找出") {
		return true
	}
	if anyTerm(q, "find my") && !anyTerm(q, "cannot find my", "can't find my", "couldn't find my") {
		return true
	}
	return anyTerm(q, "my tasks", "my to do list", "my todos", "my open tasks", "my current tasks", "my checklist", "tasks today",
		"tasks are due", "in my notes", "in my space", "in this space",
		"according to", "based on my", "my notes say", "my document say",
		"my notes about", "from the selected", "which notes", "which documents", "summarize", "rewrite", "summarise",
		"list my", "show my", "mentions", "translate this")
}

// deicticWorkspace matches references to the user's active space, document,
// or folder. Content and status questions containing these stay in space mode,
// while explicit how-to questions (e.g. "怎么在当前文档里插入表格？") can still
// consult the manual.
func deicticWorkspace(q string) bool {
	return containsAny(q,
		"这个空间", "這個空間", "当前空间", "當前空間", "本空间", "本空間",
		"当前文档", "當前文件", "當前檔案", "当前笔记", "當前筆記",
		"这个文档", "這個文件", "這個檔案", "这个笔记", "這個筆記",
		"这份文档", "這份文件", "这份笔记", "這份筆記",
		"这个文件夹", "這個資料夾", "当前文件夹", "當前資料夾",
		"空间里", "空間裡", "文档里", "文件裡", "檔案裡", "笔记里", "筆記裡",
		"文件夹里", "資料夾裡", "文章里", "文章裡", "这篇笔记里", "這篇筆記裡", "这篇文档里", "這篇文件裡") ||
		anyTerm(q, "this space", "current space", "this folder", "current folder",
			"this document", "current document", "this note", "current note", "this file", "current file",
			"in the space", "in the folder", "in this document")
}

func isSymptom(q string) bool {
	return containsAny(q, "无法", "不了", "没有反应", "没效果", "不生效", "没法", "一直转圈", "不能",
		"打不开", "找不到", "搜不到", "搜尋不到", "不出来", "看不到", "白屏", "黑屏", "没回", "消失了",
		"没有设置", "不显示", "不见", "出错", "丢了", "丢失", "没了", "误删", "删了", "删掉",
		"加载失败", "报错", "不起作用", "失败", "连不上", "坏了", "卡住", "空白", "闪退", "崩溃", "卡死",
		"无响应", "閃退", "當機", "没反应", "没回复", "没响应", "失效", "超时", "被覆盖", "不工作",
		"不同步", "同步不上", "無法", "打不開", "沒有設定", "不顯示", "不見", "出錯", "遺失", "誤刪",
		"刪了", "刪掉", "失敗", "連不上", "沒有回應", "逾時") ||
		anyTerm(q, "missing", "no response", "disappeared", "lost a", "not working", "not responding", "aren't syncing", "not syncing",
			"not showing", "doesn't work", "isn't working", "can't", "cannot", "failed", "failure",
			"error", "won't", "deleted by accident", "accidentally deleted", "lost my", "crash", "crashes", "crashing", "frozen",
			"timed out", "timeout", "unable to")
}

func followUp(q string) bool {
	if utf8.RuneCountInString(q) > 52 {
		return false
	}
	if containsAny(q, "然后呢", "然後呢", "接下来", "接下來", "下一步", "还是不行", "還是不行", "还有别的",
		"還有別的", "找不到这个", "找不到這個", "再详细", "再詳細", "找不到入口", "还是没用",
		"具体怎么做", "還是沒用", "具體怎麼做", "第二步", "第三步", "试过了", "試過了") {
		return true
	}
	if anyTerm(q, "still not", "still can't", "and then", "next step", "more detail", "that didn't work", "second step", "third step",
		"step 2", "step 3") {
		return true
	}
	// Platform alone is not evidence of a follow-up about the manual.
	if anyTerm(q, "windows", "macos", "linux", "mac", "ios", "iphone", "android") {
		return containsAny(q, "呢", "上怎么", "上怎麼", "也可以", "适用", "適用") || anyTerm(q, "how about", "what about",
			"and on", "how on", "what if") && !anyTerm(q, "my", "notes", "files", "documents")
	}
	return false
}

func genericAlias(alias string) bool {
	switch alias {
	case "空间", "空間", "文件夹", "資料夾", "工作区", "工作區",
		"space", "spaces", "workspace", "folder", "location", "stored",
		"word", "source", "split", "focus", "feedback", "update",
		"comment", "comments", "tasks", "calendar", "formula":
		return true
	}
	return false
}

func hasFeature(q string, allowGeneric bool) bool {
	for _, e := range catalog().search {
		for _, alias := range e.aliases {
			if !allowGeneric && genericAlias(alias) {
				continue
			}
			if hasTerm(q, alias) {
				return true
			}
		}
	}
	return containsAny(q, "图片", "圖片", "附件", "字体", "字型", "插入", "斜杠", "加粗", "重命名", "新建",
		"代码", "圖表", "笔记保存", "筆記儲存", "存到哪", "保存在哪", "恢复昨天",
		"恢复内容") || anyTerm(q, "image", "attachment", "markdown", "my notes saved", "my notes stored")
}

// Question distinguishes asking how ArcMD works from asking it to act on
// one's notes. A short follow-up inherits only a bounded help topic, never
// note text, the previous answer, tool results or workspace chat history.
func Question(text, previous string) (query string, only bool) {
	text = strings.TrimSpace(text)
	if body, manual, ok := override(text); ok {
		return body, manual
	}
	q := queryTerms(limited(text))
	if q == "" || asksAboutNotes(q) {
		return text, false
	}
	endsMa := strings.HasSuffix(strings.TrimRight(q, "?？"), "吗") || strings.HasSuffix(strings.TrimRight(q, "?？"), "嗎")
	capabilityMa := endsMa && containsAny(q, "支持", "支援", "需要", "可以", "还能", "還能", "能够", "能夠", "允许", "允許",
		"助手会", "助手會", "助理會", "这个软件", "这软件", "這個軟體", "这款软件", "這款軟體")
	strongHow := containsAny(q, "怎么", "怎样", "如何", "怎麼", "怎樣", "能不能", "支持吗", "支援嗎", "能否",
		"可以吗", "可以嗎", "有什么区别", "有何不同", "教我", "开关在哪", "用法", "教程", "教學") ||
		capabilityMa ||
		anyTerm(q, "how do i", "how to", "how can i", "how do", "how does", "can i", "does arcmd", "does it",
			"do i need", "can arcmd", "tutorial", "guide")
	weakHow := containsAny(q, "需要什么", "需要什麼", "有什么办法", "有什麼辦法", "是否需要",
		"哪里", "哪儿", "在哪", "哪裡", "应该检查", "應該檢查", "是什么", "是什麼", "会不会", "會不會") ||
		anyTerm(q, "where", "what is", "what's the", "what version", "what are", "what does", "is there")
	how := strongHow || weakHow
	if !strongHow && deicticWorkspace(q) {
		return text, false
	}
	if !how && (containsAny(q, "帮我", "幫我", "整理一下", "创建一个", "新建一个", "写一",
		"寫一") || anyTerm(q, "create a", "export this", "export my", "make a", "show me", "open my")) {
		return text, false
	}
	if isGettingStarted(q) || containsAny(q, "更新日志", "更新日誌", "更新了什么", "更新了什麼", "新功能", "what's new", "release notes", "changelog") {
		return text, true
	}
	// Short menu-like requests and pasted status codes are common when
	// people only know what is visible in the interface.
	switch strings.Trim(q, " ？?!！。.，,") {
	case "设置在哪", "打开设置", "打开偏好设置", "開啟設定", "设置", "偏好设置", "偏好設定",
		"preferences", "settings", "更换主题", "换主题", "切换主题", "更換佈景主題", "设置快捷键",
		"修改快捷键", "修改字体", "调整字号", "切换深色模式", "使用模板", "添加模板", "创建模板",
		"更改语言", "使用範本", "切換語言", "change theme", "dark mode", "keyboard shortcuts", "create template":
		return text, true
	}
	if anyTerm(q, "401", "403", "404", "429") && (containsAny(q, "助手", "模型", "请求", "請求", "返回", "报错",
		"錯誤") || anyTerm(q, "api", "assistant", "model", "error", "http")) {
		return text, true
	}
	symptom := isSymptom(q)
	if hasTerm(q, "arcmd") && (how || symptom || containsAny(q, "为什么", "為何", "為什麼", "为何", "为啥") || hasTerm(q, "why") || strings.ContainsAny(q, "?？") || containsAny(q, "帮助", "說明", "使用",
		"help") || releaseRE.MatchString(q)) {
		return text, true
	}
	if previous != "" && followUp(q) {
		// Keep the start of the topic (and keep it in its original case).
		// This prevents repeated follow-ups from growing the prompt forever.
		for i := range previous {
			if i >= 512 {
				previous = previous[:i]
				break
			}
		}
		return strings.TrimSpace(previous + " " + text), true
	}
	if containsAny(q, "误删", "誤刪", "最近删除", "最近刪除", "新手教程", "新手教學", "使用指南",
		"帮助中心", "离线帮助", "離線說明", "你能干嘛", "你能做什么", "你可以做什么", "你能做什麼",
		"你可以做什麼", "說明中心", "反馈问题", "故障排查", "设置在哪里", "設定在哪裡", "本机诊断", "没有api", "没有 api", "沒有api", "沒有 api",
		"回報問題", "圖片不顯示", "图片裂了", "破圖", "忘记保存", "无法保存", "無法儲存", "快捷键",
		"快速鍵") || anyTerm(q, "keyboard shortcut", "restore deleted", "recover deleted", "what can you do",
		"what can the assistant do", "who are you", "don't have a model", "don't have an api key") {
		return text, true
	}
	return text, troubleTopic(q) != "" || strongHow && hasFeature(q, true) || (weakHow || symptom) && hasFeature(q, false)
}
