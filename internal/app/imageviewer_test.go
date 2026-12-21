package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func makeSolidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func encodeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, makeSolidRGBA(w, h, c)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, makeSolidRGBA(w, h, c), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSaveAnnotatedImageCopyAndReplace(t *testing.T) {
	a, _ := newTestApp(t)
	a.now = time.Date(2026, 12, 21, 17, 5, 30, 0, time.Local)

	sp := a.state.ActiveSpace()
	assetsDir := filepath.Join(sp.Root, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pngPath := filepath.Join(assetsDir, "demo.png")
	jpgPath := filepath.Join(assetsDir, "photo.jpg")
	origPNG := encodeSolidPNG(t, 40, 30, color.RGBA{20, 40, 200, 255})
	origJPG := encodeSolidJPEG(t, 40, 30, color.RGBA{20, 200, 40, 255})
	if err := os.WriteFile(pngPath, origPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jpgPath, origJPG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(sp.Root, "Notes.md", "# Notes\n\n![demo](assets/demo.png)\n\n![photo](assets/photo.jpg)\n"); err != nil {
		t.Fatal(err)
	}
	a.open("Notes.md")

	// 1. Save copy beside source file with native short semantic suffix (-批注 / -批注-2).
	annotated := makeSolidRGBA(40, 30, color.RGBA{220, 30, 30, 255})
	if err := a.saveAnnotatedImage(a.doc, "assets/demo.png", annotated, false); err != nil {
		t.Fatalf("saveAnnotatedImage copy failed: %v", err)
	}
	wantCopy := filepath.Join(assetsDir, "demo-批注.png")
	copyBytes, err := os.ReadFile(wantCopy)
	if err != nil {
		t.Fatalf("expected semantic-suffix copy %s: %v", wantCopy, err)
	}
	if decoded, _, err := image.Decode(bytes.NewReader(copyBytes)); err != nil {
		t.Fatalf("saved copy is not valid image: %v", err)
	} else if r, _, _, _ := decoded.At(5, 5).RGBA(); r < 50000 {
		t.Fatalf("saved copy did not preserve annotated red pixel: r=%d", r)
	}
	// Original file must remain untouched.
	afterOrig, _ := os.ReadFile(pngPath)
	if !bytes.Equal(afterOrig, origPNG) {
		t.Fatal("save copy unexpectedly modified original file")
	}

	// Saving a second copy gets -批注-2.png; annotating demo-批注.png strips prior
	// suffix and gets -批注-3.png instead of stacking -批注-批注.png.
	if err := a.saveAnnotatedImage(a.doc, "assets/demo.png", annotated, false); err != nil {
		t.Fatalf("second save copy failed: %v", err)
	}
	wantCopy2 := filepath.Join(assetsDir, "demo-批注-2.png")
	if _, err := os.Stat(wantCopy2); err != nil {
		t.Fatalf("expected sequential copy %s: %v", wantCopy2, err)
	}
	if err := a.saveAnnotatedImage(a.doc, "assets/demo-批注.png", annotated, false); err != nil {
		t.Fatalf("chained save copy failed: %v", err)
	}
	wantCopy3 := filepath.Join(assetsDir, "demo-批注-3.png")
	if _, err := os.Stat(wantCopy3); err != nil {
		t.Fatalf("expected stripped chained copy %s: %v", wantCopy3, err)
	}

	// 2. Replace source file in place (PNG) and verify backup in trashbin.
	var trashed []string
	a.trashFile = func(p string) error {
		trashed = append(trashed, p)
		return os.Remove(p)
	}
	if err := a.saveAnnotatedImage(a.doc, "assets/demo.png", annotated, true); err != nil {
		t.Fatalf("replace PNG source failed: %v", err)
	}
	if len(trashed) != 1 || filepath.Clean(trashed[0]) != filepath.Clean(pngPath) {
		t.Fatalf("expected original file to be backed up via trash before replace, got %v", trashed)
	}
	replacedBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if decoded, _, err := image.Decode(bytes.NewReader(replacedBytes)); err != nil {
		t.Fatalf("replaced PNG invalid: %v", err)
	} else if r, _, _, _ := decoded.At(5, 5).RGBA(); r < 50000 {
		t.Fatalf("replaced PNG missing annotated red pixel: r=%d", r)
	}

	// 3. Replace JPEG source preserves JPEG encoding.
	if err := a.saveAnnotatedImage(a.doc, "assets/photo.jpg", annotated, true); err != nil {
		t.Fatalf("replace JPG source failed: %v", err)
	}
	jpgOut, err := os.ReadFile(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(jpgOut, []byte{0xff, 0xd8, 0xff}) {
		t.Fatal("replacing a .jpg file should preserve JPEG format")
	}

	// 4. Remote image refuses replace, but allows saving copy to assets.
	if err := a.saveAnnotatedImage(a.doc, "https://example.com/remote.png", annotated, true); err == nil {
		t.Fatal("expected error replacing remote image")
	}
	if err := a.saveAnnotatedImage(a.doc, "https://example.com/remote.png", annotated, false); err != nil {
		t.Fatalf("expected remote image copy to save into assets: %v", err)
	}
	entries, _ := os.ReadDir(assetsDir)
	foundRemoteCopy := false
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), "remote-批注") {
			foundRemoteCopy = true
			break
		}
	}
	if !foundRemoteCopy {
		t.Fatalf("expected remote copy in assets/, got %v", entries)
	}
}

