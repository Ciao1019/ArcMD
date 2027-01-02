package pdfdoc

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/pdf"
)

func buildSamplePDF(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "ArcMD PDF Test")

	// Page 0: A4 portrait with red top band, blue bottom band, and Unicode text.
	p0 := image.NewRGBA(image.Rect(0, 0, 200, 280))
	draw.Draw(p0, p0.Bounds(), &image.Uniform{C: color.RGBA{255, 255, 255, 255}}, image.Point{}, draw.Src)
	draw.Draw(p0, image.Rect(0, 0, 200, 40), &image.Uniform{C: color.RGBA{220, 35, 35, 255}}, image.Point{}, draw.Src)
	draw.Draw(p0, image.Rect(0, 240, 200, 280), &image.Uniform{C: color.RGBA{25, 70, 220, 255}}, image.Point{}, draw.Src)
	vp0 := w.NewVectorPage(pdf.A4Width, pdf.A4Height)
	vp0.DrawImage(p0, 0, 0, pdf.A4Width, pdf.A4Height, 0)
	vp0.DrawText("架构总览 Architecture", 60, 90, 220, 18, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{20, 20, 20, 255})
	vp0.DrawText("平滑滚动与分页预览", 60, 130, 180, 14, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{20, 20, 20, 255})
	if err := w.FinishVectorPage(vp0); err != nil {
		t.Fatalf("FinishVectorPage 0: %v", err)
	}

	// Page 1: Wide slide 800x450.
	p1 := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.Draw(p1, p1.Bounds(), &image.Uniform{C: color.RGBA{245, 250, 245, 255}}, image.Point{}, draw.Src)
	vp1 := w.NewVectorPage(800, 450)
	vp1.DrawImage(p1, 0, 0, 800, 450, 0)
	vp1.DrawText("性能基准 Benchmark", 80, 100, 200, 18, pdf.TextStyle{Family: pdf.FontSans}, [4]uint8{20, 20, 20, 255})
	if err := w.FinishVectorPage(vp1); err != nil {
		t.Fatalf("FinishVectorPage 1: %v", err)
	}

	w.SetOutlines([]pdf.OutlineItem{
		{Title: "第一章 架构总览", Page: 0, Y: 80, Level: 1},
		{Title: "1.1 分页预览", Page: 0, Y: 120, Level: 2},
		{Title: "第二章 性能基准", Page: 1, Y: 90, Level: 1},
	})
	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}
	return buf.Bytes()
}

