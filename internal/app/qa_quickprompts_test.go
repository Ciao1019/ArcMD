package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

func TestQuickPromptsLocalizedDefaultsAndTargets(t *testing.T) {
	a, _ := newTestApp(t)
	t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	for _, language := range []string{"zh-Hans", "zh-Hant", "en"} {
		i18n.SetLanguage(language)
		for _, action := range qaSelectionQuickActions {
			selected, doc := a.qaQuickPrompt(action.kind, true), a.qaQuickPrompt(action.kind, false)
			if selected == "" || doc == "" || selected == doc {
				t.Fatalf("%s %s has invalid defaults: %q, %q", language, action.kind, selected, doc)
			}
			if language != "zh-Hans" && (selected == action.selection || doc == action.document || i18n.T(action.label) == action.label) {
				t.Fatalf("%s %s is missing a translation", language, action.kind)
			}
		}
	}

	// Ensure en.go does not shadow en_assistant.go's canonical English prompts
	// and menu terminology, and zh_hant.go uses consistent "助手 / 交給助手" wording.
	i18n.SetLanguage("en")
	if got := a.qaQuickPrompt("polish", true); got != "Please polish the selected text for clarity and flow while preserving its meaning, and update that section directly in the document." {
		t.Fatalf("en_assistant polish prompt was shadowed: %q", got)
	}
	if note := i18n.T("用于助手的选区按钮和编辑器右键「交给助手」。保存后生效，文档写入仍遵循原有权限。"); !strings.Contains(note, "Ask Assistant") || strings.Contains(note, "Send to Assistant") {
		t.Fatalf("unexpected English settings note: %q", note)
	}
	i18n.SetLanguage("zh-Hant")
	if note := i18n.T("用于助手的选区按钮和编辑器右键「交给助手」。保存后生效，文档写入仍遵循原有权限。"); !strings.Contains(note, "交給助手") || strings.Contains(note, "助理") {
		t.Fatalf("unexpected Traditional Chinese settings note: %q", note)
	}

	i18n.SetLanguage("en")
	a.prefs.AI.SetQuickPrompts([]prefs.QuickPrompt{
		{ID: "polish", Name: "Tighten", Prompt: "Check {{target}}; keep {{unknown}}."},
	})
	if got := a.qaQuickPrompt("polish", true); got != "Check the selected text; keep {{unknown}}." {
		t.Fatalf("selected=%q", got)
	}
	if got := a.qaQuickPrompt("polish", false); got != "Check the current document; keep {{unknown}}." {
		t.Fatalf("document=%q", got)
	}
	// Removing a built-in shortcut still keeps command-palette built-in fallback safe.
	if got := a.qaQuickPrompt("rewrite", true); !strings.Contains(got, "Please rewrite the selected text") {
		t.Fatalf("removed built-in fallback=%q", got)
	}
	a.prefs.AI.SetQuickPrompts([]prefs.QuickPrompt{
		{ID: "polish", Prompt: "Keep formatting."},
	})
	if got := a.qaQuickPrompt("polish", true); got != "Keep formatting.\n\nApply the instructions above to the selected text." {
		t.Fatalf("plain selection=%q", got)
	}
	if got := a.qaQuickPrompt("polish", false); got != "Keep formatting.\n\nApply the instructions above to the current document." {
		t.Fatalf("plain document=%q", got)
	}
}

