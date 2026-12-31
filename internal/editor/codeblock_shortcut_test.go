package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var codeBlockKey = Combo{Mods: ui.Cmd | ui.Shift, Key: ui.KeyK}

func TestCodeBlockShortcut(t *testing.T) {
	textRange := func(from, to int) func(*Editor, *ui.Tester) {
		return func(e *Editor, _ *ui.Tester) { e.SetSelection(from, to) }
	}
	// caretIn puts the caret, or a selection of the whole text, in the leaf at
	// index, so cells and callouts need no offsets worked out by hand.
	caretIn := func(index int, whole bool) func(*Editor, *ui.Tester) {
		return func(e *Editor, _ *ui.Tester) {
			l := e.Engine.LeafAtIndex(index)
			start := l.End
			if whole {
				start = l.Start
			}
			e.SetSelection(start, l.End)
		}
	}
	for _, c := range []struct {
		name, markdown string
		place          func(*Editor, *ui.Tester)
		want           string
	}{
		{"empty paragraph", "", textRange(0, 0), "```\nx\n```\n"},
		{"caret in text", "one\n\ntwo", textRange(1, 1), "one\n\n```\nx\n```\n\ntwo\n"},
		{"part of a paragraph", "one two\n\nthree", textRange(4, 7), "```\none two\n```\n\nthree\n"},
		{"several blocks", "# one\n\n- two\n\nthree\n\nfour", textRange(1, 9), "```\none\ntwo\nthree\n```\n\nfour\n"},
		{"selected blocks", "one\n\ntwo\n\nthree", func(e *Editor, tt *ui.Tester) {
			e.SetSelection(0, 0)
			tt.Frame()
			tt.Key(0, ui.KeyEscape)
			tt.Key(ui.Shift, ui.KeyDown)
		}, "```\none\ntwo\n```\n\nthree\n"},
		{"caret in a code block", "```go\nold\n```\n\ntwo", caretIn(0, false), "```go\nold\n```\n\n```\nx\n```\n\ntwo\n"},
		{"selection in a code block", "```go\nold\n```\n\ntwo", caretIn(0, true), ""},
		{"caret in a table cell", "| A | B |\n| --- | --- |\n| 1 | 2 |\n\ntwo", caretIn(1, false), "| A | B |\n| --- | --- |\n| 1 | 2 |\n\n```\nx\n```\n\ntwo\n"},
		{"selection in a table cell", "| A | B |\n| --- | --- |\n| 1 | 2 |", caretIn(1, true), ""},
		{"caret in a callout", "> [!NOTE]\n> note\n\ntwo", caretIn(0, false), "> [!NOTE]\n> note\n\n```\nx\n```\n\ntwo\n"},
		{"selection in a callout", "> [!NOTE]\n> note", caretIn(0, true), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, tt := newTester(c.markdown)
			focus(e, tt)
			c.place(e, tt)
			tt.Frame()
			before := ExportMarkdown(e.Doc)
			tt.Key(codeBlockKey.Mods, codeBlockKey.Key)
			tt.Frame()
			if c.want == "" {
				if got := ExportMarkdown(e.Doc); got != before || e.CanUndo() {
					t.Fatalf("got %q, undo %v; want no change", got, e.CanUndo())
				}
				return
			}
			// The caret waits in the block that was inserted.
			if want := c.want; strings.Contains(want, "\nx\n") {
				tt.Type("x")
				if got := ExportMarkdown(e.Doc); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
				tt.Key(ui.Cmd, ui.KeyZ)
			} else if got := ExportMarkdown(e.Doc); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			tt.Key(ui.Cmd, ui.KeyZ)
			if got := ExportMarkdown(e.Doc); got != before || e.CanUndo() {
				t.Fatalf("one undo left %q, more to undo %v; want %q", got, e.CanUndo(), before)
			}
		})
	}
}

func TestCodeBlockShortcutReadOnly(t *testing.T) {
	for _, blocks := range []bool{false, true} {
		e, tt := newTester("one\n\ntwo")
		focus(e, tt)
		e.SetReadOnly(true)
		e.SetSelection(0, e.Len())
		if blocks {
			e.SelectAllBlocks()
		}
		tt.Frame()
		tt.Key(codeBlockKey.Mods, codeBlockKey.Key)
		tt.Frame()
		if got := ExportMarkdown(e.Doc); got != "one\n\ntwo\n" || e.refusedAt.IsZero() {
			t.Fatalf("blocks selected %v: got %q, notice shown %v", blocks, got, !e.refusedAt.IsZero())
		}
	}
}

// A key without ⌘, ⌃ or ⌥ ends a selection of blocks, unless it is a command.
func TestCodeBlockShortcutFunctionKeyConvertsSelectedBlocks(t *testing.T) {
	e, tt := newTester("one\n\ntwo")
	changeOptions(e, func(o *Options) { o.Bindings = map[string]Combo{"code-block": {Key: ui.KeyF6}} })
	focus(e, tt)
	e.SelectAllBlocks()
	tt.Frame()
	tt.Key(0, ui.KeyF6)
	tt.Frame()
	if got := ExportMarkdown(e.Doc); got != "```\none\ntwo\n```\n" || len(e.BlockSelection()) != 1 {
		t.Fatalf("got %q with %d blocks selected", got, len(e.BlockSelection()))
	}
}

// The "/" menu shows the key of its code block item, and the key pressed there
// picks the item rather than leave the "/" behind.
func TestCodeBlockShortcutInSlashMenu(t *testing.T) {
	bindings := map[string]Combo{}
	e := New("")
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{Width: c.Size().Get().Width, Theme: c.Theme(), Bindings: bindings})
	}, 900, 650)
	tt.Frame()
	focus(e, tt)
	tt.Type("/")
	tt.Advance(150 * time.Millisecond)
	if err := tt.Hover("代码块"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if want := "代码块 (" + codeBlockKey.Label() + ")\nMarkdown：``` 空格"; !tt.HasText(want) {
		t.Fatalf("no tooltip %q: %q", want, tt.Texts())
	}
	tt.Type("dmk")
	tt.Frame()
	if !tt.HasExactText(codeBlockKey.Label()) {
		t.Fatalf("the row does not show %s: %q", codeBlockKey.Label(), tt.Texts())
	}
	tt.Key(codeBlockKey.Mods, codeBlockKey.Key)
	tt.Frame()
	if b := e.Doc.Blocks[0]; len(e.Doc.Blocks) != 1 || b.Kind != "code" || b.Text() != "" || e.slashOpen {
		t.Fatalf("got %q with the menu open %v", ExportMarkdown(e.Doc), e.slashOpen)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if b := e.Doc.Blocks[0]; b.Kind != "paragraph" || b.Text() != "/dmk" {
		t.Fatalf("undo gave %s %q", b.Kind, b.Text())
	}

	// A new key takes the old one's place, and without one the row shows the
	// Markdown as the others do.
	custom := Combo{Mods: ui.Cmd | ui.Alt, Key: ui.KeyC}
	for _, c := range []struct {
		key  Combo
		want string
	}{{custom, custom.Label()}, {Combo{}, "```"}} {
		changeOptions(e, func(o *Options) { o.Bindings = map[string]Combo{"code-block": c.key} })
		tt.Key(0, ui.KeyBackspace)
		tt.Type("k")
		tt.Frame()
		if !tt.HasExactText(c.want) || tt.HasText(codeBlockKey.Label()) {
			t.Fatalf("the row does not show %q: %q", c.want, tt.Texts())
		}
	}
}
