package app

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/docx"
	"github.com/Ciao1019/ArcMD/internal/editor"
)

func TestInlineSVGExportsThroughDOCXJobOptions(t *testing.T) {
	const markup = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 160"><title>流程图</title><rect width="320" height="160" fill="#2563eb"/></svg>`
	doc := editor.ImportMarkdown(markup + "\n")
	job := &docxExport{
		doc:     doc,
		source:  &document{},
		title:   "InlineSVG",
		now:     time.Now(),
		palette: docx.DefaultLightPalette(),
	}
	out, err := docx.Export(job.doc, job.buildDOCXOptions())
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatal(err)
	}
	hasDocument, hasMedia := false, false
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			hasDocument = true
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "<w:drawing") || strings.Contains(string(data), "&lt;svg") {
				t.Fatal("DOCX export rendered inline SVG as source instead of a picture")
			}
		}
		if strings.HasPrefix(f.Name, "word/media/") {
			hasMedia = true
		}
	}
	if !hasDocument || !hasMedia {
		t.Fatalf("DOCX export missing drawing or media: document=%v media=%v", hasDocument, hasMedia)
	}
}
