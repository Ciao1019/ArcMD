package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/i18n"
)

func TestHelpToolsAndLimits(t *testing.T) {
	tools := HelpTools()
	if len(tools) != 2 || tools[0].Spec.Name != "search_help" || tools[1].Spec.Name != "read_help" {
		t.Fatalf("unexpected manual tools: %+v", tools)
	}
	search, read := tools[0].Run, tools[1].Run
	ctx := context.Background()
	result, err := search(ctx, json.RawMessage(`{"query":"误删","limit":1}`))
	if err != nil || !strings.Contains(result, "[1] help://zh-Hans/recovery") || !strings.Contains(result, "5→打开左下角") || strings.Contains(result, "[2]") {
		t.Errorf("search: %s %v", result, err)
	}
	result, err = read(ctx, json.RawMessage(`{"path":"help://en/recovery","start_line":7,"end_line":9}`))
	if err != nil || !strings.Contains(result, "L7-9 of 13") || !strings.Contains(result, "Version History") || strings.Contains(result, "Recently Deleted") {
		t.Errorf("read: %s %v", result, err)
	}
	for _, args := range []string{`{}`, `{"path":"/etc/passwd"}`, `{"path":"help://en/start/../../notes"}`, `{"path":"help://en/start","start_line":0}`, `{"path":"help://en/start","end_line":-1}`, `{"path":"help://en/start","start_line":10,"end_line":1}`, `{"path":"help://en/start","end_line":1000}`, `{"path":42}`} {
		if _, err := read(ctx, json.RawMessage(args)); err == nil {
			t.Errorf("invalid read %s", args)
		}
	}
	for _, args := range []string{`{}`, `{"query":" "}`, `{"query":1}`, `[`} {
		if _, err := search(ctx, json.RawMessage(args)); err == nil {
			t.Errorf("invalid search %s", args)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, tool := range tools {
		if _, err := tool.Run(cancelled, json.RawMessage(`{"query":"templates","path":"help://en/start"}`)); !errors.Is(err, context.Canceled) {
			t.Errorf("%s ignored cancellation", tool.Spec.Name)
		}
	}
	if prompt := HelpPrompt("误删的笔记怎么恢复", "v-test"); !strings.Contains(prompt, "help://zh-Hans/recovery") || !strings.Contains(prompt, "v-test") || strings.Contains(prompt, "<selection>") {
		t.Errorf("prompt: %s", prompt)
	}
}

func TestOfflineAnswerUsesOneValidPassage(t *testing.T) {
	prev := i18n.Language()
	defer i18n.SetLanguage(prev)
	i18n.SetLanguage("zh-Hans")
	for _, tc := range []struct {
		query, path string
		line        int
	}{
		{"误删的笔记怎么恢复？", "zh-Hans/recovery", 3},
		{"怎么删除一篇笔记？", "zh-Hans/files", 11},
		{"如何建立資料夾？", "zh-Hant/files", 3},
		{"如何變更字型？", "zh-Hant/appearance", 7},
		{"Git 登录失败了", "zh-Hans/accounts", 11},
		{"Why can't I sign in?", "en/accounts", 7},
		{"How do I create my first note?", "en/start", 3},
		{"怎么修改快捷键？", "zh-Hans/navigation", 7},
		{"怎麼恢復誤刪的筆記？", "zh-Hant/recovery", 3},
		{"How do I recover a deleted note?", "en/recovery", 3},
		{"Why isn't sync working?", "en/sync-errors", 7},
		{"Sync failed", "en/sync-errors", 7},
		{"同步失敗", "zh-Hant/sync-errors", 7},
		{"如何检查更新", "zh-Hans/updates", 7},
	} {
		s := LocalHelp(tc.query)
		cites := Citations(s)
		if len(cites) != 1 || cites[0].Path != help.Prefix+tc.path || cites[0].From != tc.line {
			t.Errorf("%q: %s", tc.query, s)
			continue
		}
		c := cites[0]
		a := help.Lookup(c.Path)
		if !a.Range(c.From, c.To) || !strings.Contains(s, a.Excerpt(c.From, c.To)) {
			t.Errorf("ungrounded excerpt %s", s)
		}
	}
	if answer := LocalHelp("How can I train a dragon?"); !strings.Contains(answer, "No match") || i18n.Language() != "zh-Hans" {
		t.Errorf("wrong language for no results %q in %s", answer, i18n.Language())
	}
	if answer := LocalHelp("xyzzynonexistent"); !strings.Contains(answer, "没有找到") || len(Citations(answer)) > 0 {
		t.Errorf("unrelated query %s", answer)
	}
}
