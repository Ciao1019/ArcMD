package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

func TestStaticReducedMotionSVGUnwrapsOnlyStandaloneRules(t *testing.T) {
	const commentRule = `/* @media (prefers-reduced-motion: reduce) { .hero { display: none; } } */`
	const stringRule = `content: "@media (prefers-reduced-motion: reduce) { .hero { color: red; } }";`
	const combined = `@media (prefers-reduced-motion: reduce) and (prefers-color-scheme: dark) { .hero { opacity: .5 !important; } }`
	const dark = `@media (prefers-color-scheme: dark) { .hero { fill: #fff; } }`
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><style type="text/css">` +
		`.hero { opacity: 0; animation: reveal 10s infinite; }` +
		commentRule +
		`.note::after { ` + stringRule + ` }` +
		`@media screen and (PREFERS-REDUCED-MOTION: REDUCE) { /* } */ .hero { content: "}"; opacity: 1 !important; } }` +
		combined + dark +
		`</style><rect class="hero" width="20" height="20" fill="#ff0000"/></svg>`

	got := string(staticReducedMotionSVG([]byte(src)))
	for _, want := range []string{
		commentRule,
		stringRule,
		combined,
		dark,
		`.hero { content: "}"; opacity: 1 !important; }`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("transformed SVG lost %q", want)
		}
	}
	if strings.Contains(got, "@media screen and (PREFERS-REDUCED-MOTION") {
		t.Error("standalone reduced-motion media query was not unwrapped")
	}
}

func TestStaticReducedMotionSVGHandlesMultipleStyleBlocksAndMalformedInput(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">` +
		`<style>@media(prefers-reduced-motion:reduce){.a{opacity:1!important}}</style>` +
		`<style></style>` +
		`<style>@media (prefers-reduced-motion: reduce) { .b { opacity: 1 !important; } }</style>` +
		`<text>@media (prefers-reduced-motion: reduce) { not css }</text></svg>`
	got := string(staticReducedMotionSVG([]byte(src)))
	for _, want := range []string{`.a{opacity:1!important}`, `.b { opacity: 1 !important; }`} {
		if !strings.Contains(got, want) {
			t.Errorf("transformed SVG missing %q: %s", want, got)
		}
	}
	if strings.Count(got, "@media") != 1 {
		t.Fatalf("expected only the <text> mention of @media to remain, got: %s", got)
	}

	malformed := `<svg xmlns="http://www.w3.org/2000/svg"><style>@media (prefers-reduced-motion: reduce) { .a { opacity: 1; }</style></svg>`
	if got := staticReducedMotionSVG([]byte(malformed)); string(got) != malformed {
		t.Fatalf("malformed media block should be left untouched, got %s", got)
	}
	noMedia := `<svg xmlns="http://www.w3.org/2000/svg"><rect width="4" height="4"/></svg>`
	if got := staticReducedMotionSVG([]byte(noMedia)); string(got) != noMedia {
		t.Fatalf("SVG without reduced-motion rules should be returned unchanged, got %s", got)
	}
}

func TestParseSVGForDisplayUsesReducedMotionFrame(t *testing.T) {
	const src = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><style>` +
		`.card { opacity: 0; animation: reveal 10s infinite; }` +
		`@keyframes reveal { 0% { opacity: 0; } 50% { opacity: 1; } 100% { opacity: 0; } }` +
		`@media (prefers-reduced-motion: reduce) { .card { opacity: 1 !important; } }` +
		`@media (prefers-color-scheme: dark) { .card { fill: #00ff00; } }` +
		`</style><rect class="card" width="20" height="20" fill="#ff0000"/></svg>`

	raw, err := ui.ParseSVG([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if px := raw.Image(20, 20, nil).RGBAAt(10, 10); px.A != 0 {
		t.Fatalf("raw SVG base frame should be hidden (opacity 0), got %+v", px)
	}

	svg, err := parseSVGForDisplay([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	px := svg.Image(20, 20, nil).RGBAAt(10, 10)
	if px.A != 0xff || px.R != 0xff || px.G != 0 || px.B != 0 {
		t.Fatalf("reduced-motion frame pixel = %+v, want opaque red", px)
	}
	if dark := svg.WithDark(true).Image(20, 20, nil).RGBAAt(10, 10); dark.A != 0xff || dark.G != 0xff || dark.R != 0 || dark.B != 0 {
		t.Fatalf("dark-scheme reduced-motion frame pixel = %+v, want opaque green", dark)
	}

	res := decodeImageBytes([]byte(src), true)
	if res.Bitmap == nil || !res.HasValidSVG() || res.Problem != editor.ImageInvalid {
		t.Fatalf("decodeImageBytes should rasterize the visible static SVG, got %+v", res)
	}
}

func TestRepositoryReadmeSVGsUseReducedMotionFallback(t *testing.T) {
	names, err := filepath.Glob(filepath.Join("..", "..", "docs", "images", "readme", "*.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no README SVG artwork found")
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := ui.ParseSVG(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if rawMissing := strings.Join(raw.Unsupported(), "\n"); !strings.Contains(rawMissing, "prefers-reduced-motion") {
			t.Errorf("%s no longer relies on prefers-reduced-motion (%v); update this test", name, raw.Unsupported())
		}
		svg, err := parseSVGForDisplay(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if missing := strings.Join(svg.Unsupported(), "\n"); strings.Contains(missing, "prefers-reduced-motion") {
			t.Errorf("%s still ignores its reduced-motion rules in the native renderer: %s", name, missing)
		}
	}
}

func TestIntroSVGHeadlineVisibleInNativeRenderer(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "images", "readme", "intro-zh-CN.svg"))
	if err != nil {
		t.Fatal(err)
	}
	countDark := func(svg *ui.SVG) int {
		img := svg.Image(920, 400, nil)
		dark := 0
		for y := 100; y < 180; y++ {
			for x := 60; x < 860; x++ {
				c := img.RGBAAt(x, y)
				if c.A > 200 && c.R < 80 && c.G < 80 && c.B < 80 {
					dark++
				}
			}
		}
		return dark
	}
	raw, err := ui.ParseSVG(data)
	if err != nil {
		t.Fatal(err)
	}
	display, err := parseSVGForDisplay(data)
	if err != nil {
		t.Fatal(err)
	}
	before, after := countDark(raw), countDark(display)
	// The bare animated logo has only a few dark outline pixels in the
	// headline band; the composed still frame puts the full headline there.
	if after < 2000 {
		t.Fatalf("intro headline still hidden in native renderer: dark pixels before=%d after=%d", before, after)
	}
}