func TestOpenRenderExtractAndSearch(t *testing.T) {
	data := buildSamplePDF(t)
	pdfPath := filepath.Join(t.TempDir(), "sample.pdf")
	if err := os.WriteFile(pdfPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	// Verify pure-Go structural parser directly as well.
	raw, err := parseRawPDF(data)
	if err != nil {
		t.Fatalf("parseRawPDF: %v", err)
	}
	if len(raw.pageInfos) != 2 {
		t.Fatalf("expected 2 pages in rawPDF, got %d", len(raw.pageInfos))
	}
	if rawTxt := raw.extractPageText(0); !strings.Contains(rawTxt, "架构总览") || !strings.Contains(rawTxt, "平滑滚动") {
		t.Fatalf("pure-Go extractPageText missed CJK text, got %q", rawTxt)
	}
	if len(raw.outlines) != 2 || raw.outlines[0].Title != "第一章 架构总览" || len(raw.outlines[0].Children) != 1 {
		t.Fatalf("unexpected raw outlines: %+v", raw.outlines)
	}

	// Open via disk path.
	doc, err := Open(pdfPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	if doc.PageCount() != 2 {
		t.Fatalf("expected 2 pages, got %d", doc.PageCount())
	}
	info0 := doc.PageInfo(0)
	if math.Abs(info0.Width-pdf.A4Width) > 1 || math.Abs(info0.Height-pdf.A4Height) > 1 {
		t.Fatalf("unexpected page 0 size: %+v", info0)
	}
	info1 := doc.PageInfo(1)
	if math.Abs(info1.Width-800) > 1 || math.Abs(info1.Height-450) > 1 {
		t.Fatalf("unexpected page 1 size: %+v", info1)
	}

	// Render page 0 upright and verify top band is red and bottom band is blue.
	img, err := doc.RenderPage(0, 400, 0)
	if err != nil {
		t.Fatalf("RenderPage(0): %v", err)
	}
	if img.Bounds().Dx() != 400 {
		t.Fatalf("expected rendered width 400, got %v", img.Bounds())
	}
	topPx := img.RGBAAt(200, 16)
	if topPx.R < 170 || topPx.G > 90 || topPx.B > 90 {
		t.Fatalf("expected red top banner (upright orientation), got top pixel %+v", topPx)
	}
	botPx := img.RGBAAt(200, img.Bounds().Dy()-16)
	if botPx.B < 170 || botPx.R > 90 {
		t.Fatalf("expected blue bottom banner, got bottom pixel %+v", botPx)
	}

	// Render page 0 rotated 90 degrees clockwise: top red band moves to right edge.
	rotImg, err := doc.RenderPage(0, 400, 90)
	if err != nil {
		t.Fatalf("RenderPage(0, rot=90): %v", err)
	}
	if rotImg.Bounds().Dx() != 400 || rotImg.Bounds().Dy() != int(math.Round(400/doc.PageInfoRotated(0, 90).Aspect())) {
		t.Fatalf("unexpected rotated page dimensions: %v", rotImg.Bounds())
	}
	rightPx := rotImg.RGBAAt(rotImg.Bounds().Dx()-12, rotImg.Bounds().Dy()/2)
	if rightPx.R < 170 || rightPx.B > 90 {
		t.Fatalf("expected rotated red band on right edge, got %+v", rightPx)
	}

	// Outlines.
	outlines := doc.Outlines()
	if len(outlines) != 2 || outlines[1].Page != 1 {
		t.Fatalf("unexpected outlines: %+v", outlines)
	}

	// Text extraction & Find.
	fullTxt := doc.PlainText(0)
	if !strings.Contains(fullTxt, "Architecture") || !strings.Contains(fullTxt, "Benchmark") {
		t.Fatalf("PlainText missing expected words: %q", fullTxt)
	}
	matches := doc.Find("benchmark")
	if len(matches) == 0 || matches[0].Page != 1 {
		t.Fatalf("expected Find('benchmark') on page 1, got %+v", matches)
	}
	m0 := doc.Find("Architecture")
	if len(m0) == 0 || m0[0].Page != 0 {
		t.Fatalf("expected Find('Architecture') on page 0, got %+v", m0)
	}
	if len(m0[0].Rects) > 0 {
		r := m0[0].Rects[0]
		if r.Y < 0 || r.Y > 0.35 || r.W <= 0 || r.H <= 0 {
			t.Fatalf("expected highlight rect near top of page 0, got %+v", r)
		}
	}

	// OpenBytes parity.
	memDoc, err := OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	defer memDoc.Close()
	if memDoc.PageCount() != 2 {
		t.Fatalf("OpenBytes PageCount = %d", memDoc.PageCount())
	}
}

func TestOpenBytesPureGo(t *testing.T) {
	doc, err := OpenBytesPureGo(buildSamplePDF(t))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	if doc.plat != nil {
		t.Fatalf("unexpected native backend %T", doc.plat)
	}
	if doc.PageCount() != 2 || !strings.Contains(doc.PageText(0), "架构总览") || !strings.Contains(doc.PageText(1), "Benchmark") {
		t.Fatalf("unexpected PDF pages: %d, %q", doc.PageCount(), doc.PlainText(0))
	}
}

func TestCardCropSelectsOnlyOnePDFColumn(t *testing.T) {
	var buf bytes.Buffer
	w := pdf.NewWriter(&buf, "columns")
	page := w.NewVectorPage(400, 300)
	ink := [4]uint8{0, 0, 0, 255}
	page.DrawText("LEFT", 30, 100, 60, 18, pdf.TextStyle{}, ink)
	page.DrawText("RIGHT", 265, 100, 60, 18, pdf.TextStyle{}, ink)
	if err := w.FinishVectorPage(page); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenBytes(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(doc.Close)
	_, positioned := doc.plat.(interface{ textInRect(int, NormRect) string })
	for _, rotation := range []int{0, 90, 180, 270} {
		area := RotateNormRect(NormRect{X: 0.51, W: 0.48, H: 1}, rotation)
		got := strings.Join(strings.Fields(doc.TextInRect(0, area, rotation)), "")
		if positioned && got != "RIGHT" || !positioned && got != "" {
			t.Errorf("right column at %d degrees yielded %q", rotation, got)
		}
	}
	if got := doc.TextInRect(0, NormRect{W: 1, H: 1}, 0); !strings.Contains(got, "LEFT") || !strings.Contains(got, "RIGHT") {
		t.Errorf("full-page quote lost text: %q", got)
	}
}

func TestInvalidAndEncryptedPDF(t *testing.T) {
	if _, err := OpenBytes([]byte("not a pdf at all")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %v", err)
	}

	encPDF := "%PDF-1.4\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n" +
		"4 0 obj\n<< /Filter /Standard /V 2 /R 3 /O <00112233445566778899AABBCCDDEEFF00112233445566778899AABBCCDDEEFF> /U <FFEEDDCCBBAA9988776655443322110000000000000000000000000000000000> /P -4 >>\nendobj\n" +
		"xref\n0 5\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n0000000184 00000 n \n" +
		"trailer\n<< /Size 5 /Root 1 0 R /Encrypt 4 0 R >>\nstartxref\n365\n%%EOF\n"
	if _, err := OpenBytesPureGo([]byte(encPDF)); !errors.Is(err, ErrEncrypted) {
		t.Fatalf("OpenBytesPureGo: expected ErrEncrypted, got %v", err)
	}
	if _, err := parseRawPDF([]byte(encPDF)); !errors.Is(err, ErrEncrypted) {
		t.Fatalf("expected ErrEncrypted from pure-Go parser, got %v", err)
	}
}

func TestConcurrentRenderSearchAndClose(t *testing.T) {
	data := buildSamplePDF(t)
	pdfPath := filepath.Join(t.TempDir(), "concurrent.pdf")
	if err := os.WriteFile(pdfPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(pdfPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for step := range 6 {
				_, _ = doc.RenderPage(step%doc.PageCount(), 320+(worker%3)*128, (step%2)*90)
				_ = doc.PageText(step % doc.PageCount())
				_ = doc.Find("Architecture")
			}
		}(g)
	}
	// Concurrently close partway through worker execution to verify zero use-after-free or pool mismatch.
	doc.Close()
	wg.Wait()
}

type stubPartialPlatformDoc struct{ pages int }

func (s *stubPartialPlatformDoc) PageCount() int                { return s.pages }
func (s *stubPartialPlatformDoc) PageInfo(int) (PageInfo, bool) { return PageInfo{}, false }
func (s *stubPartialPlatformDoc) RenderPage(int, int, int, int) (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 10, 10)), nil
}
func (s *stubPartialPlatformDoc) PageText(int) (string, bool)     { return "", false }
func (s *stubPartialPlatformDoc) Outlines() ([]OutlineItem, bool) { return nil, false }
func (s *stubPartialPlatformDoc) Find(string) ([]Match, bool)     { return nil, false }
func (s *stubPartialPlatformDoc) Close()                          {}

func TestOpenFallbackPageInfoAndOutlines(t *testing.T) {
	data := buildSamplePDF(t)
	pdfPath := filepath.Join(t.TempDir(), "fallback.pdf")
	if err := os.WriteFile(pdfPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := openFileDoc(pdfPath, func(string) (platformDoc, error) {
		return &stubPartialPlatformDoc{pages: 2}, nil
	})
	if err != nil {
		t.Fatalf("openFileDoc: %v", err)
	}
	defer doc.Close()

	info1 := doc.PageInfo(1)
	if math.Abs(info1.Width-800) > 1 || math.Abs(info1.Height-450) > 1 {
		t.Fatalf("expected fallback page 1 size 800x450, got %+v", info1)
	}
	outlines := doc.Outlines()
	if len(outlines) != 2 || outlines[0].Title != "第一章 架构总览" || len(outlines[0].Children) != 1 || outlines[1].Page != 1 {
		t.Fatalf("expected fallback outlines, got %+v", outlines)
	}
}

func TestCorruptedAndTruncatedPDFsOpenAndOpenBytes(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{
			name: "empty",
			data: nil,
			want: ErrInvalid,
		},
		{
			name: "truncated-header-only",
			data: []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n"),
			want: ErrInvalid,
		},
		{
			name: "zero-pages",
			data: []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\nxref\n0 3\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \ntrailer\n<< /Size 3 /Root 1 0 R >>\nstartxref\n112\n%%EOF\n"),
			want: ErrInvalid,
		},
		{
			name: "xrefstm-self-cycle",
			data: []byte("%PDF-1.4\nxref\n0 1\n0000000000 65535 f \ntrailer\n<< /Size 1 /XRefStm 9 >>\nstartxref\n9\n%%EOF\n"),
			want: ErrInvalid,
		},
		{
			name: "encrypted",
			data: []byte("%PDF-1.4\n" +
				"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
				"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
				"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>\nendobj\n" +
				"4 0 obj\n<< /Filter /Standard /V 2 /R 3 /O <00112233445566778899AABBCCDDEEFF00112233445566778899AABBCCDDEEFF> /U <FFEEDDCCBBAA9988776655443322110000000000000000000000000000000000> /P -4 >>\nendobj\n" +
				"xref\n0 5\n0000000000 65535 f \n0000000009 00000 n \n0000000058 00000 n \n0000000115 00000 n \n0000000184 00000 n \n" +
				"trailer\n<< /Size 5 /Root 1 0 R /Encrypt 4 0 R >>\nstartxref\n365\n%%EOF\n"),
			want: ErrEncrypted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			docB, errB := OpenBytes(tc.data)
			if docB != nil {
				docB.Close()
			}
			if !errors.Is(errB, tc.want) {
				t.Fatalf("OpenBytes(%s): got err %v, want %v", tc.name, errB, tc.want)
			}

			p := filepath.Join(dir, tc.name+".pdf")
			if err := os.WriteFile(p, tc.data, 0o644); err != nil {
				t.Fatal(err)
			}
			docF, errF := Open(p)
			if docF != nil {
				docF.Close()
			}
			if !errors.Is(errF, tc.want) {
				t.Fatalf("Open(%s): got err %v, want %v", tc.name, errF, tc.want)
			}
		})
	}

	// Guard against typed-nil platformDoc implementations from any OS backend.
	validPath := filepath.Join(dir, "valid.pdf")
	if err := os.WriteFile(validPath, buildSamplePDF(t), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := openFileDoc(validPath, func(string) (platformDoc, error) {
		var typedNil *stubPartialPlatformDoc
		return typedNil, ErrInvalid
	})
	if err != nil {
		t.Fatalf("openFileDoc with typed-nil platformDoc should fall back to pure-Go, got err %v", err)
	}
	doc.Close()

	doc2, err2 := openFileDoc(validPath, func(string) (platformDoc, error) {
		var typedNil *stubPartialPlatformDoc
		return typedNil, nil
	})
	if err2 != nil {
		t.Fatalf("openFileDoc with (typed-nil, nil) should fall back to pure-Go, got err %v", err2)
	}
	doc2.Close()
}

func TestMalformedContentStreamAndCMapDelimitersTerminate(t *testing.T) {
	cm := &fontCMap{entries: map[uint32]string{}}
	parseToUnicodeCMap([]byte(") ] > { } beginbfchar <0041> <00480069> endbfchar ) ] >"), cm)
	if got := cm.entries[0x0041]; got != "Hi" {
		t.Fatalf("expected CMap entry 'Hi', got %q", got)
	}

	pdfBytes := []byte("%PDF-1.4\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n" +
		"4 0 obj\n<< /Length 44 >>\nstream\nBT ) ] > { } /F1 12 Tf (Hello Safe) Tj } ] ET\nendstream\nendobj\n" +
		"trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	raw, err := parseRawPDF(pdfBytes)
	if err != nil {
		t.Fatalf("parseRawPDF: %v", err)
	}
	txt := raw.extractPageText(0)
	if !strings.Contains(txt, "Hello Safe") {
		t.Fatalf("expected 'Hello Safe' despite stray delimiters, got %q", txt)
	}
}

type stubFailingRenderPlatformDoc struct{ stubPartialPlatformDoc }

func (s *stubFailingRenderPlatformDoc) RenderPage(int, int, int, int) (*image.RGBA, error) {
	return nil, ErrInvalid
}

func TestPreviewPageNativeAndText(t *testing.T) {
	data := buildSamplePDF(t)
	for _, tc := range []struct {
		name      string
		backend   platformDoc
		wantImage bool
	}{
		{"native", &stubPartialPlatformDoc{pages: 2}, true},
		{"failed", &stubFailingRenderPlatformDoc{stubPartialPlatformDoc{pages: 2}}, false},
		{"missing", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := OpenBytesPureGo(data)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			d.plat = tc.backend
			p, err := d.PreviewPage(0, 400, 0)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantImage {
				if p.Image == nil || p.Image.Bounds().Dx() != 10 || p.Text != "" || len(d.pageTexts) != 0 {
					t.Fatal("已渲染的原图不应重排或提取文字")
				}
			} else if p.Image != nil || !strings.Contains(p.Text, "架构总览") {
				t.Fatalf("降级预览应返回文字，得到 %q", p.Text)
			}
			if _, err := d.PreviewPage(-1, 400, 0); !errors.Is(err, ErrInvalid) {
				t.Fatal("越界页不应降级")
			}
		})
	}
}

// scanPDF returns a PDF of one 200 by 280 page that content draws, with attrs
// in its dictionary. Its resources are those of a whole document, as some
// writers share them among the pages: /Scan is this page, red above blue, and
// /Next another one, in green.
func scanPDF(t *testing.T, attrs, content string) []byte {
	t.Helper()
	picture := func(top, bottom color.RGBA) string {
		img := image.NewRGBA(image.Rect(0, 0, 100, 140))
		draw.Draw(img, img.Bounds(), image.NewUniform(top), image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(0, 70, 100, 140), image.NewUniform(bottom), image.Point{}, draw.Src)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, nil); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	red, green, blue := color.RGBA{220, 30, 30, 255}, color.RGBA{30, 160, 60, 255}, color.RGBA{30, 60, 220, 255}
	const jpg = "/Type /XObject /Subtype /Image /Width 100 /Height 140 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode"

	buf := bytes.NewBufferString("%PDF-1.4\n")
	for i, obj := range [][2]string{
		{"/Type /Catalog /Pages 2 0 R"},
		{"/Type /Pages /Kids [3 0 R] /Count 1"},
		{"/Type /Page /Parent 2 0 R /MediaBox [0 0 200 280] /Contents 4 0 R /Resources << /XObject << /Scan 5 0 R /Next 6 0 R /Layer 7 0 R /Text 8 0 R >> >> " + attrs},
		{"", content},
		{jpg, picture(red, blue)},
		{jpg, picture(green, green)},
		{jpg + " /SMask 6 0 R", picture(red, blue)},
		{"/Type /XObject /Subtype /Form /BBox [0 0 200 280]", "BT /F1 12 Tf 20 200 Td (In a form) Tj ET"},
	} {
		fmt.Fprintf(buf, "%d 0 obj\n<< %s", i+1, obj[0])
		if obj[1] != "" {
			fmt.Fprintf(buf, " /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(obj[1]), obj[1])
		} else {
			buf.WriteString(" >>\nendobj\n")
		}
	}
	buf.WriteString("trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	return buf.Bytes()
}

func TestPreviewPageShowsScan(t *testing.T) {
	const (
		scan   = "q 200 0 0 280 0 0 cm /Scan Do Q\n"
		text   = "BT /F1 12 Tf 20 200 Td (Some words) Tj ET\n"
		hidden = "q BT 3 Tr /F1 12 Tf 20 200 Td (Recognized) Tj ET Q\n"
	)
	for _, tc := range []struct {
		name, attrs, content string
		rotate               int
		want                 string // where the page's top is, or nothing for a page that is not a scan
	}{
		{name: "picture", content: scan, want: "top"},
		{name: "scaled twice", content: "q 2 0 0 2 0 0 cm q 100 0 0 140 0 0 cm /Scan Do Q Q", want: "top"},
		{name: "drawn downwards", content: "1 0 0 -1 0 280 cm q 200 0 0 -280 0 280 cm /Scan Do Q", want: "top"},
		{name: "turned by the page", attrs: "/Rotate 90", content: scan, want: "right"},
		{name: "turned by the reader", content: scan, rotate: 270, want: "left"},
		{name: "turned by both", attrs: "/Rotate 90", content: scan, rotate: 90, want: "bottom"},
		{name: "recognized text over it", content: scan + hidden, want: "top"},
		{name: "recognized text under it", content: text + scan, want: "top"},
		{name: "recognized text in a form under it", content: "/Text Do\n" + scan, want: "top"},
		{name: "blank text over it", content: scan + "BT /F1 12 Tf ( ) Tj ET", want: "top"},
		{name: "mark of a scanning app", content: scan + "q 40 0 0 10 150 5 cm /Next Do Q BT 4 0 0 4 100 8 Tm /F1 1 Tf (Scanned with an app) Tj ET", want: "top"},
		{name: "header in a form", content: scan + "/Text Do", want: "top"},

		{name: "text over it", content: scan + text},
		{name: "text after recognized text", content: scan + hidden + text},
		{name: "large text over it", content: scan + "q 4 0 0 4 0 0 cm BT 4 0 0 4 10 40 Tm /F1 1 Tf (Title) Tj ET Q"},
		{name: "small picture", content: "q 60 0 0 84 0 0 cm /Scan Do Q"},
		{name: "two pictures", content: "q 200 0 0 140 0 140 cm /Scan Do Q q 200 0 0 140 0 0 cm /Next Do Q"},
		{name: "picture over it", content: scan + "q 100 0 0 140 0 0 cm /Next Do Q"},
		{name: "turned picture", content: "q 0 280 -200 0 200 0 cm /Scan Do Q"},
		{name: "turned picture over it", content: scan + "q 0 140 -100 0 100 0 cm /Next Do Q"},
		{name: "one layer of several", content: "q 200 0 0 280 0 0 cm /Layer Do Q"},
		{name: "no picture", content: text},
	} {
		for backend, plat := range map[string]platformDoc{"missing": nil, "failed": &stubFailingRenderPlatformDoc{stubPartialPlatformDoc{pages: 1}}} {
			t.Run(tc.name+"/"+backend, func(t *testing.T) {
				d, err := OpenBytesPureGo(scanPDF(t, tc.attrs, tc.content))
				if err != nil {
					t.Fatal(err)
				}
				defer d.Close()
				d.plat = plat
				p, err := d.PreviewPage(0, 200, tc.rotate)
				if err != nil {
					t.Fatal(err)
				}
				if p.Image == nil || tc.want == "" {
					if p.Image != nil || tc.want != "" {
						t.Fatalf("picture %v with text %q, want the page's top at %q", p.Image != nil, p.Text, tc.want)
					}
					return
				}
				w, h := p.Image.Bounds().Dx(), p.Image.Bounds().Dy()
				if info := d.PageInfoRotated(0, tc.rotate); w != 200 || h != int(math.Round(200/info.Aspect())) {
					t.Fatalf("picture is %d by %d for a page of %+v", w, h, info)
				}
				for side, at := range map[string]image.Point{"top": {w / 2, 9}, "right": {w - 9, h / 2}, "bottom": {w / 2, h - 9}, "left": {9, h / 2}} {
					if c := p.Image.RGBAAt(at.X, at.Y); (c.R > 150 && c.B < 90) != (side == tc.want) && side == tc.want {
						t.Errorf("the page's top is not at the %s: %v", side, c)
					}
				}
			})
		}
	}

	// A scan can still be searched by the text recognized in it.
	d, err := OpenBytesPureGo(scanPDF(t, "", scan+hidden))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if len(d.Find("recognized")) != 1 {
		t.Fatalf("recognized text was not found in %q", d.PageText(0))
	}
}

func TestRenderPageFallbackRotation(t *testing.T) {
	data := buildSamplePDF(t)
	for _, tc := range []struct {
		name    string
		backend platformDoc
	}{
		{"missing", nil},
		{"failed", &stubFailingRenderPlatformDoc{stubPartialPlatformDoc{pages: 2}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := OpenBytesPureGo(data)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			d.plat = tc.backend
			for _, angle := range []int{90, 180, 270} {
				img, err := d.RenderPage(0, 400, angle)
				if err != nil {
					t.Fatal(err)
				}
				w, h := img.Bounds().Dx(), img.Bounds().Dy()
				if w != 400 || h != int(math.Round(400/d.PageInfoRotated(0, angle).Aspect())) {
					t.Fatalf("%d°: unexpected dimensions %v", angle, img.Bounds())
				}
				// The source has red at the top and blue at the bottom.
				red, blue := img.RGBAAt(w-12, h/2), img.RGBAAt(12, h/2)
				switch angle {
				case 180:
					red, blue = img.RGBAAt(w/2, h-12), img.RGBAAt(w/2, 12)
				case 270:
					red, blue = blue, red
				}
				if red.R < 170 || red.B > 90 || blue.B < 170 || blue.R > 90 {
					t.Fatalf("%d°: expected red and blue bands, got %v and %v", angle, red, blue)
				}
			}
		})
	}
}

func TestConcurrentPureGoFallbackExtractAndRender(t *testing.T) {
	data := buildSamplePDF(t)
	pdfPath := filepath.Join(t.TempDir(), "purego-concurrent.pdf")
	if err := os.WriteFile(pdfPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := openFileDoc(pdfPath, func(string) (platformDoc, error) {
		return &stubFailingRenderPlatformDoc{stubPartialPlatformDoc{pages: 2}}, nil
	})
	if err != nil {
		t.Fatalf("openFileDoc: %v", err)
	}
	defer doc.Close()

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for step := range 6 {
				p := (worker + step) % doc.PageCount()
				_, _ = doc.RenderPage(p, 240, 0)
				_ = doc.PageText(p)
				_ = doc.Find("Architecture")
			}
		}(g)
	}
	wg.Wait()
}
