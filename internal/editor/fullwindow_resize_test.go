package editor

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/bookdoc"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/ui"
)

// What fills the window goes on doing so when the window resizes: a
// picture, a PDF, a book, a whiteboard or a diagram opened in one size and
// brought to another looks as one opened there.
func TestFullWindowViewsFollowTheWindow(t *testing.T) {
	_, paper := buildTestPDF(t)
	epub := buildTestEPUBDoc(t)
	photo := solidTestRGBA(900, 700, color.RGBA{50, 140, 90, 255})
	bitmap := ui.NewBitmap(photo)
	click := func(t *testing.T, tt *ui.Tester, name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	picture := func(t *testing.T, _ *Editor, tt *ui.Tester) {
		click(t, tt, "查看图片：local.png")
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
	}
	for _, view := range []struct {
		name, md string
		open     func(t *testing.T, e *Editor, tt *ui.Tester)
		inside   string // something in the view
	}{
		{"picture", "![local](local.png)", picture, "图片预览画布：滚轮缩放，拖动平移"},
		{"crop", "![local](local.png)", func(t *testing.T, e *Editor, tt *ui.Tester) {
			picture(t, e, tt)
			click(t, tt, "裁剪图片")
		}, "移动裁剪框"},
		{"pdf", "# A\n\n![spec](assets/spec.pdf)\n", func(_ *testing.T, e *Editor, _ *ui.Tester) { e.OpenPDFModal(e.Doc.Blocks[1].ID) }, "完成"},
		{"book", "# A\n\n![book](assets/handbook.epub)\n", func(_ *testing.T, e *Editor, _ *ui.Tester) { e.openBookModal(e.Doc.Blocks[1].ID) }, "完成"},
		{"whiteboard", "# A\n\n![board](assets/board.excalidraw.svg)\n", func(_ *testing.T, e *Editor, _ *ui.Tester) { e.openBoardModal(e.Doc.Blocks[1].ID) }, "完成"},
		{"diagram", flowMermaidMD, func(_ *testing.T, e *Editor, _ *ui.Tester) { e.openMermaidPreview(e.Doc.Blocks[0].ID) }, "缩小图表"},
	} {
		t.Run(view.name, func(t *testing.T) {
			type size struct{ w, h float32 }
			show := func(opened, now size) (ui.Rect, *image.RGBA) {
				e := FromDocument(ImportMarkdown(view.md))
				tt := ui.NewTester(func() {
					View(e, Options{Theme: ui.Current().Theme(), Width: 800,
						LoadImage: func(string) ImageResource {
							return ImageResource{Bitmap: bitmap, Local: true, Width: 900, Height: 700}
						},
						LoadRawImage:   func(string) image.Image { return photo },
						EditImage:      func(ImageEdit) (ImageEditResult, error) { return ImageEditResult{}, nil },
						LoadPDF:        func(string) (*pdfdoc.Document, uint64, error) { return paper, 1, nil },
						LoadBook:       func(string) (*bookdoc.Document, uint64, error) { return epub, 1, nil },
						LoadWhiteboard: func(string) (*whiteboard.Scene, uint64, error) { return whiteboard.StarterScene(), 1, nil },
					})
				}, opened.w, opened.h)
				tt.SetLocale("zh-Hans")
				tt.Frame()
				view.open(t, e, tt)
				tt.Advance(time.Second)
				tt.Resize(now.w, now.h)
				tt.Advance(time.Second)
				r, ok := tt.Find(view.inside)
				if !ok {
					t.Fatalf("no %q in %q", view.inside, tt.Texts())
				}
				return r, tt.Image()
			}
			small, large := size{860, 560}, size{1200, 800}
			for _, to := range []struct {
				name     string
				from, to size
			}{{"smaller", large, small}, {"larger", small, large}} {
				got, gotImg := show(to.from, to.to)
				want, wantImg := show(to.to, to.to)
				if got != want {
					t.Errorf("made %s, %q is at %v, want %v", to.name, view.inside, got, want)
				}
				if n := countDifferentPixels(gotImg, wantImg); n != 0 {
					t.Errorf("made %s, %d pixels differ", to.name, n)
				}
			}
		})
	}
}

// A note being written on a picture stays where it was put, text and
// keyboard with it, when the window resizes.
func TestNoteOnPictureFollowsTheWindow(t *testing.T) {
	photo := solidTestRGBA(900, 700, color.RGBA{50, 140, 90, 255})
	bitmap := ui.NewBitmap(photo)
	e := New("![local](local.png)")
	tt := ui.NewTester(func() {
		View(e, Options{Theme: ui.Current().Theme(), Width: 800,
			LoadImage: func(string) ImageResource {
				return ImageResource{Bitmap: bitmap, Local: true, Width: 900, Height: 700}
			},
			LoadRawImage: func(string) image.Image { return photo },
			EditImage:    func(ImageEdit) (ImageEditResult, error) { return ImageEditResult{}, nil },
		})
	}, 1200, 800)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("查看图片：local.png")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Second)
	click("批注")
	click("文字")
	tt.ClickAt(ui.Point{X: 600, Y: 400})
	tt.Frame()
	tt.Type("half")
	tt.Resize(860, 560)
	tt.Advance(time.Second)
	tt.Type(" done")
	tt.Frame()
	v := e.imageViewer
	if !v.ann.textEditing || v.ann.textDraft != "half done" {
		t.Fatalf("writing %v, text %q", v.ann.textEditing, v.ann.textDraft)
	}
	canvas, _ := tt.Find("图片预览画布：滚轮缩放，拖动平移")
	field, ok := tt.Find("批注文字输入框")
	if !ok || field.X < canvas.X || field.X+field.W > canvas.X+canvas.W || field.Y < canvas.Y || field.Y+field.H > canvas.Y+canvas.H {
		t.Fatalf("the note is at %v in a window of %v", field, canvas)
	}
}
