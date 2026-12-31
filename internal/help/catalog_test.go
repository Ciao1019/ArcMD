package help

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/i18n"
)

func TestManualComplete(t *testing.T) {
	if len(topics) < 50 {
		t.Fatal("manual lost a topic")
	}
	for _, lang := range i18n.Languages {
		docs := List(lang)
		files, err := articles.ReadDir("articles/" + lang)
		if err != nil || len(files) != len(topics) || len(docs) != len(topics) {
			t.Fatalf("incomplete %s catalogue (%d files, %d entries, %d topics): %v", lang, len(files), len(docs), len(topics), err)
		}
		seen := map[string]bool{}
		for i, a := range docs {
			if seen[a.ID] || a.ID != topics[i].id || a.Title == "" || a.Category == "" || a.Path != Prefix+lang+"/"+a.ID || Lookup(a.Path) != a {
				t.Errorf("bad article %s", a.Path)
			}
			seen[a.ID] = true
			if len(a.Sections) == 0 || len(a.Sections) != len(List("zh-Hans")[i].Sections) {
				t.Errorf("missing sections in %s", a.Path)
			}
			for _, s := range a.Sections {
				text, last := a.ReadPage(s.From, s.To, 1800)
				if last != s.To || !strings.Contains(text, s.Text) {
					t.Errorf("truncated section %s: %q", a.Path, s.Heading)
				}
				if s.Heading == "" || s.Text == "" || !a.Range(s.From, s.To) || a.SectionAt(s.From) != s || a.SectionAt(s.To) != s || a.Excerpt(s.From, s.To) != s.Text || !strings.Contains(text, fmt.Sprintf("%d→## %s", s.From, s.Heading)) {
					t.Errorf("invalid section %s: %+v", a.Path, s)
				}
			}
			if a.Range(0, 1) || a.Range(2, 1) || a.Range(1, a.LineCount()+1) || a.Excerpt(0, 0) != "" {
				t.Error("invalid range accepted")
			}
			for _, fallback := range i18n.Languages {
				if got := AnswerLanguage(a.Title, fallback); got != lang {
					t.Errorf("article %q returned language %s with %s interface, want %s", a.Title, got, fallback, lang)
				}
			}
			if hit := Search(a.Title, lang, 1); len(hit) != 1 || hit[0].Article != a {
				t.Errorf("search exact title %q got %v", a.Title, ids(hit))
			}
		}
		docs[0] = nil
		if List(lang)[0] == nil {
			t.Error("caller mutated master list")
		}
	}
	for _, path := range []string{
		"", "notes.md", "/etc/passwd", "help://../../abc", "help://en/start/..", "help://en/start#L1", "help://en/%2e%2e",
		"help://release/not-a-release", "help://en/start\x00",
	} {
		if a := Lookup(path); a != nil || a.Range(1, 1) {
			t.Errorf("invalid path %q", path)
		}
	}
}
func TestReadPageByteAndLineLimits(t *testing.T) {
	a := Lookup(Prefix + "zh-Hans/start")
	for _, bounds := range [][3]int{{-1, 1, 100}, {2, 1, 100}, {1, 1, 4}, {1, a.LineCount() + 1, 100}} {
		if body, last := a.ReadPage(bounds[0], bounds[1], bounds[2]); body != "" || last != 0 {
			t.Errorf("invalid read %v: %d %q", bounds, last, body)
		}
	}
	for budget := 16; budget < 500; budget++ {
		body, last := a.ReadPage(5, a.LineCount(), budget)
		if len(body) > budget || !utf8.ValidString(body) || last < 5 || !strings.HasSuffix(body, "\n") {
			t.Fatalf("invalid page at %d: %q ends on %d", budget, body, last)
		}
		if last < a.LineCount() {
			next, _ := a.ReadPage(last+1, a.LineCount(), budget)
			if !strings.HasPrefix(next, fmt.Sprintf("%d→", last+1)) {
				t.Error("could not continue reading")
			}
		}
	}
}

