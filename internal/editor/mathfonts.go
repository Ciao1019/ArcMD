package editor

import (
	"embed"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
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

const mathInkEm = 1000

type mathInkBounds struct {
	top, bottom fixed.Int26_6
	ok          bool
}

// mathInkSet caches unscaled bounds for each style's embedded font cascade.
// An array covers common Latin runs; only supported runes enter the map.
type mathInkSet struct {
	mu    sync.Mutex
	faces []*sfnt.Font
	ascii [utf8.RuneSelf]mathInkBounds
	other map[rune]mathInkBounds
	buf   sfnt.Buffer
}

var mathInkSets = sync.OnceValue(func() *[4]mathInkSet {
	parse := func(data []byte) *sfnt.Font {
		face, _ := sfnt.Parse(data)
		return face
	}
	r, b, i, bi := MathFontData()
	reg, bold := parse(r), parse(b)
	sets := &[4]mathInkSet{
		{faces: []*sfnt.Font{reg}}, {faces: []*sfnt.Font{bold}},
		{faces: []*sfnt.Font{parse(i), reg}}, {faces: []*sfnt.Font{parse(bi), bold}},
	}
	for i := range sets {
		sets[i].other = make(map[rune]mathInkBounds)
	}
	for _, name := range mathFallbackFaces {
		data, _ := mathFonts.ReadFile("fonts/" + name + ".ttf")
		face := parse(data)
		for i := range sets {
			sets[i].faces = append(sets[i].faces, face)
		}
	}
	return sets
})

// loadGlyph is called with the set locked. Marks need the system shaper's
// positioning, and a run with any unsupported glyph needs shaped metrics.
func (s *mathInkSet) loadGlyph(r rune) mathInkBounds {
	if unicode.IsMark(r) {
		return mathInkBounds{}
	}
	for _, face := range s.faces {
		if face == nil {
			continue
		}
		glyph, err := face.GlyphIndex(&s.buf, r)
		if err != nil || glyph == 0 {
			continue
		}
		segments, err := face.LoadGlyph(&s.buf, glyph, fixed.I(mathInkEm), nil)
		if err != nil {
			return mathInkBounds{}
		}
		ink := mathInkBounds{ok: true}
		if box := segments.Bounds(); !box.Empty() {
			ink.top, ink.bottom = box.Min.Y, box.Max.Y
		}
		if r < utf8.RuneSelf {
			s.ascii[r] = ink
		} else {
			s.other[r] = ink
		}
		return ink
	}
	return mathInkBounds{}
}

func mathGlyphInk(text string, size float32, italic, bold bool) (top, bottom float32, ok bool) {
	if text == "" {
		return 0, 0, false
	}
	index := 0
	if bold {
		index++
	}
	if italic {
		index += 2
	}
	set := &mathInkSets()[index]
	set.mu.Lock()
	defer set.mu.Unlock()
	var run mathInkBounds
	for _, r := range text {
		var ink mathInkBounds
		if r < utf8.RuneSelf {
			ink = set.ascii[r]
		} else {
			ink = set.other[r]
		}
		if !ink.ok {
			ink = set.loadGlyph(r)
			if !ink.ok {
				return 0, 0, false
			}
		}
		if ink.top == ink.bottom {
			continue
		}
		if run.top == run.bottom {
			run = ink
		} else {
			run.top = min(run.top, ink.top)
			run.bottom = max(run.bottom, ink.bottom)
		}
	}
	scale := size / (64 * mathInkEm)
	return float32(run.top) * scale, float32(run.bottom) * scale, true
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
