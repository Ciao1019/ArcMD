package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/spacefs"
	"github.com/egoist/mygo/ui"
)

func TestHelpOfflineBrowseAndNavigate(t *testing.T) {
	a, tt := newTestApp(t)
	doc := a.doc
	a.qa.secrets = memSecrets{}
	tt.Frame()
	tt.Key(0, ui.KeyF1)
	settle(tt)
	if !a.qa.help.open || !tt.Focused("搜索帮助") || !tt.HasText("开始使用 ArcMD") {
		t.Fatalf("help did not open: %q", tt.Texts())
	}
	tt.Type("zzzzzzzznone")
	settle(tt)
	if !tt.HasText("没有匹配的结果") {
		t.Fatalf("missing empty state: %q", tt.Texts())
	}
	if err := tt.Click("清除搜索"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.Type("误删")
	settle(tt)
	if !tt.HasText("打开最近删除") || !tt.HasText("查看版本历史") {
		t.Fatalf("results: %q", tt.Texts())
	}
	if err := tt.Click("查看版本历史"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.qa.help.open || !a.versions.open || a.versions.for_ != doc || a.doc != doc {
		t.Fatal("version action replaced the document or failed to open history")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	a.openHelp("误删")
	settle(tt)
	if err := tt.Click("打开最近删除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.library.open || a.library.page != libTrash || a.qa.help.open || a.doc != doc {
		t.Fatal("trash action did not just open Recently Deleted")
	}
}

func TestHelpNarrowKeyboardAndChecks(t *testing.T) {
	a, tt := newTestApp(t)
	a.qa.secrets = memSecrets{}
	tt.Resize(590, 490)
	tt.Frame()
	a.openHelp("")
	settle(tt)
	// Check navigation against the actual directory order. Inserting a
	// guide between Getting Started and Spaces must not change the target.
	h := &a.qa.help
	if len(h.items) < 2 || h.index != 0 || h.items[0].Article.ID != "start" {
		t.Fatal("expected the first guide to be selected")
	}
	for i := 1; i < len(h.items); i++ {
		want := h.items[i].Article
		tt.Key(0, ui.KeyDown)
		settle(tt)
		if h.index != i || h.detail {
			t.Fatalf("arrow selected %d instead of %d", h.index, i)
		}
		tt.Key(0, ui.KeyEnter)
		settle(tt)
		if !h.detail || !tt.HasText(want.Title) || !tt.HasText(want.Sections[0].Heading) || !tt.HasText(want.Sections[0].Text) {
			t.Fatalf("selected guide %q did not open: %q", want.ID, tt.Texts())
		}
		if strings.Count(strings.Join(tt.Texts(), "\n"), "检查本机状态") != 1 {
			t.Fatalf("expected exactly one local checks button on %s", want.ID)
		}
		if want.ID == "spaces" {
			break
		}
		if err := tt.Click("返回帮助"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if !tt.Focused("搜索帮助") || h.index != i {
			t.Fatal("lost keyboard focus or selection after returning to the directory")
		}
	}
	if h.items[h.index].Article.ID != "spaces" || !a.qa.help.detail || !tt.HasText("笔记保存在哪里") {
		t.Fatalf("article: %q", tt.Texts())
	}
	if err := tt.Click("返回帮助"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.Focused("搜索帮助") {
		t.Fatal("no keyboard focus after navigating back")
	}
	if err := tt.Click("检查本机状态"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("还没有设置 API Key") || !tt.HasText("未安装云端同步插件") {
		t.Fatalf("diagnostics: %q", tt.Texts())
	}
	if err := tt.Click("助手 · API · 查看指南"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("助手连不上或模型报错") {
		t.Fatalf("troubleshooting: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.qa.help.open {
		t.Fatal("Escape did not dismiss help")
	}
}

func TestHelpWithoutModelInAssistant(t *testing.T) {
	a, tt := newTestApp(t)
	a.qa.secrets = memSecrets{}
	doc := a.doc
	a.toggleQA()
	settle(tt)
	tt.Type("我昨天写的笔记不小心删了，怎么找回来？")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	s := a.qaSession(a.state.ActiveSpace().ID)
	if len(s.turns) != 1 || !s.turns[0].localHelp || s.turns[0].err != nil || !strings.Contains(s.turns[0].answer, "最近删除") || len(a.qa.spaces) != 0 || len(s.history) != 0 {
		t.Fatalf("offline answer: %q", tt.Texts())
	}
	if !tt.HasText("来自离线帮助") || !tt.HasText("打开最近删除") {
		t.Fatalf("missing actions: %q", tt.Texts())
	}
	if err := tt.Click("查看帮助原文"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.qa.help.open || a.doc != doc || !tt.HasText("找回误删的笔记和丢失的内容") {
		t.Fatalf("citation: %q", tt.Texts())
	}
}

func TestHelpIsolationAndCitations(t *testing.T) {
	for _, mode := range []agent.Mode{agent.ModeAsk, agent.ModeAssistant} {
		t.Run(string(mode), func(t *testing.T) {
			model := &scripted{steps: []func(agent.Request) agent.Message{
				call(agent.ToolSearchHelp, `{"query":"误删"}`),
				call(agent.ToolReadHelp, `{"path":"help://zh-Hans/recovery","start_line":3,"end_line":5}`),
				call(agent.ToolRead, `{"path":"Welcome.md"}`),
				reply("打开最近删除 [help://zh-Hans/recovery#L3-L5]。"),
				reply("在 Windows 上同样可以从资料库进入。"),
				reply("普通回答。"),
			}}
			a, tt := qaApp(t, model)
			a.setQAMode(mode)
			a.doc.ed.SetSelection(0, 5)
			sp := a.state.ActiveSpace()
			s := a.qaSession(sp.ID)
			s.history = []agent.Message{{Role: agent.User, Text: "private question"}, {Role: agent.Assistant, Text: "private answer"}}
			a.toggleQA()
			settle(tt)
			tt.Type("ArcMD 里怎么恢复误删的文档？")
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			if len(s.turns) != 1 {
				t.Fatalf("turns %d", len(s.turns))
			}
			qaSettle(t, tt, s.turns[0])
			turn := s.turns[0]
			if len(model.reqs) != 4 || len(turn.steps) != 3 || !turn.steps[2].failed || len(turn.view.refs) != 1 || len(a.qa.spaces) != 0 || len(s.history) != 2 {
				t.Fatalf("ungrounded call or leaked space: steps=%d refs=%+v messages=%d", len(turn.steps), turn.view.refs, len(s.history))
			}
			if len(turn.steps[0].ensureHits()) == 0 || !strings.Contains(turn.view.refs[0].excerpt, "30 天") {
				t.Fatalf("no local excerpt: %+v", turn.view.refs)
			}
			if err := tt.Click("来源：找回误删的笔记和丢失的内容"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.qa.help.open || a.qa.help.items[a.qa.help.index].Section.From != 3 {
				t.Fatal("citation did not open the matching section")
			}
			tt.Key(0, ui.KeyEscape)
			settle(tt)
			a.ask(sp.ID, "那 Windows 上呢？")
			qaSettle(t, tt, s.turns[1])
			for _, req := range model.reqs {
				if len(req.Tools) != 2 || req.Tools[0].Name != agent.ToolSearchHelp || req.Tools[1].Name != agent.ToolReadHelp || strings.Contains(req.System, sp.Name) || strings.Contains(req.System, "Welcome.md") || strings.Contains(req.System, "<selection>") || strings.Contains(req.Messages[0].Text, "private") {
					t.Fatalf("space context in help request: %+v", req)
				}
			}
			a.ask(sp.ID, "这个空间有什么笔记？")
			if req := model.reqs[5]; len(req.Messages) != 3 || !strings.Contains(req.System, sp.Name) {
				t.Fatal("ordinary chat did not resume its own history")
			}
			restored := &qaSession{}
			hydrateQASession(restored, a.snapshotQASession(sp.ID, s), a.now)
			if restored.turns[0].helpQuery == "" || restored.turns[2].helpQuery != "" {
				t.Fatal("help mode lost on chat reload")
			}
		})
	}
}

func TestHelpUntrustedReferencesCannotReadSpace(t *testing.T) {
	text := "[secret.md#L1] [help://zh-Hans/unknown#L1] [help://zh-Hans/recovery#L1000] ![photo](assets/private.png) [[Secret]]"
	turn := &qaTurn{helpQuery: "/help", answer: text}
	s := &qaSession{turns: []*qaTurn{turn}}
	s.visibleRowsWith(func() *spacefs.FS { t.Fatal("unexpected workspace read"); return nil })
	if len(turn.view.refs) != 0 {
		t.Fatalf("unexpected citations: %+v", turn.view.refs)
	}
	for _, b := range turn.view.blocks {
		for _, r := range b.runs {
			if r.imageURL != "" || r.url != "" || r.wikiTarget != "" {
				t.Fatalf("unsafe link %+v", r)
			}
		}
	}
}

func TestReadHelpStepMeta(t *testing.T) {
	article := help.Lookup("help://zh-Hans/recovery")
	if article == nil {
		t.Fatal("missing recovery help article")
	}
	for _, tc := range []struct {
		name  string
		args  string
		from  int
		to    int
		scope string
	}{
		{"path only", `{"path":"help://zh-Hans/recovery"}`, 1, article.LineCount(), ""},
		{"start only", `{"path":"help://zh-Hans/recovery","start_line":7}`, 7, article.LineCount(), "第 7 行起"},
		{"explicit range", `{"path":"help://zh-Hans/recovery","start_line":3,"end_line":5}`, 3, 5, "第 3–5 行"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			meta := stepMeta(agent.ToolCall{Name: agent.ToolReadHelp, Args: tc.args})
			if meta.docPath != article.Path || meta.subject != article.Title || meta.from != tc.from || meta.to != tc.to || meta.scope != tc.scope {
				t.Fatalf("got %+v, want from=%d to=%d scope=%q", meta, tc.from, tc.to, tc.scope)
			}
		})
	}
}

func TestHelpSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render ArcMD Help")
	for _, name := range []string{"index", "search", "narrow", "checks", "assistant", "empty", "en", "zh-Hant"} {
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			if name == "en" || name == "zh-Hant" {
				a.prefs.Language = name
				tt.SetLocale(name)
				a.applyLanguage()
				t.Cleanup(func() { a.prefs.Language = "zh-Hans"; a.applyLanguage() })
			}
			a.qa.secrets = memSecrets{}
			tt.Resize(1240, 820)
			tt.Frame()
			switch name {
			case "assistant", "empty":
				a.toggleQA()
				settle(tt)
				if name == "assistant" {
					a.ask(a.state.ActiveSpace().ID, "误删的笔记怎么恢复？")
				}
			case "narrow":
				tt.Resize(550, 510)
				a.openHelpCitation(agent.Citation{Path: "help://zh-Hans/recovery", From: 7, To: 9})
			case "search":
				tt.SetDark(true)
				a.openHelp("图片不显示")
			case "checks":
				a.openHelp("")
				a.qa.help.checks = true
			default:
				a.openHelp("")
			}
			settle(tt)
			if (name == "en" || name == "zh-Hant") && (i18n.Language() != name || !tt.HasText(map[string]string{"en": "ArcMD Help", "zh-Hant": "ArcMD 說明"}[name])) {
				t.Fatalf("wrong language %s: %v", i18n.Language(), tt.Texts())
			}
			savePNG(t, filepath.Join(dir, "help-"+name+".png"), tt)
		})
	}
}
