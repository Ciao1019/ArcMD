package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHelpCategoriesAndDraft(t *testing.T) {
	a, tt := newTestApp(t)
	a.qa.secrets = memSecrets{}
	if menu := a.helpMenu(); menu.Role != mygo.RoleHelp || len(menu.Submenu) < 2 || menu.Submenu[0].Label != "ArcMD 帮助" {
		t.Fatal("native help menu unavailable")
	}
	tt.Frame()
	a.openHelp("")
	settle(tt)
	click := func(s string) {
		t.Helper()
		if err := tt.Click(s); err != nil {
			t.Fatalf("click %q: %v", s, err)
		}
		settle(tt)
	}
	click("常见问题")
	if a.qa.help.items[0].Article.ID != "recovery" || !tt.HasText("打开最近删除") {
		t.Fatal("troubleshooting did not select the first matching article")
	}
	click("技巧")
	if a.qa.help.items[0].Article.ID != "daily" {
		t.Fatal("wrong tips")
	}
	click("版本")
	if len(a.qa.help.items) != len(help.ReleaseNotes())+1 || !tt.HasText("查看更新日志") {
		t.Fatalf("version filter: %d", len(a.qa.help.items))
	}
	click(help.ReleaseNotes()[0].Title)
	if a.qa.help.index != 1 {
		t.Fatal("release selection failed")
	}
	click("搜索帮助")
	tt.Type("双链")
	settle(tt)
	if a.qa.help.items[0].Article.ID != "links" || a.qa.help.index != 0 {
		t.Fatal("search did not escape release filter")
	}
	click("继续问助手")
	if !a.qa.open || a.qa.help.open || !tt.Focused("问题") || !strings.HasPrefix(a.qa.input, "/help 双链") || !tt.HasText("本次只查帮助，不附带笔记") {
		t.Fatalf("new draft: %q focused=%v help=%v", a.qa.input, tt.Focused("问题"), a.qa.help.open)
	}
	before := a.qa.input
	click("ArcMD 帮助")
	click("继续问助手")
	if a.qa.input != before {
		t.Error("lost a previous draft")
	}
}