func TestInsertSameImageDeduplicatesInTargetAssetsFolder(t *testing.T) {
	a, tt := dropApp(t)
	extDir := t.TempDir()
	imgA := filepath.Join(extDir, "dup.png")
	imgB := filepath.Join(extDir, "other", "dup.png")
	_ = os.MkdirAll(filepath.Dir(imgB), 0o755)
	pngA := encodeSolidPNG(t, 32, 24, color.RGBA{10, 120, 200, 255})
	pngB := encodeSolidPNG(t, 32, 24, color.RGBA{200, 50, 30, 255})
	_ = os.WriteFile(imgA, pngA, 0o644)
	_ = os.WriteFile(imgB, pngB, 0o644)

	// Insert imgA twice + the file already inside assets/:
	// all must reuse assets/dup.png without creating dup-2.png.
	a.insertImages([]string{imgA}, -1)
	a.insertImages([]string{imgA}, -1)
	a.insertImages([]string{filepath.Join(root(a), "assets", "dup.png")}, -1)
	tt.Frame()

	entries, err := os.ReadDir(filepath.Join(root(a), "assets"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "dup.png" {
		t.Fatalf("expected single deduplicated dup.png, got %v", entries)
	}

	// Different bytes with the same filename must NOT overwrite; it gets dup-2.png.
	// Inserting that same second file again reuses dup-2.png without creating dup-3.png.
	a.insertImages([]string{imgB}, -1)
	a.insertImages([]string{imgB}, -1)
	tt.Frame()
	entries, err = os.ReadDir(filepath.Join(root(a), "assets"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected exactly dup.png and dup-2.png, got %v", entries)
	}
	if _, err := os.Stat(filepath.Join(root(a), "assets", "dup-2.png")); err != nil {
		t.Fatalf("expected dup-2.png for different image bytes: %v", err)
	}
}

func TestImageDecodeCompletionCannotReplaceNewerPixels(t *testing.T) {
	full := filepath.Join(t.TempDir(), "x.png")
	if err := os.WriteFile(full, encodeSolidPNG(t, 3, 2, color.RGBA{A: 255}), 0644); err != nil {
		t.Fatal(err)
	}
	d := &document{}
	done := make(chan func(), 1)
	if !d.imageResourceFrom(full, "x", func(f func()) { done <- f }).Loading {
		t.Fatal("expected async decode")
	}
	finish := <-done
	d.seedImageCache("x", full, makeSolidRGBA(3, 2, color.RGBA{R: 255, A: 255}))
	want := d.imgCache["x"].resource.Bitmap
	finish()
	if d.imgCache["x"].resource.Bitmap != want {
		t.Fatal("obsolete decode replaced a newer cache entry")
	}
}

func TestRotateSecondInlineImageAndUndo(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if err := os.WriteFile(filepath.Join(root(a), "pic.png"), encodeSolidPNG(t, 6, 4, color.RGBA{A: 255}), 0644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Inline.md", "x ![one](pic.png) 😀 ![two](pic.png) end\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("Inline.md")
	tt.Frame()
	ed := a.doc.ed
	first, second := 2, 7
	if !ed.Engine.SetInlineImageSize(first, 21, 22) || !ed.Engine.SetInlineImageSize(second, 31, 32) {
		t.Fatal("fixture offsets")
	}
	a.transformImage(a.doc, "", second, "pic.png", editor.ImageRotateCW)
	check := func(w, h float32, original bool) {
		t.Helper()
		r := ed.Doc.Blocks[0].Runs[3].Image
		if r.Width != w || r.Height != h || (r.URL == "pic.png") != original {
			t.Fatalf("unexpected second image %+v", r)
		}
	}
	check(32, 31, false)
	ed.Undo()
	check(31, 32, true)
}

func TestInvalidateImageUsesResolvedFile(t *testing.T) {
	a, _ := newTestApp(t)
	const src = "pic.png"
	for _, dir := range []string{"A", "B"} {
		if err := os.MkdirAll(filepath.Join(root(a), dir), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root(a), dir, src), encodeSolidPNG(t, 3, 2, color.RGBA{A: 255}), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d := &document{space: a.state.ActiveSpace(), rel: "A/doc.md"}
	other := &document{space: d.space, rel: "B/doc.md"}
	full := filepath.Join(root(a), "A", src)
	other.seedImageCache(src, filepath.Join(root(a), "B", src), makeSolidRGBA(3, 2, color.RGBA{A: 255}))
	want := other.imgCache[src].resource.Bitmap
	a.doc = other
	a.invalidateReplacedImageCaches(d, full, src, makeSolidRGBA(5, 4, color.RGBA{A: 255}))
	if other.imgCache[src].resource.Bitmap != want {
		t.Fatal("same URL in another folder was replaced")
	}
}

// Drive the same host contract as the viewer from headless document fixtures.
func (a *App) docImageRefInfoAt(d *document, id string, at int, cover bool, src string) (info editor.ImageRefInfo) {
	a.checkDocImageRefs(d, editor.ImageTarget{BlockID: id, InlineAt: at, IsCover: cover, Src: src}, func(res editor.ImageRefInfo, err error) { info = res })
	return
}
func (a *App) docImageRefInfo(d *document, src string) editor.ImageRefInfo {
	return a.docImageRefInfoAt(d, "", -1, false, src)
}

func (a *App) editTestImage(d *document, req editor.ImageEdit, auto bool) {
	if auto {
		a.checkDocImageRefs(d, req.ImageTarget, func(info editor.ImageRefInfo, err error) {
			if err != nil {
				return
			}
			if info.CanOverwriteAll && info.RefCount == 1 {
				req.Mode = editor.ImageOverwriteAll
			}
			a.applyDocImageEdit(d, req)
		})
	} else {
		a.applyDocImageEdit(d, req)
	}
}
func (a *App) cropImage(d *document, id, src string, r image.Rectangle, auto bool) {
	a.editTestImage(d, editor.ImageEdit{ImageTarget: editor.ImageTarget{BlockID: id, InlineAt: -1, Src: src}, Crop: r, Mode: editor.ImageOverwriteCurrent}, auto)
}
func (a *App) transformImage(d *document, id string, at int, src string, op editor.ImageTransform) {
	a.editTestImage(d, editor.ImageEdit{ImageTarget: editor.ImageTarget{BlockID: id, InlineAt: at, Src: src}, Transform: op, Mode: editor.ImageOverwriteCurrent}, true)
}
func (a *App) saveAnnotatedImageMode(d *document, id string, at int, cover bool, src string, img image.Image, mode editor.ImageOverwriteMode) (string, error) {
	res, err := a.applyDocImageEdit(d, editor.ImageEdit{ImageTarget: editor.ImageTarget{BlockID: id, InlineAt: at, IsCover: cover, Src: src}, Mode: mode, Annotated: img})
	return res.Src, err
}
func (a *App) saveAnnotatedImage(d *document, src string, img image.Image, replace bool) error {
	mode := editor.ImageOverwriteCopy
	id := ""
	if replace {
		mode = editor.ImageOverwriteAll
		for _, b := range d.ed.Doc.Blocks {
			if b.URL == src {
				id = b.ID
				break
			}
		}
	}
	_, err := a.saveAnnotatedImageMode(d, id, -1, false, src, img, mode)
	return err
}
