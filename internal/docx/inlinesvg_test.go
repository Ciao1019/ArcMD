package docx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
)

func TestExportRendersInlineSVGThroughCallback(t *testing.T) {
	const markup = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 160"><title>流程图</title><rect width="320" height="160" fill="#2563eb"/></svg>`
	doc := document.New()
	doc.Blocks = []*document.Block{document.NewBlock("raw", markup)}

	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{0x25, 0x63, 0xeb, 0xff})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	called := false
	out, err := Export(doc, Options{LoadInlineSVG: func(got string) (*RenderedMedia, error) {
		called = true
		if got != markup {
			t.Errorf("callback markup = %q, want original source", got)
		}
		return &RenderedMedia{Data: pngBuf.Bytes(), Ext: "png", WidthDIP: 320, HeightDIP: 160}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("LoadInlineSVG was not called for a raw inline SVG block")
	}
	zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	hasDocumentXML, hasMedia := false, false
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			hasDocumentXML = true
			if !strings.Contains(string(data), "<w:drawing") || strings.Contains(string(data), "&lt;svg") {
				t.Fatalf("document.xml did not render the inline SVG as a picture")
			}
		}
		if strings.HasPrefix(f.Name, "word/media/") {
			hasMedia = true
		}
	}
	if !hasDocumentXML || !hasMedia {
		t.Fatalf("DOCX missing rendered drawing: document=%v media=%v", hasDocumentXML, hasMedia)
	}
}