func ids(hits []Match) []string {
	var result []string
	for _, m := range hits {
		result = append(result, fmt.Sprintf("%s:%d", m.Article.ID, m.Section.From))
	}
	return result
}
func TestReleaseSearch(t *testing.T) {
	archive := changes().order
	if len(archive) < 1 {
		t.Fatal("bundled changelog not indexed")
	}
	for _, a := range archive {
		if a.Category != Releases || Lookup(a.Path) != a || len(a.Sections) == 0 {
			t.Errorf("unreadable release %q", a.Path)
		}
	}
	latest := strings.TrimPrefix(archive[0].Path, Prefix+"release/")
	for _, q := range []string{"ArcMD 有什么新功能？", "what's new", "更新日志", "v" + latest + " 更新了什么", "ArcMD " + latest} {
		if hits := Search(q, "en", 3); len(hits) == 0 || hits[0].Article != archive[0] || hits[0].Section.Text == "" {
			t.Errorf("latest %s: %v", q, ids(hits))
		}
	}
	for _, q := range []string{"ArcMD 9999.20.30 更新了什么", "zzUnrelatedWordxyz", "   ", "怎么做紫薯芋泥汤？", "How can I train a dragon?"} {
		if results := Search(q, "zh-Hans", 2); len(results) > 0 {
			t.Errorf("unrelated query %q: %v", q, ids(results))
		}
	}
	for _, lang := range i18n.Languages {
		got := Search("图片 不显示", lang, 2)
		if len(got) == 0 || len(got) > 2 || !strings.HasPrefix(got[0].Article.Path, Prefix+lang+"/") {
			t.Errorf("search output in %s: %v", lang, ids(got))
		}
		if len(got) > 1 && got[0].Article.ID == got[1].Article.ID {
			t.Error("duplicate result")
		}
	}
	for _, m := range Search("恢复笔记", "zh-Hans", 40) {
		if slices.Contains(archive, m.Article) {
			t.Error("release crowded out current help")
		}
	}
}
func TestNaturalQuestions(t *testing.T) {
	tests := []struct {
		query, id string
		line      int
	}{
		{"这个系统怎么使用？", "start", 3},
		{"如何使用这个系统", "start", 3},
		{"我不会用这个软件", "start", 3},
		{"我刚安装完，第一步怎么做？", "start", 3},
		{"怎么新建一篇笔记？", "start", 3},
		{"怎么创建文档？", "start", 3},
		{"怎么保存笔记", "saving", 7},
		{"如何撤销操作", "recovery", 7},
		{"怎么重做", "recovery", 7},
		{"如何打开本地文件", "spaces", 11},
		{"我想知道我的文件放在哪个目录下", "spaces", 3},
		{"怎么重命名空间", "spaces", 7},
		{"怎么新建文件夹", "files", 3},
		{"怎么重命名文件夹", "files", 3},
		{"如何复制文档", "files", 7},
		{"笔记怎么改名", "files", 3},
		{"怎么移动一篇笔记", "files", 7},
		{"如何删除一篇笔记", "files", 11},
		{"最近删除在哪", "recovery", 3},
		{"我的文件不见了", "recovery", 3},
		{"我的笔记突然消失了，怎么办？", "recovery", 3},
		{"如何恢复删除的文档？", "recovery", 3},
		{"图片显示不出来", "pictures", 3},
		{"附件找不到了", "pictures", 3},
		{"怎么打开帮助中心", "assistant", 3},
		{"怎么用AI助手？", "assistant", 3},
		{"如何配置助手", "model", 3},
		{"怎么配置 AI？", "model", 3},
		{"没有 API Key 还能用吗？", "capabilities", 7},
		{"助手一直没回消息", "model-errors", 11},
		{"这个软件需要注册吗？", "accounts", 3},
		{"是否需要账号？", "accounts", 3},
		{"登录失败怎么办", "accounts", 7},
		{"云同步登录失败", "accounts", 7},
		{"Git 登录失败了", "accounts", 11},
		{"安装插件失败", "plugins", 11},
		{"插件安装不了", "plugins", 11},
		{"我的任务没有同步过来，怎么排查？", "sync-errors", 3},
		{"我找不到命令栏", "navigation", 3},
		{"怎么查看版本号", "updates", 3},
		{"如何联系开发者", "support", 11},
		{"打开的时候白屏了", "support", 3},
		{"怎么防止笔记丢失", "backup", 3},
		{"如何建立資料夾", "files", 3},
		{"怎麼移動筆記", "files", 7},
		{"怎麼新增一篇筆記", "start", 3},
		{"怎麼儲存筆記", "saving", 7},
		{"為什麼登入失敗？", "accounts", 7},
		{"需要註冊嗎", "accounts", 3},
		{"How can I get started?", "start", 3},
		{"How do I create a new document?", "start", 3},
		{"How do I write my first note?", "start", 3},
		{"How do I save my note?", "saving", 7},
		{"How to create a folder?", "files", 3},
		{"How do I duplicate my note?", "files", 7},
		{"How do I move a document?", "files", 7},
		{"How do I copy my file?", "files", 7},
		{"How do I delete a note?", "files", 11},
		{"How can I rename a space?", "spaces", 7},
		{"How do I delete a space?", "spaces", 11},
		{"Do I need an account?", "accounts", 3},
		{"Why can't I sign in?", "accounts", 7},
		{"I can't sign in to Git", "accounts", 11},
		{"Where is the recycle bin?", "recovery", 3},
		{"My notes disappeared", "recovery", 3},
		{"I cannot find my notes", "recovery", 3},
		{"I don't have a model or API key", "capabilities", 7},
		{"My images won't load", "pictures", 3},
		{"My notes aren't syncing", "sync-errors", 7},
		{"Why is there no response from the assistant?", "model-errors", 11},
		{"How do I sync my files?", "cloud", 3},
		{"How do I update ArcMD?", "updates", 7},
		{"What version of ArcMD am I using?", "updates", 3},
		{"Can I change the font?", "appearance", 7},
		{"How do I report an issue?", "support", 11},
		{"ArcMD 1.0.3 同步失败", "sync-errors", 7},
		{"ArcMD 1.0.3 打不开 PDF", "reading", 11},
		{"ArcMD 2.0.0 模型连接超时", "model-errors", 11},
		{"请问这个软件怎么用？", "start", 3},
		{"What is ArcMD?", "start", 3},
		{"ArcMD 是什么？", "start", 3},
		{"你能做什么？", "capabilities", 3},
		{"你能干嘛", "capabilities", 3},
		{"助手和仅问答有什么区别", "capabilities", 11},
		{"可以离线使用 ArcMD 吗？", "capabilities", 7},
		{"没有网络怎么使用助手", "capabilities", 7},
		{"设置", "settings", 3},
		{"设置在哪里？", "settings", 3},
		{"怎么打开设置", "settings", 3},
		{"配置文件夹在哪", "settings", 11},
		{"顶部标签栏怎么开？", "tabs", 3},
		{"怎么关闭小海狸？", "writing", 3},
		{"怎么关掉打字机滚动？", "writing", 7},
		{"如何关掉括号自动配对", "writing", 11},
		{"怎么插入复选框", "tasks", 3},
		{"怎么整理跨文档的待办", "tasks", 7},
		{"如何下载 ArcMD 的安装包", "install", 3},
		{"ArcMD 在 Linux 上的系统要求是什么？", "install", 7},
		{"How can I use ArcMD offline?", "capabilities", 7},
		{"What can you do?", "capabilities", 3},
		{"How do I hide the beaver?", "writing", 3},
		{"How do I add a checkbox?", "tasks", 3},
		{"How do I open Settings?", "settings", 3},
		{"How do I enable top tabs?", "tabs", 3},
		{"如何關閉小海狸？", "writing", 3},
		{"如何開啟頂部標籤列？", "tabs", 3},
		{"这软件怎么用？", "start", 3},
		{"如何使用这个软件", "start", 3},
		{"第一次打开这个应用，从哪里开始？", "start", 3},
		{"怎么在 ArcMD 中使用模板？", "daily", 7},
		{"怎么用模板", "daily", 7},
		{"如何创建模板", "daily", 7},
		{"更换主题", "appearance", 3},
		{"侧边栏不见了，怎么打开？", "sidebar", 3},
		{"为什么不能编辑，怎么启用自动保存？", "saving", 0},
		{"移动笔记后图片不显示怎么办？", "pictures", 7},
		{"怎么把这篇笔记导出成 PDF？", "export", 3},
		{"两台电脑都改过同一份文件，怎么合并？", "sync-errors", 11},
		{"同步失败", "sync-errors", 7},
		{"没有设置 API Key", "model-errors", 3},
		{"助手返回 401，应该检查什么？", "model-errors", 7},
		{"这个软件支持云同步吗", "cloud", 3},
		{"怎么使用 S3？", "cloud", 3},
		{"怎么添加双链", "links", 3},
		{"怎么添加书签", "comments", 3},
		{"How do I use a template?", "daily", 7},
		{"How do I use this app?", "start", 3},
		{"Sync failed", "sync-errors", 7},
		{"怎麼使用範本？", "daily", 7},
		{"要怎麼開始使用這個軟體？", "start", 3},
		{"怎么设置界面语言？", "language", 3},
		{"怎么切换成英文？", "language", 3},
		{"如何调整助手字号", "language", 7},
		{"怎么设置字数目标？", "metadata", 11},
		{"如何添加 YAML 元数据？", "metadata", 3},
		{"怎么在所有空间批量替换？", "replace", 7},
		{"如何复制为纯文本", "clipboard", 7},
		{"快捷键突然失效怎么办", "keyboard", 7},
		{"F1 没反应", "keyboard", 11},
		{"如何反馈问题？", "support", 11},
		{"ArcMD 打不开怎么办？", "support", 3},
		{"ArcMD 闪退", "support", 3},
		{"How can I change the language?", "language", 3},
		{"ArcMD 怎么用？", "start", 3},
		{"怎么新建笔记", "start", 3},
		{"笔记默认保存在哪里？", "spaces", 3},
		{"怎么打开已有文件夹作为空间", "spaces", 7},
		{"侧边栏不见了怎么找回来？", "sidebar", 3},
		{"收藏和置顶有什么区别？", "sidebar", 7},
		{"怎么修改快捷键", "navigation", 7},
		{"为什么搜不到我的笔记？", "navigation", 11},
		{"怎么把文字加粗", "editing", 7},
		{"双链怎么用？", "links", 3},
		{"怎么查看反向链接？", "links", 11},
		{"怎么左右分屏同时打开两篇文档", "source", 11},
		{"如何切换到源码模式？", "source", 3},
		{"如何打开暗黑模式？", "appearance", 3},
		{"怎么换字体？", "appearance", 7},
		{"附件目录怎么改", "images", 7},
		{"怎么合并表格单元格？", "tables", 7},
		{"如何创建看板", "database", 7},
		{"白板怎么导出成 PNG", "whiteboard", 11},
		{"文档如何生成思维导图", "diagrams", 3},
		{"Mermaid 不显示怎么办", "diagrams", 11},
		{"代码块怎么自动换行", "code", 7},
		{"怎样输入数学公式", "code", 11},
		{"EPUB 打不开", "reading", 11},
		{"怎么给选中文字加批注？", "comments", 7},
		{"怎么把这篇文档导出为 PDF？", "export", 3},
		{"怎么导入 Notion 笔记", "import", 7},
		{"如何从网页剪藏", "import", 11},
		{"助手会把我的笔记发给模型吗？", "assistant", 7},
		{"如何禁止助手修改文档", "assistant", 11},
		{"怎么设置 API Key？", "model", 3},
		{"如何接入本地模型？", "model", 11},
		{"ACP 启动失败怎么办？", "acp", 7},
		{"插件怎么下载", "plugins", 3},
		{"怎么用 WebDAV 同步笔记", "cloud", 3},
		{"如何在另一台电脑上同步", "cloud", 7},
		{"Git 推送失败了", "git", 11},
		{"怎么注册 arcmd 命令行？", "cli", 3},
		{"我昨天写的东西不小心删了怎么办", "recovery", 3},
		{"误删的笔记怎么恢复？", "recovery", 3},
		{"怎么恢复昨天写的内容？", "recovery", 7},
		{"笔记还在但是文字被我删掉了", "recovery", 7},
		{"最近删除里找不到怎么办", "recovery", 11},
		{"版本历史在哪里", "history", 3},
		{"怎么保存里程碑", "history", 7},
		{"这篇文档无法编辑怎么办", "saving", 3},
		{"怎么打开自动保存", "saving", 7},
		{"文档保存失败", "saving", 7},
		{"图片为什么不显示了", "pictures", 3},
		{"图片路径失效了怎么办", "pictures", 7},
		{"为什么同步不上？", "sync-errors", 7},
		{"云同步失败怎么办", "sync-errors", 7},
		{"同步冲突怎么合并？", "sync-errors", 11},
		{"助手没反应", "model-errors", 11},
		{"API 返回 401 怎么办", "model-errors", 7},
		{"AI 助手连接超时", "model-errors", 11},
		{"怎么做一个日记模板？", "daily", 11},
		{"如何从选区创建知识卡片", "knowledge", 3},
		{"怎么做项目管理？", "projects", 0},
		{"怎么备份整个空间？", "backup", 3},
		{"如何检查更新", "updates", 7},
		{"怎麼恢復誤刪的筆記？", "recovery", 3},
		{"如何設定快速鍵？", "navigation", 7},
		{"圖片不顯示怎麼辦", "pictures", 3},
		{"如何啟用雲端同步？", "cloud", 3},
		{"How can I restore a deleted note?", "recovery", 3},
		{"Where are my notes stored?", "spaces", 3},
		{"How do I export my note to PDF?", "export", 3},
		{"How do I add a new space?", "spaces", 7},
		{"How do I enable dark mode?", "appearance", 3},
		{"How do I configure my API key?", "model", 3},
		{"Why isn't sync working?", "sync-errors", 7},
		{"How do I set up Git sync?", "git", 3},
		{"How do I insert an image?", "images", 3},
		{"I can't edit my document", "saving", 3},
		{"How can I change a keyboard shortcut?", "navigation", 7},
		{"Does ArcMD support daily notes?", "daily", 3},
		{"Where can I find the version history?", "history", 3},
		{"How can I turn on autosave?", "saving", 7},
		{"What does error 429 mean?", "model-errors", 7},
		{"How do I create a new space?", "spaces", 7},
		{"How do comments work?", "comments", 0},
		{"How do I use focus mode?", "appearance", 11},
		{"怎么在当前文档里插入表格？", "tables", 3},
		{"怎么在当前空间新建文档？", "start", 3},
		{"How do I insert a table in this document?", "tables", 3},
	}
	for _, tt := range tests {
		_, only := Question(tt.query, "")
		hits := Search(tt.query, "zh-Hans", 3)
		if !only || len(hits) == 0 || hits[0].Article.ID != tt.id || tt.line != 0 && hits[0].Section.From != tt.line {
			t.Errorf("%s => help=%t %v want %s:%d", tt.query, only, ids(hits), tt.id, tt.line)
		}
	}
}