func TestQuickPromptsNativeSettingsAndDispatch(t *testing.T) {
	model := &scripted{steps: []func(agent.Request) agent.Message{
		reply("选区日文直译完成。"),
		reply("右键短摘要完成。"),
		reply("面板短摘要完成。"),
		reply("自定义全文摘要完成。"),
		reply("默认全文摘要完成。"),
		reply("恢复的原始翻译提示词。"),
	}}
	a, tt := qaApp(t, model)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tt.Frame()
	}
	field := func(label, text string) {
		t.Helper()
		scrollSettingsTo(t, tt, label)
		click(label)
		tt.Type(text)
		tt.Frame()
	}
	open := func() {
		t.Helper()
		a.openSettings(tabAI)
		scrollSettingsTo(t, tt, "快捷提示词")
	}
	close := func() {
		t.Helper()
		a.settingsOpen = false
		a.modelChanged()
		settle(tt)
	}
	assertPrompt := func(i int, want, selection string) {
		t.Helper()
		if len(model.reqs) != i+1 {
			t.Fatalf("want %d model requests, got %d", i+1, len(model.reqs))
		}
		req := model.reqs[i]
		if got := req.Messages[len(req.Messages)-1].Text; got != want {
			t.Fatalf("prompt[%d] = %q; want %q", i, got, want)
		}
		if selection != "" && !strings.Contains(req.System, "<selection>\n"+selection+"\n</selection>") {
			t.Fatalf("req[%d]: selected content did not stay in the existing selection context", i)
		}
		if selection == "" && strings.Contains(req.System, "<selection>") {
			t.Fatalf("req[%d]: empty selection should not supply a selection context", i)
		}
	}

	// 1. Customize both title and prompt of a built-in shortcut ("translate"),
	// customize prompt of "summarize", and remove built-in "rewrite".
	open()
	// Top toolbar controls share exact 32px height; pristine built-in has disabled save & reset.
	pickerRect, okP := tt.Find("润色")
	addRect, okA := tt.Find("新建快捷指令")
	if !okP || !okA || math.Abs(float64(pickerRect.H-32)) > 0.5 || math.Abs(float64(addRect.H-32)) > 0.5 {
		t.Fatalf("toolbar controls height mismatch: picker=%+v (%v) add=%+v (%v)", pickerRect, okP, addRect, okA)
	}
	scrollSettingsTo(t, tt, "保存快捷提示词")
	if n, ok := tt.AccessNamed("保存快捷提示词"); !ok || !n.Disabled {
		t.Fatalf("save button should be disabled when pristine: ok=%v disabled=%v", ok, n.Disabled)
	}
	if n, ok := tt.AccessNamed("恢复此项默认"); !ok || !n.Disabled {
		t.Fatalf("reset item button should be disabled when pristine: ok=%v disabled=%v", ok, n.Disabled)
	}
	scrollSettingsTo(t, tt, "润色")
	click("润色")
	click("翻译")
	field("快捷指令名称", "日文直译")
	field("快捷指令提示词", "把{{target}}翻成日语")
	// The first change must not rebuild the focused editor between keystrokes.
	tt.Type("，不解释。")
	tt.Frame()
	scrollSettingsTo(t, tt, "保存快捷提示词")
	click("保存快捷提示词")
	if got, ok := a.prefs.AI.FindQuickPrompt("translate"); !ok || got.Name != "日文直译" || got.Prompt != "把{{target}}翻成日语，不解释。" {
		t.Fatalf("built-in title/prompt override not saved: ok=%v got=%+v", ok, got)
	}

	scrollSettingsTo(t, tt, "日文直译")
	click("日文直译")
	click("改写")
	scrollSettingsTo(t, tt, "移除快捷指令")
	click("移除快捷指令")
	if _, ok := a.prefs.AI.FindQuickPrompt("rewrite"); ok {
		t.Fatal("built-in rewrite should have been removed")
	}

	scrollSettingsTo(t, tt, "日文直译")
	click("日文直译")
	click("总结")
	field("快捷指令提示词", "列出{{target}}的行动项。")
	scrollSettingsTo(t, tt, "保存快捷提示词")
	click("保存快捷提示词")

	// 2. Cancel new shortcut leaves no draft persisted; then save a custom shortcut.
	scrollSettingsTo(t, tt, "新建快捷指令")
	click("新建快捷指令")
	field("快捷指令名称", "未保存的草稿")
	scrollSettingsTo(t, tt, "取消新建")
	click("取消新建")
	if len(a.prefs.AI.EffectiveQuickPrompts()) != 3 {
		t.Fatalf("cancel persisted an unsaved shortcut: %+v", a.prefs.AI.EffectiveQuickPrompts())
	}

	scrollSettingsTo(t, tt, "新建快捷指令")
	click("新建快捷指令")
	field("快捷指令名称", "列成三条")
	field("快捷指令提示词", "把{{target}}压成三条。")
	scrollSettingsTo(t, tt, "保存快捷提示词")
	click("保存快捷提示词")
	items := a.prefs.AI.EffectiveQuickPrompts()
	if len(items) != 4 || items[3].Name != "列成三条" {
		t.Fatalf("custom shortcut not saved: %+v", items)
	}
	customID := items[3].ID

	// 3. Reload from disk as on restart.
	restarted, err := a.prefStore.Load()
	if err != nil {
		t.Fatalf("reload prefs: %v", err)
	}
	if tr, ok := restarted.AI.FindQuickPrompt("translate"); !ok || tr.Name != "日文直译" || tr.Prompt == "" {
		t.Fatalf("reloaded translate mismatch: ok=%v tr=%+v", ok, tr)
	}
	if _, ok := restarted.AI.FindQuickPrompt("rewrite"); ok {
		t.Fatal("removed built-in rewrite resurrected on reload")
	}
	if cu, ok := restarted.AI.FindQuickPrompt(customID); !ok || cu.Name != "列成三条" {
		t.Fatalf("reloaded custom mismatch: ok=%v cu=%+v", ok, cu)
	}
	close()
	a.prefs.AI = restarted.AI

	// 4. Selection bar is strictly single-row (no second "自定义快捷指令" row, no "⋯"),
	// reflects renamed/removed built-ins and custom items inline, and dispatches directly.
	a.doc.ed.SetSelection(0, 0)
	content := "这是原文 {{target}}"
	a.doc.ed.ReplaceText(nil, content)
	a.doc.ed.SetSelection(0, ui.UTF16Len(content))
	a.qa.open = true
	a.modelChanged()
	settle(tt)

	if _, bad := tt.AccessNamed("自定义快捷指令"); bad {
		t.Fatal("selection bar must not render a second-row 自定义快捷指令 button")
	}
	if _, bad := tt.AccessNamed("改写"); bad {
		t.Fatal("removed built-in 改写 must not appear in selection bar")
	}
	rPolish, ok1 := tt.Find("润色")
	rTrans, ok2 := tt.Find("日文直译")
	rSum, ok3 := tt.Find("总结")
	rCustom, ok4 := tt.Find("列成三条")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("missing single-row quick action pills: %v %v %v %v", ok1, ok2, ok3, ok4)
	}
	if math.Abs(float64(rPolish.Y-rTrans.Y)) > 1 || math.Abs(float64(rPolish.Y-rSum.Y)) > 1 || math.Abs(float64(rPolish.Y-rCustom.Y)) > 1 {
		t.Fatalf("quick action pills wrapped onto multiple rows: polish.Y=%.1f trans.Y=%.1f sum.Y=%.1f custom.Y=%.1f", rPolish.Y, rTrans.Y, rSum.Y, rCustom.Y)
	}

	click("日文直译")
	tt.Advance(2 * time.Second)
	assertPrompt(0, "把当前选中的内容翻成日语，不解释。", content)

	// 5. Editor context menu "交给助手" mirrors the exact same list: renamed, removed, custom.
	box, ok := tt.Find("文档")
	if !ok {
		t.Fatal("document surface not found")
	}
	caret, _, ok := a.doc.ed.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	if !ok {
		t.Fatal("missing selection bounds")
	}
	tt.RightClickAt(ui.Point{X: box.X + caret.X + 4, Y: box.Y + caret.Y + caret.H/2})
	click("交给助手")
	if _, bad := tt.AccessNamed("改写表达"); bad {
		t.Fatal("removed built-in 改写表达 must not appear in editor context menu")
	}
	if _, ok := tt.AccessNamed("日文直译"); !ok {
		t.Fatal("renamed built-in 日文直译 missing from editor context menu")
	}
	click("列成三条")
	tt.Advance(2 * time.Second)
	assertPrompt(1, "把当前选中的内容压成三条。", content)

	// 6. Clicking the custom pill directly in the single-row selection bar dispatches the same prompt.
	click("列成三条")
	tt.Advance(2 * time.Second)
	assertPrompt(2, "把当前选中的内容压成三条。", content)

	// 7. Command Palette "让助手总结当前文档" omits <selection> AND preserves selection bar,
	// consistently both with and without a summarize override, and does not clobber draft while running.
	runSummarizePalette := func() {
		t.Helper()
		a.openPalette()
		a.palette.query = "让助手总结当前文档"
		for _, action := range a.results() {
			if action.title == "让助手总结当前文档" {
				a.runPaletteAction(action)
				return
			}
		}
		t.Fatal("document summary command missing")
	}
	runSummarizePalette()
	tt.Advance(2 * time.Second)
	assertPrompt(3, "列出当前文档的行动项。", "")
	if got := a.qaSelection(); got != content {
		t.Fatalf("document summary command should not dismiss selection bar: got %q; want %q", got, content)
	}

	// Remove summarize override -> default document summary should also omit <selection> without dismissing.
	curList := a.prefs.AI.EffectiveQuickPrompts()
	for i := range curList {
		if curList[i].ID == "summarize" {
			curList[i].Prompt = ""
		}
	}
	a.prefs.AI.SetQuickPrompts(curList)
	a.savePrefs()
	settle(tt)
	runSummarizePalette()
	tt.Advance(2 * time.Second)
	assertPrompt(4, fmt.Sprintf("请总结当前文档《%s》的核心要点和关键结论。", a.doc.title()), "")
	if got := a.qaSelection(); got != content {
		t.Fatalf("default document summary command should preserve selection bar: got %q; want %q", got, content)
	}

	// While a turn is running, document summary command must not overwrite user draft input.
	sp := a.state.ActiveSpace()
	sess := a.qaSession(sp.ID)
	sess.cancel = func() {}
	a.qa.input = "我的未发送草稿"
	runSummarizePalette()
	if a.qa.input != "我的未发送草稿" {
		t.Fatalf("running turn draft overwritten: %q", a.qa.input)
	}
	sess.cancel = nil

	// 8. Reset single built-in item restores both its title and prompt.
	open()
	click("润色")
	click("日文直译")
	scrollSettingsTo(t, tt, "恢复此项默认")
	click("恢复此项默认")
	restarted, err = a.prefStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if tr, ok := restarted.AI.FindQuickPrompt("translate"); !ok || tr.Name != "" || tr.Prompt != "" {
		t.Fatalf("reset item should restore translate title & prompt: ok=%v tr=%+v", ok, tr)
	}
	close()
	a.prefs.AI = restarted.AI
	a.modelChanged()
	settle(tt)
	click("翻译")
	tt.Advance(2 * time.Second)
	assertPrompt(5, qaSelectionQuickActions[2].selection, content)

	// 9. Rename custom item keeps stable ID, then delete EVERY item (including all built-ins),
	// verify empty state + reload persistence + empty selection bar + context menu, then restore defaults.
	open()
	click("润色")
	click("列成三条")
	scrollSettingsTo(t, tt, "快捷指令名称")
	click("快捷指令名称")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("三点摘要")
	scrollSettingsTo(t, tt, "保存快捷提示词")
	click("保存快捷提示词")
	restarted, err = a.prefStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cu, ok := restarted.AI.FindQuickPrompt(customID); !ok || cu.Name != "三点摘要" {
		t.Fatalf("rename did not preserve stable ID: ok=%v cu=%+v", ok, cu)
	}

	// Remove all 4 remaining items one by one.
	for i := 0; i < 4; i++ {
		scrollSettingsTo(t, tt, "移除快捷指令")
		click("移除快捷指令")
	}
	if _, ok := tt.AccessNamed("恢复默认列表"); !ok {
		t.Fatal("expected empty-state 恢复默认列表 button after removing all shortcuts")
	}
	restarted, err = a.prefStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !restarted.AI.HasCustomQuickPrompts() || len(restarted.AI.EffectiveQuickPrompts()) != 0 {
		t.Fatalf("empty shortcut list did not persist across reload: %+v", restarted.AI.EffectiveQuickPrompts())
	}
	close()
	a.prefs.AI = restarted.AI
	a.modelChanged()
	settle(tt)
	if _, ok := tt.AccessNamed("润色"); ok {
		t.Fatal("selection bar should hide all quick action pills when list is empty")
	}
	tt.RightClickAt(ui.Point{X: box.X + caret.X + 4, Y: box.Y + caret.Y + caret.H/2})
	click("交给助手")
	if _, ok := tt.AccessNamed("润色选区"); ok {
		t.Fatal("empty list should not show built-in items in context menu")
	}
	if _, ok := tt.AccessNamed("向助手提问…"); !ok {
		t.Fatal("empty list should keep 向助手提问… in context menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Restore default 4 built-in shortcuts from empty state.
	open()
	scrollSettingsTo(t, tt, "恢复默认列表")
	click("恢复默认列表")
	restarted, err = a.prefStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	if restarted.AI.HasCustomQuickPrompts() || len(restarted.AI.EffectiveQuickPrompts()) != 4 {
		t.Fatalf("restore defaults failed: hasCustom=%v items=%+v", restarted.AI.HasCustomQuickPrompts(), restarted.AI.EffectiveQuickPrompts())
	}
}

func TestQuickPromptsSelectionBarSingleRowNarrow(t *testing.T) {
	a, tt := qaApp(t, &scripted{})
	a.qa.open = true
	a.qa.width = 300
	a.prefs.AI.SetQuickPrompts([]prefs.QuickPrompt{
		{ID: "polish"},
		{ID: "rewrite"},
		{ID: "translate"},
		{ID: "summarize"},
		{ID: "custom-short", Name: "提炼要点", Prompt: "提取{{target}}要点"},
		{ID: "custom-long", Name: "非常非常长的自定义快捷指令标题测试截断", Prompt: "处理{{target}}"},
	})
	a.doc.ed.SetSelection(0, 0)
	text := "这是一段用来检查 300 DIP 极窄助手栏单行快捷按钮的测试文本。"
	a.doc.ed.ReplaceText(nil, text)
	a.doc.ed.SetSelection(0, ui.UTF16Len(text))
	a.modelChanged()
	settle(tt)

	if _, bad := tt.AccessNamed("自定义快捷指令"); bad {
		t.Fatal("must not render second-row 自定义快捷指令 button")
	}
	r0, ok := tt.Find("润色")
	if !ok {
		t.Fatal("missing first quick action pill")
	}
	for _, name := range []string{"改写", "翻译", "总结", "提炼要点", "非常非常长的自定义快捷指令标题测试截断"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing pill %q", name)
		}
		if math.Abs(float64(r.Y-r0.Y)) > 1 {
			t.Fatalf("pill %q wrapped onto another row: y=%.1f vs first.y=%.1f", name, r.Y, r0.Y)
		}
		if math.Abs(float64(r.H-24)) > 1 {
			t.Fatalf("pill %q height=%.1f; want 24", name, r.H)
		}
	}
}

func TestQuickPromptsNativeSettingsSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render quick prompt settings")
	savePNG := func(t *testing.T, name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	for _, shot := range []struct {
		name          string
		width, height int
		dark          bool
		lang          string
		preSetup      func(a *App)
		setup         func(a *App, tt *ui.Tester)
		scrollTo      string
		checkControls []string
	}{
		{
			name:          "settings-quick-prompts-light.png",
			width:         1200,
			height:        760,
			checkControls: []string{"快捷指令名称", "快捷指令提示词", "保存快捷提示词"},
		},
		{
			name:   "settings-quick-prompts-dark.png",
			width:  1200,
			height: 760,
			dark:   true,
			preSetup: func(a *App) {
				a.prefs.AI.SetQuickPrompts([]prefs.QuickPrompt{
					{ID: "polish", Name: "精简润色", Prompt: "请把{{target}}润色得更干练。"},
					{ID: "translate"},
					{ID: "custom-brief", Name: "三点总结", Prompt: "把{{target}}归纳成三条要点。"},
				})
			},
			checkControls: []string{"快捷指令名称", "快捷指令提示词", "保存快捷提示词", "恢复默认列表"},
		},
		{
			name:   "settings-quick-prompts-narrow.png",
			width:  640,
			height: 600,
			preSetup: func(a *App) {
				a.prefs.AI.SetQuickPrompts([]prefs.QuickPrompt{
					{ID: "custom-long", Name: "这是一个超过十六个字的非常长的快捷指令名称测试省略号", Prompt: "处理{{target}}"},
					{ID: "polish"},
				})
			},
			scrollTo:      "快捷提示词",
			checkControls: []string{"新建快捷指令", "快捷指令名称", "快捷指令提示词"},
		},
		{
			name:   "settings-quick-prompts-new-narrow-dark.png",
			width:  640,
			height: 600,
			dark:   true,
			setup: func(a *App, tt *ui.Tester) {
				scrollSettingsTo(t, tt, "新建快捷指令")
				if err := tt.Click("新建快捷指令"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				scrollSettingsTo(t, tt, "快捷指令名称")
				if err := tt.Click("快捷指令名称"); err != nil {
					t.Fatal(err)
				}
				tt.Type("提炼核心结论")
				tt.Frame()
			},
			checkControls: []string{"快捷指令名称", "快捷指令提示词", "保存快捷提示词"},
		},
		{
			name:   "settings-quick-prompts-empty.png",
			width:  1200,
			height: 760,
			preSetup: func(a *App) {
				a.prefs.AI.SetQuickPrompts(nil)
			},
			checkControls: []string{"新建快捷指令", "恢复默认列表"},
		},
		{
			name:          "settings-quick-prompts-en-narrow.png",
			width:         640,
			height:        600,
			lang:          "en",
			checkControls: []string{"Shortcut Name", "Shortcut Prompt", "Save Quick Prompt"},
		},
	} {
		t.Run(shot.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
			if shot.lang != "" {
				a.prefs.Language = shot.lang
				a.applyLanguage()
			}
			if shot.preSetup != nil {
				shot.preSetup(a)
			}
			tt.Resize(float32(shot.width), float32(shot.height))
			tt.SetDark(shot.dark)
			a.openSettings(tabAI)
			settle(tt)
			if shot.setup != nil {
				shot.setup(a, tt)
				settle(tt)
			}
			scrollTarget := shot.scrollTo
			if scrollTarget == "" {
				scrollTarget = "快捷提示词"
				if shot.lang == "en" {
					scrollTarget = "Quick Prompts"
				}
				scrollSettingsTo(t, tt, scrollTarget)
				if len(shot.checkControls) > 0 {
					scrollSettingsTo(t, tt, shot.checkControls[len(shot.checkControls)-1])
				}
			} else {
				scrollSettingsTo(t, tt, scrollTarget)
			}
			settle(tt)
			for _, control := range shot.checkControls {
				if r, ok := tt.Find(control); !ok || r.X < 0 || r.X+r.W > float32(shot.width) {
					t.Fatalf("%q clipped horizontally at %dpx width: %v (%v)", control, shot.width, r, ok)
				}
			}
			savePNG(t, shot.name, tt)
		})
	}

	// Render 300 DIP narrow assistant selection bar snapshots (6 items single row & empty list).
	for _, shot := range []struct {
		name  string
		items []prefs.QuickPrompt
		empty bool
	}{
		{
			name: "qa-selection-bar-narrow-6items.png",
			items: []prefs.QuickPrompt{
				{ID: "polish", Name: "精简润色"},
				{ID: "translate"},
				{ID: "summarize"},
				{ID: "custom-1", Name: "提炼三条", Prompt: "提取{{target}}要点"},
				{ID: "custom-2", Name: "结构化整理方案要点", Prompt: "整理{{target}}"},
			},
		},
		{
			name:  "qa-selection-bar-narrow-empty.png",
			empty: true,
		},
	} {
		t.Run(shot.name, func(t *testing.T) {
			a, tt := qaApp(t, &scripted{})
			tt.Resize(1080, 680)
			a.qa.open = true
			a.qa.width = 300
			if shot.empty {
				a.prefs.AI.SetQuickPrompts(nil)
			} else {
				a.prefs.AI.SetQuickPrompts(shot.items)
			}
			a.doc.ed.SetSelection(0, 0)
			text := "这是一段用来检查 300 DIP 极窄助手栏单行快捷按钮的测试文本。"
			a.doc.ed.ReplaceText(nil, text)
			a.doc.ed.SetSelection(0, ui.UTF16Len(text))
			a.modelChanged()
			settle(tt)
			savePNG(t, shot.name, tt)
		})
	}
}