func TestHelpComposerScopeOverride(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{reply("read space"), reply("manual")}}
	a, tt := qaApp(t, model)
	a.toggleQA()
	settle(tt)
	tt.Type("怎么修改快捷键？")
	settle(tt)
	if !tt.HasText("本次只查帮助，不附带笔记") {
		t.Fatalf("scope invisible: %q", tt.Texts())
	}
	if err := tt.Click("改问空间"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("本次只查帮助，不附带笔记") || !strings.HasPrefix(a.qa.input, "/space ") || !tt.Focused("问题") {
		t.Fatalf("forced notes: %q", a.qa.input)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	s := a.qaSession(a.state.ActiveSpace().ID)
	if len(s.turns) != 1 || s.turns[0].helpQuery != "" || len(model.reqs) != 1 || len(model.reqs[0].Tools) <= 2 {
		t.Fatalf("missing space turn: %d", len(model.reqs))
	}
	qaSettle(t, tt, s.turns[0])
	tt.Type("想了解一个功能")
	settle(tt)
	if err := tt.Click("只查帮助"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.qa.input != "/help 想了解一个功能" || !tt.Focused("问题") {
		t.Fatalf("forced manual: %q", a.qa.input)
	}
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if len(s.turns) != 2 || len(model.reqs) != 2 || len(model.reqs[1].Tools) != 2 || len(model.reqs[1].Messages) != 1 || model.reqs[1].Messages[0].Text != "想了解一个功能" {
		t.Fatal("manual override ignored or sent original history")
	}
	a.ask(a.state.ActiveSpace().ID, "/space ")
	if len(s.turns) != 2 || len(model.reqs) != 2 {
		t.Fatal("empty command sent a question")
	}
	a.ask(a.state.ActiveSpace().ID, "/help")
	if !a.qa.help.open || len(s.turns) != 2 {
		t.Fatal("bare /help should browse the manual")
	}
}

func TestHelpFailureAndRetry(t *testing.T) {
	model := &scripted{}
	a, tt := qaApp(t, model)
	a.toggleQA()
	settle(tt)
	sp := a.state.ActiveSpace()
	s := a.qaSession(sp.ID)
	a.ask(sp.ID, "怎么修改快捷键？")
	settle(tt)
	if len(s.turns) != 1 || !s.turns[0].localHelp || s.turns[0].err == nil || len(s.history) != 0 || !strings.Contains(s.turns[0].answer, "/navigation#L7-L9") || !tt.HasText("排查助手问题") {
		t.Fatalf("missing offline answer or retry path: %q", tt.Texts())
	}
	if err := tt.Click("查看帮助原文"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if h := a.qa.help; !h.open || h.items[h.index].Section.From != 7 {
		t.Error("original article did not scroll to the cited section")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	model.steps = []func(agent.Request) agent.Message{reply("unused"), reply("ok [help://zh-Hans/navigation#L7-L9]")}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(s.turns) != 1 || s.turns[0].localHelp || s.turns[0].err != nil || len(s.history) != 0 || len(model.reqs) != 2 {
		t.Fatal("retry changed the space history or duplicated a turn")
	}
}

func TestHelpDiagnosticsStayLocal(t *testing.T) {
	model := &scripted{}
	a, tt := qaApp(t, model)
	a.prefs.AI.BaseURL = "https://private-service.example/v1"
	a.prefs.AI.Model = "private-model"
	a.qa.secrets = memSecrets{apiKeySecret: []byte("secret-token")}
	tt.Frame()
	a.openHelpChecks()
	settle(tt)
	checks := fmt.Sprint(a.helpChecks())
	if err := tt.Click("复制排查信息"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	report := tt.Clipboard()
	if !strings.HasPrefix(report, "ArcMD "+Version+" · ") || !tt.HasText("已复制排查信息") {
		t.Fatalf("copy missing version or success notice: %q", report)
	}
	for _, check := range a.helpChecks() {
		if !strings.Contains(report, check.title+" · "+check.detail) || !tt.HasText(check.detail) {
			t.Fatalf("copied details differ from the check shown: %q", report)
		}
	}
	for _, private := range []string{a.doc.rel, a.doc.space.Root, a.prefs.AI.BaseURL, a.prefs.AI.Model, "secret-token", "private-service"} {
		if strings.Contains(checks, private) || strings.Contains(report, private) {
			t.Fatalf("diagnostics exposed %q", private)
		}
	}
	if len(model.reqs) != 0 || len(a.qa.spaces) != 0 || !tt.HasText("基本配置完整，尚未测试连接") {
		t.Errorf("check touched a model or workspace: %q", checks)
	}
}
func TestHelpInstructionsStayReadOnly(t *testing.T) {
	for _, tc := range []struct{ question, path, action string }{
		{"如何删除一篇笔记？", "/files#L11-L13", "打开最近删除"},
		{"Git 登录失败了", "/accounts#L11-L13", "检查本机状态"},
	} {
		t.Run(tc.question, func(t *testing.T) {
			a, tt := newTestApp(t)
			a.qa.secrets = memSecrets{}
			d := a.doc
			a.toggleQA()
			settle(tt)
			tt.Type(tc.question)
			settle(tt)
			if !tt.HasText("本次只查帮助，不附带笔记") {
				t.Fatal("missing help scope before sending")
			}
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			s := a.qaSession(a.state.ActiveSpace().ID)
			if len(s.turns) != 1 || !s.turns[0].localHelp || !strings.Contains(s.turns[0].answer, tc.path) || !tt.HasText(tc.action) {
				t.Fatalf("missing offline passage or action: %q", tt.Texts())
			}
			if a.doc != d || len(s.history) != 0 || len(a.qa.spaces) != 0 || len(s.turns[0].steps) != 0 || a.qa.help.open || a.library.open {
				t.Fatal("asking for instructions touched the workspace or opened a destination")
			}
			if err := tt.Click(tc.action); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if tc.action == "打开最近删除" {
				if !a.library.open || a.library.page != libTrash || a.doc != d {
					t.Fatal("expected only the recently deleted list")
				}
			} else if !a.qa.help.open || !a.qa.help.checks || !tt.HasText("复制排查信息") {
				t.Fatal("diagnostics action did not open local checks")
			}
		})
	}
}

func TestHelpOfflineFollowUps(t *testing.T) {
	a, tt := newTestApp(t)
	a.qa.secrets = memSecrets{}
	a.toggleQA()
	settle(tt)
	sp := a.state.ActiveSpace()
	s := a.qaSession(sp.ID)
	for i, tc := range []struct{ query, answer string }{
		{"误删笔记怎么找回？", "/recovery#L3-L5"},
		{"还是不行", "/recovery#L11-L13"},
		{"试过了，还是不行", "/support#L7-L9"},
		{"然后呢", "/support#L11-L13"},
		{"怎么在 ArcMD 中使用模板？", "/daily#L7-L9"},
		{"双链怎么用", "/links#L3-L5"},
	} {
		a.ask(sp.ID, tc.query)
		settle(tt)
		if len(s.turns) != i+1 || !s.turns[i].localHelp || !strings.Contains(s.turns[i].answer, tc.answer) || len(s.history) > 0 || len(a.qa.spaces) > 0 {
			t.Fatalf("incorrect follow-up %d: %v", i, tt.Texts())
		}
	}
	last := s.turns[len(s.turns)-1]
	if !strings.Contains(last.answer, "`[[读书笔记]]`") {
		t.Fatalf("wiki syntax missing from answer: %s", last.answer)
	}
	for _, b := range last.view.blocks {
		for _, r := range b.runs {
			if r.wikiTarget != "" {
				t.Error("example created a real wiki link")
			}
		}
	}
}
func TestHelpCommandsAreAvailable(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	prev := i18n.Language()
	t.Cleanup(func() { i18n.SetLanguage(prev) })
	for _, lang := range i18n.Languages {
		i18n.SetLanguage(lang)
		for _, id := range []string{"replace", "comments", "knowledge", "reading", "files", "import", "daily", "projects", "database", "whiteboard", "export", "source", "metadata", "diagrams", "editing", "code", "tasks", "tables", "links"} {
			query := a.helpCommandQuery(id)
			if query == "" {
				t.Errorf("no command attached for %s %s", lang, id)
				continue
			}
			a.palette = palette{query: commandPrefix + query}
			if results := a.results(); len(results) == 0 {
				t.Errorf("no palette results for %s %s %q", lang, id, query)
			}
		}
	}
	i18n.SetLanguage(prev)
	a.palette = palette{}
	a.doc.ed.ReadOnly = true
	for _, id := range []string{"metadata", "diagrams", "editing", "code", "tasks", "tables", "links"} {
		if a.helpCommandQuery(id) != "" {
			t.Errorf("write command displayed while locked: %s", id)
		}
	}
	a.doc.ed.ReadOnly = false
	a.openHelp("双链怎么用")
	settle(tt)
	if err := tt.Click("查看相关命令"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.palette.open || !a.palette.searchDeferred || !strings.Contains(a.palette.query, "双链") || len(a.results()) == 0 {
		t.Errorf("wiki-link action did not lead to the available command: %q", a.palette.query)
	}
}
func TestHelpFirstRunExamples(t *testing.T) {
	for _, lang := range i18n.Languages {
		t.Run(lang, func(t *testing.T) {
			a, tt := newTestApp(t)
			a.prefs.Language = lang
			tt.SetLocale(lang)
			a.applyLanguage()
			t.Cleanup(func() { a.prefs.Language = "zh-Hans"; a.applyLanguage() })
			a.qa.secrets = memSecrets{}
			tt.Frame()
			a.toggleQA()
			settle(tt)
			tt.Type("draft")
			settle(tt)
			for i, item := range qaHelpExamples {
				query := i18n.T(item.text)
				want := []string{"recovery", "pictures", "model"}[i]
				_, only := help.Question(query, "")
				if results := help.Search(query, lang, 1); !only || len(results) == 0 || results[0].Article.ID != want {
					t.Errorf("first-run question %q does not open %s", query, want)
				}
			}
			if err := tt.Click(i18n.T(qaHelpExamples[0].text)); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			s := a.qaSession(a.state.ActiveSpace().ID)
			if len(s.turns) != 1 || !s.turns[0].localHelp || a.qa.input != "draft" || len(a.qa.spaces) > 0 || !strings.Contains(s.turns[0].answer, "help://"+lang+"/recovery") {
				t.Errorf("starter lost draft or sent a question to the wrong place: %q", tt.Texts())
			}
		})
	}
}
