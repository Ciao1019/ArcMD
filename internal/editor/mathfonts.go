package editor

import (
	"embed"
	"sync"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Textus uses these KaTeX faces. Embedding them keeps native formulas
// consistent on machines without mathematical fonts installed.
//
//go:embed fonts/KaTeX_Main-Regular.ttf fonts/KaTeX_Math-Italic.ttf
//go:embed fonts/KaTeX_Main-Bold.ttf fonts/KaTeX_Math-BoldItalic.ttf
//go:embed fonts/KaTeX_AMS-Regular.ttf
//go:embed fonts/KaTeX_Size1-Regular.ttf fonts/KaTeX_Size2-Regular.ttf
var mathFonts embed.FS

var mathFallbackFaces = [...]string{"KaTeX_AMS-Regular", "KaTeX_Size1-Regular", "KaTeX_Size2-Regular"}

// MathFontData returns the raw TTF bytes of the embedded KaTeX faces
// (Main Regular, Main Bold, Math Italic, and Math BoldItalic) for vector PDF
// embedding.
func MathFontData() (regular, bold, mathItalic, mathBoldItalic []byte) {
	regular, _ = mathFonts.ReadFile("fonts/KaTeX_Main-Regular.ttf")
	bold, _ = mathFonts.ReadFile("fonts/KaTeX_Main-Bold.ttf")
	mathItalic, _ = mathFonts.ReadFile("fonts/KaTeX_Math-Italic.ttf")
	mathBoldItalic, _ = mathFonts.ReadFile("fonts/KaTeX_Math-BoldItalic.ttf")
	return regular, bold, mathItalic, mathBoldItalic
}

var mathInkFaces = sync.OnceValue(func() [4]*sfnt.Font {
	r, b, i, bi := MathFontData()
	var faces [4]*sfnt.Font
	for index, data := range [4][]byte{r, b, i, bi} {
		faces[index], _ = sfnt.Parse(data)
	}
	return faces
})

func mathGlyphInk(text string, size float32, italic, bold bool) (top, bottom float32, ok bool) {
	r, n := utf8.DecodeRuneInString(text)
	if n == 0 || n != len(text) {
		return 0, 0, false
	}
	index := 0
	if bold {
		index++
	}
	if italic {
		index += 2
	}
	face := mathInkFaces()[index]
	if face == nil {
		return 0, 0, false
	}
	var buf sfnt.Buffer
	glyph, err := face.GlyphIndex(&buf, r)
	if err != nil || glyph == 0 {
		return 0, 0, false
	}
	units := int(face.UnitsPerEm())
	bounds, _, err := face.GlyphBounds(&buf, glyph, fixed.I(units), font.HintingNone)
	if err != nil {
		return 0, 0, false
	}
	scale := size / (64 * float32(units))
	return float32(bounds.Min.Y) * scale, float32(bounds.Max.Y) * scale, true
}

// RegisterMathPDFFonts registers the native formula faces in fallback order.
func RegisterMathPDFFonts(w *pdf.Writer) {
	reg, bold, it, boldIt := MathFontData()
	w.RegisterFontData(pdf.FontMath, false, false, reg)
	w.RegisterFontData(pdf.FontMath, true, false, bold)
	w.RegisterFontData(pdf.FontMathItalic, false, true, it)
	w.RegisterFontData(pdf.FontMathItalic, true, true, boldIt)
	for _, name := range mathFallbackFaces {
		data, _ := mathFonts.ReadFile("fonts/" + name + ".ttf")
		w.RegisterFontData(pdf.FontMath, false, false, data)
	}
}

var loadMathFonts = sync.OnceValue(func() error {
	primary := []string{"KaTeX_Main-Regular", "KaTeX_Math-Italic", "KaTeX_Main-Bold", "KaTeX_Math-BoldItalic"}
	for _, name := range append(primary, mathFallbackFaces[:]...) {
		data, err := mathFonts.ReadFile("fonts/" + name + ".ttf")
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(data, ""); err != nil {
			return err
		}
	}
	return nil
})
