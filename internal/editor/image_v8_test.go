package editor

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func solidBitmap(w, h int, c color.RGBA) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return ui.NewBitmap(img)
}

func TestImageV8PreviewToSharpCrossfadeAndCacheHitSkip(t *testing.T) {
	previewBmp := solidBitmap(64, 36, color.RGBA{R: 200, G: 80, B: 80, A: 255})
	sharpBmp := solidBitmap(640, 360, color.RGBA{R: 40, G: 140, B: 220, A: 255})
	fullBmp := solidBitmap(1600, 900, color.RGBA{R: 30, G: 190, B: 100, A: 255})

	curRes := ImageResource{
		Preview: previewBmp,
		Width:   1600,
		Height:  900,
		Loading: true,
		Local:   true,
	}
	fullCalls := 0

	e := New("Intro text\n\n![hero](assets/hero.jpg)\n\nFooter text")
	tt := ui.NewTester(func() {
		c := ui.Current()
		View(e, Options{
			Theme:  c.Theme(),
			Width:  640,
			Column: 520,
			LoadImage: func(src string) ImageResource {
				return curRes
			},
			LoadFullImage: func(src string) ImageResource {
				fullCalls++
				return ImageResource{Bitmap: fullBmp, Width: 1600, Height: 900, Local: true}
			},
		})
	}, 720, 600)
	tt.Frame()

	// Preserve selection and reserved aspect bounds across localized UpdateImage.
	e.SetSelection(2, 5)
	if len(e.rows) < 2 || e.rows[1].picture == nil {
		t.Fatal("missing image figure during preview loading")
	}
	beforeBounds := e.rows[1].picture.bounds
	if beforeBounds.W <= 0 || beforeBounds.H <= 0 {
		t.Fatalf("expected reserved aspect bounds, got %+v", beforeBounds)
	}

	// Upgrade preview -> sharp via localized UpdateImage.
	curRes = ImageResource{
		Bitmap:   sharpBmp,
		Width:    1600,
		Height:   900,
		Local:    true,
		LoadedAt: time.Now(),
	}
	if !e.UpdateImage("assets/hero.jpg", curRes) {
		t.Fatal("UpdateImage returned false for active image")
	}
	tt.Frame()

	sel := e.Selection().Range
	if sel.Start != 2 || sel.End != 5 {
		t.Fatalf("UpdateImage altered selection: got %+v, want [2,5]", sel)
	}
	afterBounds := e.rows[1].picture.bounds
	if afterBounds != beforeBounds {
		t.Fatalf("layout shifted on preview->sharp upgrade: %+v -> %+v", beforeBounds, afterBounds)
	}
	fig := e.rows[1].picture
	if fig.resource.TransitionFrom != previewBmp || fig.resource.TransitionAt.IsZero() {
		t.Fatalf("expected true preview->sharp crossfade state, got TransitionFrom=%v TransitionAt=%v", fig.resource.TransitionFrom != nil, fig.resource.TransitionAt)
	}

	// After 160ms, crossfade completes and drops the temporary preview bitmap reference.
	tt.Advance(160 * time.Millisecond)
	tt.Frame()
	if e.rows[1].picture.resource.TransitionFrom != nil {
		t.Fatal("expected TransitionFrom to be cleared after crossfade completed")
	}

	// Cache hit skips crossfade animation entirely.
	cachedRes := ImageResource{
		Bitmap:    sharpBmp,
		Width:     1600,
		Height:    900,
		FromCache: true,
		Local:     true,
	}
	e.UpdateImage("assets/hero.jpg", cachedRes)
	tt.Frame()
	if e.rows[1].picture.resource.TransitionFrom != nil || !e.rows[1].picture.resource.TransitionAt.IsZero() {
		t.Fatal("cache hit should skip crossfade animation")
	}

	// Opening lightbox upgrades detail-tier bitmap to full original quality via LoadFullImage.
	e.openImageLightbox(e.rows[1].leaf.Block.ID, "hero.jpg", cachedRes, afterBounds, "assets/hero.jpg", Options{
		LoadImage: func(string) ImageResource { return cachedRes },
		LoadFullImage: func(string) ImageResource {
			fullCalls++
			return ImageResource{Bitmap: fullBmp, Width: 1600, Height: 900, Local: true}
		},
	})
	if fullCalls == 0 || e.imageViewer.bitmap != fullBmp {
		t.Fatalf("lightbox did not upgrade to full original quality: calls=%d upgraded=%v", fullCalls, e.imageViewer.bitmap == fullBmp)
	}
}