func TestQuickPromptsReorderButtonsChipsKeyboardAndSync(t *testing.T) {
	a, tt := qaApp(t, &scripted{})
	tt.Resize(1280, 800)

	// 1. Verify drop target index calculation (before/after across directions).
	base := []prefs.QuickPrompt{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
	for _, tc := range []struct {
		drag, target string
		after        bool
		want         int
		moved        bool
	}{
		{"a", "c", true, 2, true},
		{"a", "c", false, 1, true},
		{"d", "b", false, 1, true},
		{"d", "b", true, 2, true},
		{"b", "a", true, -1, false},
		{"b", "c", false, -1, false},
		{"b", "b", true, -1, false},
	} {
		got, moved := quickPromptDropTargetIndex(base, tc.drag, tc.target, tc.after)
		if got != tc.want || moved != tc.moved {
			t.Fatalf("drop(%s->%s after=%v) = (%d,%v); want (%d,%v)", tc.drag, tc.target, tc.after, got, moved, tc.want, tc.moved)
		}
	}

	// 2. Reorder via toolbar move buttons and order-chip keyboard navigation.
	a.openSettings(tabAI)
	scrollSettingsTo(t, tt, "快捷提示词")
	tt.Frame()

	// First item ("润色") has move-left disabled and move-right enabled.
	if n, ok := tt.AccessNamed("前移快捷指令"); !ok || !n.Disabled {
		t.Fatalf("first item should disable move-left: ok=%v disabled=%v", ok, n.Disabled)
	}
	if n, ok := tt.AccessNamed("后移快捷指令"); !ok || n.Disabled {
		t.Fatalf("first item should enable move-right: ok=%v disabled=%v", ok, n.Disabled)
	}

	// Move "润色" right once -> [rewrite, polish, translate, summarize].
	if err := tt.Click("后移快捷指令"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	checkOrder := func(want ...string) {
		t.Helper()
		list := a.prefs.AI.EffectiveQuickPrompts()
		got := make([]string, len(list))
		for i, it := range list {
			got[i] = it.ID
		}
		if !slices.Equal(got, want) {
			t.Fatalf("quick prompts order = %v; want %v", got, want)
		}
		shortcuts := a.qaEditorShortcuts()
		gotMenu := make([]string, len(shortcuts))
		for i, sc := range shortcuts {
			gotMenu[i] = sc.ID
		}
		if !slices.Equal(gotMenu, want) {
			t.Fatalf("editor context menu order = %v; want %v", gotMenu, want)
		}
	}
	checkOrder("rewrite", "polish", "translate", "summarize")

	// Click order chip "总结（第 4 位）" to select it, then press Left twice to move it to index 1.
	if err := tt.Click("总结（第 4 位）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("总结（第 4 位）"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	checkOrder("rewrite", "polish", "summarize", "translate")
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	checkOrder("rewrite", "summarize", "polish", "translate")

	// Close settings and verify selection bar button X-coordinates reflect the new order.
	a.settingsOpen = false
	a.qa.open = true
	a.qa.width = 420
	text := "检查重排后的选区快捷按钮顺序。"
	a.doc.ed.SetSelection(0, 0)
	a.doc.ed.ReplaceText(nil, text)
	a.doc.ed.SetSelection(0, ui.UTF16Len(text))
	a.modelChanged()
	settle(tt)

	rRewrite, ok1 := tt.Find("改写")
	rSummarize, ok2 := tt.Find("总结")
	rPolish, ok3 := tt.Find("润色")
	rTranslate, ok4 := tt.Find("翻译")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("selection bar buttons missing: rewrite=%v summarize=%v polish=%v translate=%v", ok1, ok2, ok3, ok4)
	}
	if !(rRewrite.X < rSummarize.X && rSummarize.X < rPolish.X && rPolish.X < rTranslate.X) {
		t.Fatalf("selection bar button order mismatch: rewrite=%.1f summarize=%.1f polish=%.1f translate=%.1f",
			rRewrite.X, rSummarize.X, rPolish.X, rTranslate.X)
	}
}
