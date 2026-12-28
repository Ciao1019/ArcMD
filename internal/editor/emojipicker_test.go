package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCalloutEmojiPickerSnapshot(t *testing.T) {
	e, tt := newTester("> [!TIP]\n> 检查高亮块的图标和颜色")
	var recent []string
	changeOptions(e, func(o *Options) {
		o.RecentEmoji = func() []string { return recent }
		o.SaveRecentEmoji = func(v []string) { recent = v }
	})
	open := func() {
		t.Helper()
		e.OpenColorPicker(e.Doc.Blocks[0].ID)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		if _, ok := tt.Find("搜索表情"); !ok {
			t.Fatal("picker missing")
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	snapshot := func(name string) {
		if dir := os.Getenv("ARCMD_EMOJI_SNAPSHOT"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	open()
	snapshot("open")
	if err := tt.Hover("随机表情"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	snapshot("shuffle-hover")
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.Frame()
	target, ok := tt.Find("图标：🎯")
	if !ok {
		t.Fatal("starter icon missing")
	}
	tileColor := func() uint32 {
		r, _, _, _ := tt.Image().At(int(target.X+5), int(target.Y+9)).RGBA()
		return r
	}
	start := tileColor()
	click("图标：🎯")
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.Frame()
	if tileColor() >= start {
		t.Fatal("selected tile did not darken")
	}
	snapshot("selected")
	if !tt.HasExactText("默认图标") {
		t.Fatal("missing default icon action")
	}
	if err := tt.Hover("恢复默认图标"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	if !tt.HasExactText("恢复当前颜色的默认图标") {
		t.Fatal("missing reset tooltip")
	}
	snapshot("reset-tip")
	click("图标：💡")
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.Frame()
	if tileColor() != start {
		t.Fatal("previous tile remained selected")
	}
	click("恢复默认图标")
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.Frame()
	if err := tt.Hover("图标：🚀"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	if !tt.HasExactText("火箭") {
		t.Fatal("missing emoji tooltip")
	}
	if err := tt.Hover("图标：💡"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	if tt.HasExactText("灯泡") {
		t.Fatal("tooltip followed the pointer immediately")
	}
	tt.Advance(550 * time.Millisecond)
	if !tt.HasExactText("灯泡") {
		t.Fatal("second tooltip never appeared")
	}
	if err := tt.Hover("物品"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	snapshot("tab-tip")
	tt.MoveTo(ui.Point{X: 40, Y: 40})
	tt.Frame()
	if _, ok := tt.Find("恢复默认图标"); ok {
		t.Fatal("reset offered for default icon")
	}
	tt.Type("火箭")
	tt.Frame()
	snapshot("search")
	// The app updates the document theme separately from the window.
	tt.SetDark(true)
	changeOptions(e, func(o *Options) { o.Theme = ui.DarkTheme() })
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find("图标：🚀"); !ok || e.colorPicker.query.Peek() != "火箭" {
		t.Fatal("theme switch lost the search")
	}
	snapshot("dark-search")
	tt.SetDark(false)
	changeOptions(e, func(o *Options) { o.Theme = ui.LightTheme() })
	tt.Advance(300 * time.Millisecond)
	tt.Key(0, ui.KeyEnter)
	if e.Doc.Blocks[0].Emoji != "🚀" || e.colorOpen || !strings.Contains(ExportMarkdown(e.Doc), `data-emoji="🚀"`) || e.Doc.Blocks[0].Color != "green" || len(recent) != 1 {
		t.Fatalf("pick: %s %v", ExportMarkdown(e.Doc), recent)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if e.Doc.Blocks[0].Emoji != "" {
		t.Fatal("undo")
	}
	open()
	if !tt.HasText("最近使用") {
		t.Fatal("missing recent")
	}
	tt.Type("no-match-12345")
	tt.Frame()
	if !tt.HasText("未能找到相关表情") {
		t.Fatal("empty results")
	}
	click("自然")
	tt.Advance(50 * time.Millisecond)
	snapshot("category")
	cell, ok := tt.Find("图标：🐵")
	if !ok {
		t.Fatal("missing first nature row")
	}
	// A distant tab should land its first row at the same height even
	// when intervening sections have not been measured yet.
	sections, starts := emojiSections(recent, 10)
	for _, i := range []int{8, 4, 2} {
		click(emojiTabs[i].label)
		tt.Advance(100 * time.Millisecond)
		first := sections[starts[i]+1].cells[0].Glyph
		box, found := tt.Find("图标：" + first)
		if !found || box.Y != cell.Y || box.H != emojiRowH {
			t.Fatalf("section %d first cell %s at %v, expected y=%v", i, first, box, cell.Y)
		}
	}
	tt.Scroll(ui.Point{X: cell.X + 12, Y: cell.Y + 12}, 0, 114)
	tt.Frame()
	snapshot("sticky")
	if e.colorPicker.scroll.Y() <= cell.H {
		t.Fatal("grid did not scroll")
	}
	if !tt.HasText("自然") {
		t.Fatal("category jump")
	}
	click("最近使用")
	tt.Advance(50 * time.Millisecond)
	click("图标：🚀")
	if !e.colorOpen || e.Doc.Blocks[0].Emoji != "" {
		t.Fatal("recent pick committed early")
	}
	tt.Key(0, ui.KeyEnter)
	if len(recent) != 1 || e.Doc.Blocks[0].Emoji != "🚀" {
		t.Fatal("recent pick")
	}
	open()
	snapshot("reset")
	click("恢复默认图标")
	if !e.colorOpen || e.Doc.Blocks[0].Emoji != "🚀" || e.colorPicker.glyph.Peek() != "" {
		t.Fatal("reset committed early")
	}
	tt.Key(0, ui.KeyEnter)
	if e.Doc.Blocks[0].Emoji != "" || len(recent) != 1 {
		t.Fatal("reset")
	}
	open()
	tt.Type("rocket")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if e.Doc.Blocks[0].Emoji != "🚀" {
		t.Fatal("keyboard navigation")
	}
	open()
	before := ExportMarkdown(e.Doc)
	rev := e.Revision()
	click("随机表情")
	first := e.colorPicker.glyph.Peek()
	if first == "" || first == "🚀" {
		t.Fatal("random")
	}
	click("随机表情")
	if e.colorPicker.glyph.Peek() == first {
		t.Fatal("random repeated")
	}
	click("高亮块颜色：" + CalloutName("yellow"))
	snapshot("random-preview")
	if !e.colorOpen || ExportMarkdown(e.Doc) != before || e.Revision() != rev || len(recent) != 1 {
		t.Fatal("preview escaped into the saved document")
	}
	tt.Key(0, ui.KeyEscape)
	if e.colorOpen || ExportMarkdown(e.Doc) != before || e.Revision() != rev || len(recent) != 1 {
		t.Fatal("escape changed document or recents")
	}
	open()
	tt.Type("火箭")
	tt.Frame()
	click("图标：👨‍🚀")
	if e.colorPicker.query.Peek() != "火箭" {
		t.Fatal("selection lost search")
	}
	tt.Key(0, ui.KeyEnter)
	if e.Doc.Blocks[0].Emoji != "👨‍🚀" {
		t.Fatal("Enter replaced the preview with the first search result")
	}
}

func TestCalloutPreviewCommitsOnlyFinalChoiceOnOutsidePress(t *testing.T) {
	e, tt := newTester("> [!TIP]\n> Try a few icons.\n\nAfter")
	var recent []string
	writes := 0
	changeOptions(e, func(o *Options) {
		o.RecentEmoji = func() []string { return recent }
		o.SaveRecentEmoji = func(items []string) { writes++; recent = items }
	})
	before, rev := ExportMarkdown(e.Doc), e.Revision()
	e.OpenColorPicker(e.Doc.Blocks[0].ID)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	for _, label := range []string{"图标：💡", "高亮块颜色：" + CalloutName("yellow"), "图标：🎉", "恢复默认图标", "图标：🎯"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !e.colorOpen || e.Revision() != rev || e.CanUndo() || writes != 0 || ExportMarkdown(e.Doc) != before {
			t.Fatalf("%s committed early", label)
		}
	}
	tt.ClickAt(ui.Point{X: 650, Y: 160})
	tt.Frame()
	b := e.Doc.Blocks[0]
	if e.colorOpen || b.Color != "yellow" || b.Emoji != "🎯" || writes != 1 || len(recent) != 1 || recent[0] != "🎯" {
		t.Fatalf("outside press: open=%t %s writes=%d recent=%v", e.colorOpen, ExportMarkdown(e.Doc), writes, recent)
	}
	e.Undo()
	if e.CanUndo() || ExportMarkdown(e.Doc) != before {
		t.Fatal("one undo should restore both icon and color")
	}
	e.Redo()
	if b := e.Doc.Blocks[0]; b.Color != "yellow" || b.Emoji != "🎯" {
		t.Fatal("redo failed")
	}
}

func TestCalloutEmojiHeaderStaysClearOnRemount(t *testing.T) {
	state := newEmojiPickerState("green", "")
	shown := ui.NewSignal(true)
	picked := ""
	tt := ui.NewTester(func() {
		ui.Show(shown.Get, func() {
			t := ui.Current().Theme()
			pal := glassMenuColors(t, pageOf(Page{}, t))
			state.view(pal, nil, 10, func(g string) { picked = g }, func(bool) {})
		})
	}, 352, 300)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	cell, ok := tt.Find("图标：🎯")
	if !ok {
		t.Fatal("missing first row")
	}
	tt.Scroll(ui.Point{X: cell.X + 12, Y: cell.Y + 12}, 0, 114)
	tt.Advance(300 * time.Millisecond)
	// Sample only the empty part of the pinned title, away from the
	// text and scrollbar. A single unclipped frame is visible as a flash.
	x, y := int(cell.X), int(cell.Y)-emojiHeaderH
	before := tt.Image()
	for i := range 10 {
		if i == 2 {
			shown.Set(false)
			tt.Frame()
			shown.Set(true)
		}
		if i < 6 {
			tt.MoveTo(ui.Point{X: cell.X + 10, Y: float32(y + 12 - i%2*30)})
		} else {
			tt.Scroll(ui.Point{X: cell.X + 12, Y: cell.Y + 12}, 0, 43)
		}
		img := tt.Image()
		for dy := 1; dy < emojiHeaderH-1; dy++ {
			for dx := 0; dx < 180; dx++ {
				if img.At(x+dx, y+dy) != before.At(x+dx, y+dy) {
					t.Fatalf("header changed in frame %d at %d,%d", i, x+dx, y+dy)
				}
			}
		}
	}
	tt.ClickAt(ui.Point{X: cell.X + 12, Y: float32(y + 12)})
	if picked != "" {
		t.Fatalf("picked %s through the heading", picked)
	}
}

func TestCalloutEmojiPickerBlocksEditorPointer(t *testing.T) {
	e, tt := newTester("> [!WARNING]\n> First\n\n> [!TIP]\n> Second\n\n" + strings.Repeat("Paragraph\n\n", 30))
	e.OpenColorPicker(e.Doc.Blocks[0].ID)
	tt.Advance(300 * time.Millisecond)
	field, ok := tt.Find("搜索表情")
	if !ok {
		t.Fatal("missing search field")
	}
	// Probe non-interactive areas relative to the search field. The editor
	// underneath would otherwise reveal the block handle or move its caret.
	at := func(dx, dy float32) ui.Point { return ui.Point{X: field.X + dx, Y: field.Y + dy} }
	outside := at(-60, 10)
	tt.MoveTo(outside)
	if !e.pointerInside || e.hoverID == "" {
		t.Fatal("missing editor hover outside picker")
	}
	gap := at(180, -20)
	for _, p := range []ui.Point{at(55, -60), gap, at(30, 48), at(88, 263)} {
		tt.MoveTo(p)
		if e.pointerInside || e.hoverID != "" {
			t.Errorf("picker at %v exposed editor hover %q", p, e.hoverID)
		}
	}
	caret := e.Caret
	tt.ClickAt(gap)
	if !e.colorOpen || e.Caret != caret {
		t.Fatal("press in picker gap reached the document")
	}
	tt.Type("火箭")
	tt.Frame()
	if e.colorPicker.query.Peek() != "火箭" {
		t.Fatal("press in picker gap lost search focus")
	}
	tt.MoveTo(outside)
	if !e.pointerInside || e.hoverID == "" {
		t.Fatal("picker blocked hover outside panel")
	}
}
