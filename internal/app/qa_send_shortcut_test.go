package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func settleQAReveal(t *testing.T, tt *ui.Tester, s *qaSession) {
	t.Helper()
	for range 20 {
		tt.Frame()
		if !s.running() {
			return
		}
		tt.Advance(150 * time.Millisecond)
	}
	t.Fatalf("qa session still running/revealing after settling")
}

func openQAComposer(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	tt.Frame()
	if !a.qa.open {
		tt.Key(ui.Cmd, ui.KeyJ)
		tt.Frame()
		tt.Advance(slide)
		tt.Frame()
	}
	if !tt.Focused("问题") {
		if err := tt.Click("问题"); err != nil {
			t.Fatalf("focus qa composer: %v", err)
		}
		tt.Frame()
	}
}

func TestQASendShortcutModesAndComposerGrowth(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("收到1"),
		reply("收到2"),
		reply("收到3"),
		reply("收到4"),
		reply("收到5"),
		reply("收到6"),
	}}
	a, tt := qaApp(t, model)
	openQAComposer(t, a, tt)

	cmdLabel := fmt.Sprintf("发送 (%s+Enter)", qaSendModName())
	s := a.qaSession(a.state.ActiveSpace().ID)

	// 1. Default mode ("enter"): empty Enter must not insert a newline or send.
	singleRect, ok := tt.Find("问题")
	if !ok {
		t.Fatal("missing qa composer rect")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.qa.input != "" || len(s.turns) != 0 {
		t.Fatalf("empty Enter mutated draft=%q turns=%d", a.qa.input, len(s.turns))
	}

	// Shift+Enter inserts a newline and grows the multiline composer; Enter sends both lines.
	tt.Type("第一行")
	tt.Frame()
	if _, ok := tt.Find("发送 (Enter)"); !ok {
		t.Fatalf("default mode should expose Enter send label")
	}
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	tt.Frame()
	if len(s.turns) != 0 {
		t.Fatalf("Shift+Enter should not send, got %d turns", len(s.turns))
	}
	if a.qa.input != "第一行\n第二行" {
		t.Fatalf("draft after Shift+Enter = %q, want %q", a.qa.input, "第一行\n第二行")
	}
	multiRect, ok := tt.Find("问题")
	if !ok || multiRect.H <= singleRect.H {
		t.Fatalf("multiline composer did not grow: single=%.1f multi=%.1f", singleRect.H, multiRect.H)
	}
	tt.Key(0, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 1 || s.turns[0].question != "第一行\n第二行" {
		t.Fatalf("Enter in default mode: turns=%d question=%q", len(s.turns), firstTurnQuestion(s))
	}
	if a.qa.input != "" {
		t.Fatalf("draft not cleared after send: %q", a.qa.input)
	}

	// Cmd/Ctrl+Enter also sends in default mode.
	tt.Type("快捷键发送")
	tt.Key(ui.Cmd, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 2 || s.turns[1].question != "快捷键发送" {
		t.Fatalf("Cmd+Enter in default mode failed: turns=%d", len(s.turns))
	}

	// 2. Multiline mode ("multiline"): single-line Enter sends, multiline Enter inserts newline.
	a.prefs.AI.SendShortcut = prefs.AISendCmdEnterMultiline
	a.modelChanged()
	tt.Frame()

	tt.Type("单行直接发")
	tt.Frame()
	if _, ok := tt.Find("发送 (Enter)"); !ok {
		t.Fatalf("multiline mode with single-line draft should show Enter label")
	}
	tt.Key(0, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 3 || s.turns[2].question != "单行直接发" {
		t.Fatalf("single-line Enter in multiline mode failed: turns=%d", len(s.turns))
	}

	// Enter multiline via Shift+Enter -> subsequent bare Enter inserts another newline instead of sending.
	tt.Type("首行")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("次行")
	tt.Frame()
	if _, ok := tt.Find(cmdLabel); !ok {
		t.Fatalf("multiline draft should switch send button label to %q", cmdLabel)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Type("三行")
	tt.Frame()
	if len(s.turns) != 3 {
		t.Fatalf("bare Enter on multiline draft should not send, turns=%d", len(s.turns))
	}
	if a.qa.input != "首行\n次行\n三行" {
		t.Fatalf("multiline draft = %q, want 3 lines", a.qa.input)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 4 || s.turns[3].question != "首行\n次行\n三行" {
		t.Fatalf("Cmd+Enter on multiline draft failed: turns=%d", len(s.turns))
	}

	// Deleting back to a single line restores Enter sending.
	tt.Type("甲")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Frame()
	if _, ok := tt.Find(cmdLabel); !ok {
		t.Fatalf("expected %q once draft has newline", cmdLabel)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if _, ok := tt.Find("发送 (Enter)"); !ok {
		t.Fatalf("expected Enter send label after deleting back to single line")
	}
	tt.Key(0, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 5 || s.turns[4].question != "甲" {
		t.Fatalf("Enter after returning to single line failed: turns=%d", len(s.turns))
	}

	// 3. Always Cmd/Ctrl+Enter mode ("cmd-enter"): bare Enter always inserts newline.
	a.prefs.AI.SendShortcut = prefs.AISendCmdEnter
	a.modelChanged()
	tt.Frame()
	if _, ok := tt.Find(cmdLabel); !ok {
		t.Fatalf("always cmd-enter mode should show %q", cmdLabel)
	}
	tt.Type("第一段")
	tt.Key(0, ui.KeyEnter)
	tt.Type("第二段")
	tt.Frame()
	if len(s.turns) != 5 {
		t.Fatalf("bare Enter in cmd-enter mode should not send, turns=%d", len(s.turns))
	}
	if a.qa.input != "第一段\n第二段" {
		t.Fatalf("cmd-enter draft = %q, want %q", a.qa.input, "第一段\n第二段")
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	settleQAReveal(t, tt, s)
	if len(s.turns) != 6 || s.turns[5].question != "第一段\n第二段" {
		t.Fatalf("Cmd+Enter in cmd-enter mode failed: turns=%d", len(s.turns))
	}
}

func TestQASendShortcutSettingsUIAndPersistence(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("好的"),
	}}
	a, tt := qaApp(t, model)
	openQAComposer(t, a, tt)

	// Keep an unsent draft while changing the setting.
	tt.Type("未发送草稿")
	tt.Frame()

	mod := qaSendModName()
	multilineChoice := fmt.Sprintf("%s + Enter 发送多行提示词", mod)
	alwaysChoice := fmt.Sprintf("始终 %s + Enter", mod)

	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "发送快捷键")
	if !tt.HasText("发送快捷键") || !tt.HasText("Enter") {
		t.Fatalf("AI settings missing send shortcut row: %q", tt.Texts())
	}

	// Switch to multiline mode via UI menu.
	if err := tt.Click("Enter"); err != nil {
		t.Fatalf("open send shortcut menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click(multilineChoice); err != nil {
		t.Fatalf("select multiline shortcut: %v", err)
	}
	tt.Frame()
	if got := a.qaSendShortcut(); got != prefs.AISendCmdEnterMultiline {
		t.Fatalf("qaSendShortcut = %q, want %q", got, prefs.AISendCmdEnterMultiline)
	}
	saved, err := prefs.Store{Path: a.prefStore.Path}.Load()
	if err != nil || saved.AI.SendShortcut != prefs.AISendCmdEnterMultiline {
		t.Fatalf("saved SendShortcut = %q (err=%v), want %q", saved.AI.SendShortcut, err, prefs.AISendCmdEnterMultiline)
	}

	// Switch to always Cmd/Ctrl+Enter mode.
	if err := tt.Click(multilineChoice); err != nil {
		t.Fatalf("reopen send shortcut menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click(alwaysChoice); err != nil {
		t.Fatalf("select always cmd-enter: %v", err)
	}
	tt.Frame()
	saved, err = prefs.Store{Path: a.prefStore.Path}.Load()
	if err != nil || saved.AI.SendShortcut != prefs.AISendCmdEnter {
		t.Fatalf("saved SendShortcut = %q (err=%v), want %q", saved.AI.SendShortcut, err, prefs.AISendCmdEnter)
	}

	// Close settings and verify draft is preserved and new shortcut is active immediately.
	a.settingsOpen = false
	a.modelChanged()
	tt.Frame()
	if a.qa.input != "未发送草稿" {
		t.Fatalf("draft lost after settings switch: %q", a.qa.input)
	}
	if err := tt.Click("问题"); err != nil {
		t.Fatalf("refocus composer: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	s := a.qaSession(a.state.ActiveSpace().ID)
	if len(s.turns) != 0 || !strings.Contains(a.qa.input, "\n") {
		t.Fatalf("cmd-enter mode not active after settings change: turns=%d draft=%q", len(s.turns), a.qa.input)
	}
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if len(s.turns) != 1 {
		t.Fatalf("Cmd+Enter did not send after settings change: turns=%d", len(s.turns))
	}

	// Switch back to Enter and confirm default normalizes to empty on disk.
	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "发送快捷键")
	if err := tt.Click(alwaysChoice); err != nil {
		t.Fatalf("open send shortcut menu to reset: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Enter"); err != nil {
		t.Fatalf("select Enter: %v", err)
	}
	tt.Frame()
	saved, err = prefs.Store{Path: a.prefStore.Path}.Load()
	if err != nil || saved.AI.SendShortcut != "" || saved.AI.EffectiveSendShortcut() != prefs.AISendEnter {
		t.Fatalf("reset SendShortcut = %q (effective=%q, err=%v), want default", saved.AI.SendShortcut, saved.AI.EffectiveSendShortcut(), err)
	}
}

func TestQASendShortcutIgnoresEnterDuringIMEComposition(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("不应提前触发"),
	}}
	a, tt := qaApp(t, model)
	openQAComposer(t, a, tt)

	s := a.qaSession(a.state.ActiveSpace().ID)
	tt.Type("你好")
	tt.Compose("ceshi", 5)
	tt.Frame()

	tt.Key(0, ui.KeyEnter)
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if len(s.turns) != 0 {
		t.Fatalf("Enter/Cmd+Enter during IME composition must not send, got %d turns", len(s.turns))
	}
}

func firstTurnQuestion(s *qaSession) string {
	if len(s.turns) == 0 {
		return ""
	}
	return s.turns[0].question
}
