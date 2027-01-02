package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

// BenchmarkWork does what people do most, with documents so long that work
// which grows with the document shows. `go run ./tools/perf compare` runs it
// in two versions of ArcMD and compares how much work they did, by allocations
// and by what ui.Stats counts: those hardly change from run to run, as times
// do. A slowdown that none of these shows deserves one of its own.
func BenchmarkWork(b *testing.B) {
	document, paragraph := longWorkDocument(), longWorkParagraph()
	b.Run("open a long document", func(b *testing.B) { benchmarkOpening(b, document) })
	b.Run("open a long paragraph", func(b *testing.B) { benchmarkOpening(b, paragraph) })
	b.Run("type 30 letters in a long document", func(b *testing.B) { benchmarkTyping(b, document, 30) })
	b.Run("type 30 letters in a long paragraph", func(b *testing.B) { benchmarkTyping(b, paragraph, 30) })
	b.Run("scroll a long document", func(b *testing.B) {
		a, tt := openWorkDocument(b, document)
		page := ui.Point{X: 700, Y: 400}
		tt.Scroll(page, 0, 400)
		from := a.doc.ed.Scroll.Y()
		measureWork(b, tt, nil, func(i int) {
			notch := float32(40)
			if i%2 == 1 {
				notch = -notch
			}
			for range 60 {
				tt.Scroll(page, 0, notch)
			}
			if i == 0 && a.doc.ed.Scroll.Y() < from+2000 {
				b.Fatalf("scrolled from %v to %v", from, a.doc.ed.Scroll.Y())
			}
		})
	})
	b.Run("rest 5 seconds on a long document", func(b *testing.B) {
		_, tt := openWorkDocument(b, document)
		tt.Advance(10 * time.Second)
		measureWork(b, tt, nil, func(int) { tt.Advance(5 * time.Second) })
	})
	b.Run("unfold the sidebar beside a long document", func(b *testing.B) {
		a, tt := openWorkDocument(b, document)
		benchmarkUnfolding(b, a, tt)
	})
	b.Run("unfold the sidebar beside Space Home", func(b *testing.B) {
		a, tt := newTestApp(b)
		for i := range 6 {
			if err := vault.Write(root(a), fmt.Sprintf("Note %d.md", i), "# Note\n\nText.\n"); err != nil {
				b.Fatal(err)
			}
		}
		a.refreshTree()
		a.doc = nil
		a.modelChanged()
		tt.Resize(1360, 860)
		restWork(tt)
		benchmarkUnfolding(b, a, tt)
	})
}

// measureWork reports what do makes the window do each time. What prepare does
// before it is left out.
func measureWork(b *testing.B, tt *ui.Tester, prepare, do func(i int)) {
	var frames, made, arranged, shaped, painted int
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		b.StopTimer()
		if prepare != nil {
			prepare(i)
		}
		before := tt.Stats()
		b.StartTimer()
		do(i)
		b.StopTimer()
		after := tt.Stats()
		frames += after.Frames - before.Frames
		made += after.Made - before.Made
		arranged += after.Arranged - before.Arranged
		shaped += after.Shaped - before.Shaped
		painted += after.Painted - before.Painted
		b.StartTimer()
	}
	b.StopTimer()
	each := func(count int, unit string) { b.ReportMetric(float64(count)/float64(b.N), unit+"/op") }
	each(frames, "frames")
	each(made, "made")
	each(arranged, "arranged")
	each(shaped, "shaped")
	each(painted, "painted")
}

func benchmarkOpening(b *testing.B, text string) {
	a, tt := newWorkApp(b, text)
	rest := func(int) { restWork(tt) }
	measureWork(b, tt, rest, func(i int) {
		rel := []string{"One.md", "Two.md"}[i%2]
		a.open(rel)
		tt.Frame()
		if a.doc == nil || a.doc.rel != rel || a.doc.loadErr != nil {
			b.Fatalf("%s did not open", rel)
		}
	})
}

func benchmarkTyping(b *testing.B, text string, letters int) {
	a, tt := openWorkDocument(b, text)
	focusDocument(a, tt)
	first := a.doc.ed.Doc.Leaves()[1]
	a.doc.ed.SetSelection(first.End, first.End)
	tt.Frame()
	tt.Type("x")
	before := len(a.doc.ed.Text())
	measureWork(b, tt, nil, func(int) {
		for range letters {
			tt.Type("x")
		}
	})
	if typed := len(a.doc.ed.Text()) - before; typed != letters*b.N {
		b.Fatalf("typed %d letters, want %d", typed, letters*b.N)
	}
}

// benchmarkUnfolding rests before each time, as people do: the layout that
// follows a pause is a part of the cost.
func benchmarkUnfolding(b *testing.B, a *App, tt *ui.Tester) {
	fold := func(int) {
		a.toggleSidebar()
		tt.Advance(2 * time.Second)
		if !a.folded() {
			b.Fatal("the sidebar did not fold")
		}
	}
	measureWork(b, tt, fold, func(int) {
		a.toggleSidebar()
		for range 20 {
			tt.Frame()
		}
	})
	if a.folded() {
		b.Fatal("the sidebar did not unfold")
	}
}

// newWorkApp has the document twice, so that each can be opened after the other.
func newWorkApp(b *testing.B, text string) (*App, *ui.Tester) {
	a, tt := newTestApp(b)
	for _, rel := range []string{"One.md", "Two.md"} {
		if err := vault.Write(root(a), rel, text); err != nil {
			b.Fatal(err)
		}
	}
	a.refreshTree()
	return a, tt
}

func openWorkDocument(b *testing.B, text string) (*App, *ui.Tester) {
	a, tt := newWorkApp(b, text)
	a.open("One.md")
	restWork(tt)
	if a.doc == nil || a.doc.rel != "One.md" || a.doc.loadErr != nil {
		b.Fatal("the document did not open")
	}
	return a, tt
}

// restWork lets the window finish what it put off.
func restWork(tt *ui.Tester) {
	for range 30 {
		tt.Frame()
	}
	tt.Advance(2 * time.Second)
}

func longWorkDocument() string {
	var text strings.Builder
	text.WriteString("# 长文档\n\n")
	for i := range 2000 {
		if i%20 == 0 {
			fmt.Fprintf(&text, "## 第 %d 节\n\n", i/20+1)
		}
		fmt.Fprintf(&text, "这是第 %d 段，中文和 English words 混排，还有 **粗体** 与 `code`，用来模拟一篇真实的长文档。\n\n", i+1)
	}
	return text.String()
}

// longWorkParagraph is what an agent's log looks like: lines without a blank
// one between them are a single paragraph.
func longWorkParagraph() string {
	var text strings.Builder
	text.WriteString("# 日志\n\n")
	for i := range 300 {
		fmt.Fprintf(&text, "第%d行log中文and英文mixed，按<kbd>Cmd</kbd>继续\n", i+1)
	}
	return text.String()
}