func TestNotesStayInSpace(t *testing.T) {
	for _, q := range []string{
		"", "为什么延期？", "帮我修改这篇文档的标题", "帮我总结同步冲突的笔记",
		"根据当前文档给出操作建议", "帮我合并这两份文件", "搜索和主题相关的笔记",
		"帮我写一篇笔记", "请删除这篇笔记", "帮我恢复已经删除的笔记", "给我创建一篇新的笔记",
		"帮我查一下文档中关于 Git 配置的内容", "帮我查一下笔记里有没有登录失败的记录",
		"Create a new note", "Delete my note", "Move this file", "Find my notes", "Which notes mention Git login?",
		"请帮我新建一篇今天的日记", "把内容更换成暗黑主题", "提取所有含有图片的段落",
		"找一下我的备份记录", "这个空间有什么笔记？", "这个月项目为什么失败了？",
		"怎么评价这个项目？", "哪些文档提到 ArcMD？", "帮我导出这篇文档为 PDF", "把选区改成表格",
		"总结我的快捷键笔记", "请总结这篇文档里提到的 API Key 风险", "根据笔记解释同步失败的原因",
		"从我的笔记里找出怎么使用 ArcMD", "在我的空间里搜索图片不显示的问题",
		"哪篇笔记提到了误删？", "搜索包含 Git 的笔记", "请在这个空间新建一个数据库",
		"帮我创建今日笔记", "列出本周的待办", "帮我把这段内容翻译成英文",
		"请比较我的模板有什么区别", "笔记里为什么说这次发布失败了？", "给我写一份 ArcMD 使用教程",
		"How can we improve our project?", "Show me my notes about shortcuts", "What does my document say about Git?",
		"Why did the project fail?", "Summarize the release notes in my space", "Create a new database",
		"Show me recent changes in my notes", "What are my tasks today?", "How many of my tasks are done?",
		"How many tasks are due this week?", "我的任务里有没有未完成的？", "我的待办里有什么",
		"我有哪些待办？", "What about my project notes on Windows?",
		"这个空间里有图片吗？", "这个文档里有表格吗？", "当前文档里有公式吗？",
		"这个空间里的文档为什么打不开？", "Why is this space so big?",
		"这个文件夹里有什么？", "表格里的数据对吗？", "What does this word mean?",
		"What is the latest update on the project?", "What are the comments on this proposal?",
		"Why are there so many tasks?", "What is in this folder?",
	} {
		if _, only := Question(q, ""); only {
			t.Errorf("misrouted %q", q)
		}
	}
}
func TestOverridesAndFollowUp(t *testing.T) {
	for _, tc := range []struct {
		msg, previous, want string
		only                bool
	}{
		{"/help  帮我创建空间", "", "帮我创建空间", true},
		{"/help\tunknown", "", "unknown", true},
		{"/帮助 图片不显示", "", "图片不显示", true},
		{"/說明 介紹", "", "介紹", true},
		{"/space 误删的笔记怎么找回", "同步失败", "误删的笔记怎么找回", false},
		{"/空间 笔记", "", "笔记", false},
		{"/help", "", "", true},
		{"/space", "", "", false},
		{"那 Windows 上呢？", "怎么恢复误删笔记", "怎么恢复误删笔记 那 Windows 上呢？", true},
		{"还是不行", "图片不显示", "图片不显示 还是不行", true},
		{"下一步呢？", "", "下一步呢？", false},
		{"总结昨天的内容", "怎么使用快捷键", "总结昨天的内容", false},
	} {
		if q, only := Question(tc.msg, tc.previous); q != tc.want || only != tc.only {
			t.Errorf("Question(%q,%q) = %q,%t", tc.msg, tc.previous, q, only)
		}
	}
}
func TestNextPassage(t *testing.T) {
	for _, tc := range []struct {
		question, current string
		from              int
		want              string
		next              int
	}{
		{"还是不行", "zh-Hans/recovery", 3, "zh-Hans/recovery", 11},
		{"试过了，还是没用", "zh-Hans/recovery", 11, "zh-Hans/support", 7},
		{"還是不行", "zh-Hant/cloud", 7, "zh-Hant/sync-errors", 7},
		{"Then the next step?", "en/daily", 3, "en/daily", 7},
		{"that didn't work", "en/model", 7, "en/model-errors", 3},
		{"still not working", "en/navigation", 7, "en/keyboard", 3},
		{"找不到入口", "zh-Hans/keyboard", 3, "zh-Hans/keyboard", 7},
		{"第二步", "zh-Hans/keyboard", 3, "zh-Hans/keyboard", 7},
		{"第三步", "zh-Hant/start", 3, "zh-Hant/start", 11},
		{"还是不行", "zh-Hans/support", 7, "zh-Hans/support", 11},
		{"还是不行", "en/missing", 7, "", 0},
		{"还是不行", "en/keyboard", 100000, "", 0},
		{"那 Windows 上呢？", "zh-Hans/navigation", 7, "", 0},
		{"总结一下", "zh-Hans/keyboard", 7, "", 0},
	} {
		got, ok := NextPassage(tc.question, Prefix+tc.current, tc.from)
		if ok != (tc.want != "") || ok && (got.Article.Path != Prefix+tc.want || got.Section.From != tc.next) {
			t.Errorf("NextPassage(%q, %q, %d) = %#v, %v", tc.question, tc.current, tc.from, got, ok)
		}
	}
}
