package textlayout

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPrettyTailUnits(t *testing.T) {
	for _, tc := range []struct {
		line   string
		orphan bool
	}{
		{"字。", true}, {" 结果。", false}, {"𠀀字", false}, {"甲\ufffc", false},
		{"\ufffc。", true}, {"\ufffc\ufffc", false}, {"a字", false}, {"e\u0301", true},
		{"—", true}, {" ...  ", true}, {"\t\u3000", false},
		{"it's", true}, {"non\u00a0breaking", true}, {"two words", false}, {"  ", false},
	} {
		if got := orphanTail([]rune(tc.line)); got != tc.orphan {
			t.Errorf("orphanTail(%q) = %v, want %v", tc.line, got, tc.orphan)
		}
	}
}

func TestPrettyEarlierBreak(t *testing.T) {
	for _, tc := range []struct {
		line string
		want bool
	}{
		{"", false}, {" \t ", false}, {"由已知条件可得 ", false},
		{"  中文  \t", false}, {"甲\u00a0乙 ", false}, {"中文 foo ", true},
		{"  中文  bar  ", true}, {"甲\u3000乙", true}, {"\ufffc \ufffc ", true},
	} {
		if got := hasEarlierBreak([]rune(tc.line)); got != tc.want {
			t.Errorf("hasEarlierBreak(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestPrettyTailShaping(t *testing.T) {
	font := style.FontSize(16)
	shape := ui.TextShape{Width: 140, Pretty: true}
	for _, text := range []string{"The last word should move with its neighbor.", "第一段 words\n第二段", "一\u2028二"} {
		spans := []ui.Span{{Text: text}}
		if checkPrettyTail(spans) {
			t.Fatalf("unexpected shortcut for %q", text)
		}
	}
	// Fixed widths keep wrapping independent of installed fonts.
	obj := ui.Span{Text: "\ufffc", ObjectWidth: 60, ObjectHeight: 14}
	spans := []ui.Span{obj, obj, obj, obj}
	l := ShapeRichTextWith(spans, font, shape)
	if len(l.Lines()) != 2 || len(l.Objects()) != 4 || native(l).Params.Pretty {
		t.Fatalf("expected two complete lines without a second search: %v", l.Lines())
	}
	// Trailing spaces on either line cannot improve the break.
	wide := ui.Span{Text: "\ufffc", ObjectWidth: 110, ObjectHeight: 14}
	for _, tail := range []string{"", "  "} {
		l = ShapeRichTextWith([]ui.Span{wide, {Text: " "}, obj, {Text: tail}}, font, shape)
		if len(l.Lines()) != 2 || native(l).Params.Pretty {
			t.Fatalf("unexpected retry for trailing spaces %q: %v", tail, l.Lines())
		}
	}
	// An earlier break still warrants Pretty.
	spans = []ui.Span{obj, {Text: " "}, obj, {Text: " "}, obj}
	l = ShapeRichTextWith(spans, font, shape)
	want := ui.ShapeRichTextWith(spans, font, shape)
	if !native(l).Params.Pretty || len(l.Lines()) != len(want.Lines) {
		t.Fatalf("orphan lost native wrapping: %v", l.Lines())
	}
	for i, line := range l.Lines() {
		if line.Start != want.Lines[i].Start || line.End != want.Lines[i].End {
			t.Fatalf("line %d: %+v", i, line)
		}
	}
	shape.Pretty = false
	plain := ShapeRichTextWith(spans, font, shape)
	if native(plain).Params.Pretty || len(plain.Objects()) != 3 {
		t.Fatal("disabled Pretty changed")
	}
	shape.Balance = true
	balanced := ShapeRichTextWith(spans, font, shape)
	if !native(balanced).Params.Balance {
		t.Fatal("lost heading balance")
	}
}

func TestPrettyTailMixedUTF16(t *testing.T) {
	spans := []ui.Span{{Text: "😀 中文"}, {Text: "\ufffc", ObjectWidth: 24, ObjectHeight: 14}, {Text: "结果和说明文字"}}
	font := style.FontSize(16)
	plain := ShapeRichText(spans, font, 0)
	width, _ := plain.Size()
	pretty := ShapeRichTextWith(spans, font, ui.TextShape{Width: width * .65, Pretty: true})
	regular := ShapeRichText(spans, font, width*.65)
	if len(pretty.Lines()) < 2 || !slices.Equal(pretty.Lines(), regular.Lines()) || !slices.Equal(pretty.Objects(), regular.Objects()) || len(pretty.Objects()) != 1 || pretty.Objects()[0].Index != 5 {
		t.Fatalf("geometry changed: lines=%v objects=%v", pretty.Lines(), pretty.Objects())
	}
}

// Vary the prefix to avoid layout cache hits.
func BenchmarkPrettyMixedParagraph(b *testing.B) {
	for _, nativePretty := range []bool{true, false} {
		b.Run(fmt.Sprintf("native=%t", nativePretty), func(b *testing.B) {
			font := style.FontSize(16)
			spans := []ui.Span{{}, {Text: "\ufffc", ObjectWidth: 42, ObjectHeight: 16}, {Text: "，于是可以得到下面的结论，等号成立当且仅当两个条件同时满足。"}}
			shape := ui.TextShape{Width: 320, Pretty: true}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				i++
				spans[0].Text = fmt.Sprintf("第%d题 由已知条件可得 ", i)
				if nativePretty {
					ui.ShapeRichTextWith(spans, font, shape)
				} else {
					ShapeRichTextWith(spans, font, shape)
				}
			}
		})
	}
}

// A layout kept at another width must be what shaping at that width gives.
func TestKeptLinesMatchShapingAnew(t *testing.T) {
	font := style.FontSize(16)
	obj := ui.Span{Text: "\ufffc", ObjectWidth: 24, ObjectHeight: 14}
	for name, spans := range map[string][]ui.Span{
		"mixed":  {{Text: "第一段中文和 English words 混排，"}, obj, {Text: "用来检查末行是否只剩一个字。"}},
		"latin":  {{Text: "The last word of a paragraph should move with its neighbor."}},
		"breaks": {{Text: "Short line\nA longer second line that wraps at most widths\n\nLast words"}},
		"spaced": {{Text: "段落"}, {Text: "里", Style: style.LetterSpacing(2)}, {Text: "English 与中文，一共两行左右。"}},
	} {
		for _, shape := range []ui.TextShape{{}, {Pretty: true}, {Balance: true}, {Pretty: true, Justify: true}, {Pretty: true, Indent: 32}} {
			kept := 0
			var last *TextLayout
			for width := float32(600); width > 60; width -= 7 {
				shape.Width = width
				l := ShapeRichTextWith(spans, font, shape)
				if last == nil || !last.KeepsLines(width) {
					last = l
				} else if kept++; !slices.Equal(last.Lines(), l.Lines()) {
					t.Fatalf("%s %+v: kept %v, want %v", name, shape, last.Lines(), l.Lines())
				}
			}
			if kept == 0 {
				t.Errorf("%s %+v: kept no lines", name, shape)
			}
		}
	}
}
