package editor

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func solidTestRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func countDifferentPixels(a, b *image.RGBA) int {
	if a == nil || b == nil || a.Bounds() != b.Bounds() {
		return -1
	}
	diff := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
			diff++
		}
	}
	return diff
}

func TestImageHUDLookAdaptsToLightAndDarkThemes(t *testing.T) {
	light := ImageHUDLookOf(ui.LightTheme(), Page{})
	dark := ImageHUDLookOf(ui.DarkTheme(), Page{})
	nilTheme := ImageHUDLookOf(nil, Page{})

	if light.Fill != nilTheme.Fill || light.Ink != nilTheme.Ink || light.Border != nilTheme.Border || light.Shadow != nilTheme.Shadow {
		t.Fatalf("nil theme should fall back to light look: nil=%+v light=%+v", nilTheme, light)
	}
	if light.Fill == dark.Fill || light.HoverFill == dark.HoverFill || light.ActiveFill == dark.ActiveFill {
		t.Fatalf("light and dark fills must differ: light=%+v dark=%+v", light, dark)
	}
	if light.Ink == dark.Ink || light.MutedInk == dark.MutedInk || light.Border == dark.Border {
		t.Fatalf("light and dark ink/border must differ: light=%+v dark=%+v", light, dark)
	}
	if light.Shadow == dark.Shadow {
		t.Fatalf("light and dark shadows must differ: light=%+v dark=%+v", light.Shadow, dark.Shadow)
	}
	if light.Fill.A >= 255 || dark.Fill.A >= 255 {
		t.Fatalf("frosted HUD fills should stay translucent: light.A=%v dark.A=%v", light.Fill.A, dark.Fill.A)
	}
	lightMenu := glassMenuColors(ui.LightTheme(), Page{})
	darkMenu := glassMenuColors(ui.DarkTheme(), Page{})
	if light.GlassTint != lightMenu.glassTint || dark.GlassTint != darkMenu.glassTint {
		t.Fatalf("ImageHUD glass tint should match right-click glass menu: light=%+v/%+v dark=%+v/%+v", light.GlassTint, lightMenu.glassTint, dark.GlassTint, darkMenu.glassTint)
	}
	if light.OpaqueBg != lightMenu.opaqueBg || dark.OpaqueBg != darkMenu.opaqueBg || light.Clarity != lightMenu.clarity || dark.Clarity != darkMenu.clarity {
		t.Fatalf("ImageHUD material parameters should match right-click glass menu")
	}
	if light.Ink != lightMenu.text || dark.Ink != darkMenu.text {
		t.Fatalf("unexpected ink tokens: light=%+v dark=%+v", light.Ink, dark.Ink)
	}

	customAccent := style.RGB(220, 80, 40)
	overridden := ImageHUDLookOf(ui.LightTheme(), Page{MenuAccent: customAccent})
	if overridden.Accent != customAccent {
		t.Fatalf("expected MenuAccent override %+v, got %+v", customAccent, overridden.Accent)
	}
	fallback := ImageHUDLookOf(&ui.Theme{}, Page{})
	if fallback.Accent != style.RGB(59, 130, 246) {
		t.Fatalf("expected default fallback accent RGB(59,130,246), got %+v", fallback.Accent)
	}
	if fallback.AccentHover != fallback.Accent.Mix(style.RGB(255, 255, 255), 0.12) {
		t.Fatalf("unexpected AccentHover %+v", fallback.AccentHover)
	}
}

func TestAnnotationCompositePreservesTransparentPNGAlpha(t *testing.T) {
	// Transparent 200x120 PNG with an opaque blue badge in the top-left quadrant.
	base := image.NewRGBA(image.Rect(0, 0, 200, 120))
	badgeColor := color.RGBA{25, 110, 220, 255}
	for y := 10; y < 40; y++ {
		for x := 10; x < 60; x++ {
			base.SetRGBA(x, y, badgeColor)
		}
	}
	ann := imageAnnotator{
		active:  true,
		canvasW: 200,
		canvasH: 120,
		items: []annotationItem{
			{
				tool:  annotateToolLine,
				color: annotateSwatches[0].color, // Red
				width: 6,
				x0:    80, y0: 60, x1: 170, y1: 60,
			},
		},
	}
	out := ann.renderCompositeWithBase(base)
	if out == nil {
		t.Fatal("renderCompositeWithBase returned nil")
	}
	if got := out.RGBAAt(190, 110); got.A != 0 {
		t.Fatalf("transparent corner pixel should stay alpha=0, got %+v", got)
	}
	if got := out.RGBAAt(30, 25); got != badgeColor {
		t.Fatalf("opaque base badge pixel = %+v, want %+v", got, badgeColor)
	}
	if got := out.RGBAAt(125, 60); got.A < 200 || got.R < 180 {
		t.Fatalf("annotated red stroke pixel = %+v, want strong opaque red", got)
	}
}

func TestAnnotationHistoryBranchesAndClear(t *testing.T) {
	var a imageAnnotator
	add := func(x float32) { a.pushUndo(); a.items = append(a.items, annotationItem{x0: x}) }
	for i := range 90 {
		add(float32(i))
	}
	for range 64 {
		if !a.undo() {
			t.Fatal("lost undo")
		}
	}
	if a.undo() || len(a.items) != 26 {
		t.Fatal("history limit")
	}
	if !a.redo() || a.items[26].x0 != 26 {
		t.Fatal("redo")
	}
	add(101)
	if a.redo() || !a.clear() || !a.undo() || a.items[27].x0 != 101 {
		t.Fatal("branch and clear")
	}
	if !a.undo() || a.items[26].x0 != 26 || !a.redo() || a.items[27].x0 != 101 {
		t.Fatal("branch corrupted")
	}
}
