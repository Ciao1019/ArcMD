package app

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/cards"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const repeatedImageSrc = "assets/repeated.png"

func newCardImageFixture(t *testing.T, body string) (*App, cards.Card) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	full := filepath.Join(sp.Root, cards.DirName, repeatedImageSrc)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, encodeSolidPNG(t, 32, 16, color.RGBA{A: 255}), 0644); err != nil {
		t.Fatal(err)
	}
	c, _, err := cards.Save(sp.Root, cards.Card{SpaceID: sp.ID, Title: "Repeated", Kind: cards.KindImage, Cover: repeatedImageSrc, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	c.SpaceID = sp.ID
	a.refreshCards()
	return a, c
}

func TestImageRefsDetectNewDocumentBeforeWatcher(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := os.WriteFile(filepath.Join(sp.Root, "one.png"), encodeSolidPNG(t, 32, 16, color.RGBA{A: 255}), 0644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(sp.Root, "A.md", "![one](one.png)"); err != nil {
		t.Fatal(err)
	}
	a.open("A.md")
	first := a.docImageRefInfo(a.doc, "one.png")
	if err := vault.Write(sp.Root, "B.md", "![one](one.png)"); err != nil {
		t.Fatal(err)
	}
	next := a.docImageRefInfo(a.doc, "one.png")
	count := a.collectSpaceAttachmentRefs(sp, false)[canonicalPath(filepath.Join(sp.Root, "one.png"))]
	if first.RefCount != 1 || count != 2 || next.RefCount != count {
		t.Errorf("opened=%d rechecked=%d scanned=%d canOverwriteAll=%v", first.RefCount, next.RefCount, count, next.CanOverwriteAll)
	}
}

func TestCardImagesRespectBitmapBudget(t *testing.T) {
	a, c := newCardImageFixture(t, "![cover](assets/repeated.png)")
	sp := a.state.ActiveSpace()
	a.search.async = true
	done := make(chan func(), 32)
	a.runAsync = func(fn func()) { done <- fn }
	data := encodeSolidPNG(t, 1024, 512, color.RGBA{A: 255})
	for i := range 32 {
		url := "assets/test-" + string(rune(0x4e00+i)) + ".png"
		if err := os.WriteFile(filepath.Join(sp.Root, cards.DirName, url), data, 0644); err != nil {
			t.Fatal(err)
		}
		c.CoverImage = url
		res := a.cardCoverImage(c)
		if !res.Loading {
			t.Fatal("expected loading")
		}
		(<-done)()
		if a.cardCoverImage(c).Bitmap == nil {
			t.Fatal("missing bitmap")
		}
	}
	a.flushPendingCardImages()
	h := a.cardImgDocs[sp.ID]
	var n int64
	for _, entry := range h.imgCache {
		n += bitmapBytes(entry.resource)
	}
	t.Logf("card images=%d dims=%d pixel estimate=%d MiB clock=%d", len(h.imgCache), len(h.imgDims), n>>20, h.imgClock)
	if n > maxDocBitmapBytes || len(h.imgCache) > maxResidentDocImages || len(h.imgDims) > maxResidentDocImages {
		t.Errorf("card holder exceeds document budget")
	}
}

func TestImageReferenceScanRejectsStaleResult(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := os.WriteFile(filepath.Join(sp.Root, "one.png"), encodeSolidPNG(t, 32, 16, color.RGBA{A: 255}), 0644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(sp.Root, "A.md", "![one](one.png)"); err != nil {
		t.Fatal(err)
	}
	a.open("A.md")
	done := make(chan func(), 1)
	a.search.async = true
	a.runAsync = func(fn func()) { done <- fn }
	var called bool
	a.checkDocImageRefs(a.doc, editor.ImageTarget{Src: "one.png", InlineAt: -1}, func(info editor.ImageRefInfo, err error) {
		called = true
		if err == nil || info.CanOverwriteAll {
			t.Fatal("stale background check granted overwrite")
		}
	})
	finish := <-done
	a.invalidateResolvedImages()
	finish()
	if !called {
		t.Fatal("stale check did not release pending state")
	}
}

func TestCardGridSkipsOffscreenImages(t *testing.T) {
	a, c := newCardImageFixture(t, "![cover](assets/repeated.png)")
	sp := a.state.ActiveSpace()
	data := encodeSolidPNG(t, 64, 32, color.RGBA{A: 255})
	var items []cards.Card
	for i := range 40 {
		c.ID = fmt.Sprint(i)
		c.CoverImage = fmt.Sprintf("assets/%d.png", i)
		if err := os.WriteFile(filepath.Join(sp.Root, cards.DirName, c.CoverImage), data, 0644); err != nil {
			t.Fatal(err)
		}
		items = append(items, c)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Height(400), style.Overflow(style.Clip)).Children(func() {
			a.libraryCardsMasonry(ui.Current().Theme(), items, 2, 220)
		})
	}, 500, 400)
	tt.Frame()
	h := a.cardImgDocs[sp.ID]
	if h == nil || len(h.imgCache) == 0 || len(h.imgCache) > 6 {
		t.Fatal("grid decoded offscreen covers or skipped visible covers")
	}
}
