package editor

import (
	"math"
	"runtime"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func TestSlantedInequalitiesUseEmbeddedAMS(t *testing.T) {
	assertMathGlyphAdvances(t, "KaTeX_AMS-Regular", "⩽⩾")
}

func TestIntegralGlyphsUseEmbeddedFallback(t *testing.T) {
	assertMathGlyphAdvances(t, "KaTeX_Main-Regular", "∫")
	assertMathGlyphAdvances(t, "KaTeX_Size1-Regular", "∬∭∮")
}

func assertMathGlyphAdvances(t *testing.T, faceName, symbols string) {
	t.Helper()
	if err := loadMathFonts(); err != nil {
		t.Fatal(err)
	}
	data, err := mathFonts.ReadFile("fonts/" + faceName + ".ttf")
	if err != nil {
		t.Fatal(err)
	}
	face, err := sfnt.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	e := New("")
	const size = 40
	for _, r := range symbols {
		glyph, err := face.GlyphIndex(nil, r)
		if err != nil || glyph == 0 {
			t.Fatalf("%s is missing %c: %v", faceName, r, err)
		}
		outline, err := face.LoadGlyph(nil, glyph, fixed.I(size), nil)
		if err != nil || len(outline) == 0 {
			t.Fatalf("%s has no outline for %c: %v", faceName, r, err)
		}
		advance, err := face.GlyphAdvance(nil, glyph, fixed.I(size), font.HintingNone)
		if err != nil {
			t.Fatal(err)
		}
		want := float64(advance) / 64
		if runtime.GOOS == "linux" {
			want = math.Round(want)
		}
		got, _ := e.glyphs(string(r), size, false, false).Size()
		if math.Abs(float64(got)-want) > .05 {
			t.Errorf("%c advances %g, want %g from %s", r, got, want, faceName)
		}
	}
}
