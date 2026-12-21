package app

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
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
