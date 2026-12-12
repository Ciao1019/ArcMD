package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
)

func TestPDFRemembersZoomAndFitModeAcrossSwitchAndRestart(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "lecture.pdf"), buildRichSamplePDF(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Other.md", "# Other\n\nBody\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	// 1. Stay on page 0 (top), only change zoom to 145% (free zoom).
	a.open("lecture.pdf")
	tt.Frame()
	a.doc.pdf.SetZoom(1.45)
	tt.Frame()

	// Switch away and back; zoom must survive even on page 0.
	a.open("Other.md")
	tt.Frame()
	a.open("lecture.pdf")
	tt.Frame()

	zoom, fit := a.doc.pdf.ViewState()
	if fit != editor.PDFFreeZoom || math.Abs(float64(zoom-1.45)) > 0.005 {
		t.Fatalf("after switch back: zoom=%v fit=%v; want 1.45 / PDFFreeZoom", zoom, fit)
	}

	// 2. Also navigate to page 1 and check reopenPDF + reload preserve zoom & page.
	a.doc.pdf.GoToPage(1, true)
	tt.Frame()
	a.doc.reopenPDF()
	tt.Frame()
	zoom, fit = a.doc.pdf.ViewState()
	page, _ := a.doc.pdf.Position()
	if fit != editor.PDFFreeZoom || math.Abs(float64(zoom-1.45)) > 0.005 || page != 1 {
		t.Fatalf("after reopenPDF: page=%d zoom=%v fit=%v", page, zoom, fit)
	}

	a.reload()
	tt.Frame()
	zoom, fit = a.doc.pdf.ViewState()
	page, _ = a.doc.pdf.Position()
	if fit != editor.PDFFreeZoom || math.Abs(float64(zoom-1.45)) > 0.005 || page != 1 {
		t.Fatalf("after reload: page=%d zoom=%v fit=%v", page, zoom, fit)
	}

	// 3. Flush and restart App; both page and zoom must restore from disk.
	a.flushReadingPositions()
	reloaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.open("lecture.pdf")
	zoom, fit = reloaded.doc.pdf.ViewState()
	page, _ = reloaded.doc.pdf.Position()
	if fit != editor.PDFFreeZoom || math.Abs(float64(zoom-1.45)) > 0.005 || page != 1 {
		t.Fatalf("after restart: page=%d zoom=%v fit=%v; want page=1 zoom=1.45 PDFFreeZoom", page, zoom, fit)
	}

	// 4. FitPage mode on page 0 also persists across restart.
	reloaded.doc.pdf.GoToPage(0, true)
	reloaded.doc.pdf.FitMode = editor.PDFFitPage
	reloaded.doc.pdf.Zoom = 1.0
	reloaded.flushReadingPositions()

	reloaded2, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded2.open("lecture.pdf")
	_, fit2 := reloaded2.doc.pdf.ViewState()
	if fit2 != editor.PDFFitPage {
		t.Fatalf("after restart with FitPage: fit=%v; want PDFFitPage", fit2)
	}
}

func TestMarkdownPerDocumentZoomRestoredAcrossSwitchAndRestart(t *testing.T) {
	a, tt := newTestApp(t)
	if err := vault.Write(root(a), "Wide.md", "# Wide\n\nContent A\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Reading.md", "# Reading\n\nContent B\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	a.open("Wide.md")
	tt.Frame()
	a.setPageZoom(0.8)

	a.open("Reading.md")
	tt.Frame()
	a.setPageZoom(1.4)

	// Switching back to Wide.md restores 80%, then back to Reading.md restores 140%.
	a.open("Wide.md")
	tt.Frame()
	if math.Abs(float64(a.pageZoom()-0.8)) > 0.005 {
		t.Fatalf("switching back to Wide.md zoom=%v; want 0.8", a.pageZoom())
	}
	a.open("Reading.md")
	tt.Frame()
	if math.Abs(float64(a.pageZoom()-1.4)) > 0.005 {
		t.Fatalf("switching back to Reading.md zoom=%v; want 1.4", a.pageZoom())
	}

	// Persists across restart.
	a.flushReadingPositions()
	reloaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.open("Wide.md")
	if math.Abs(float64(reloaded.pageZoom()-0.8)) > 0.005 {
		t.Fatalf("restarted Wide.md zoom=%v; want 0.8", reloaded.pageZoom())
	}
	reloaded.open("Reading.md")
	if math.Abs(float64(reloaded.pageZoom()-1.4)) > 0.005 {
		t.Fatalf("restarted Reading.md zoom=%v; want 1.4", reloaded.pageZoom())
	}
}

func TestWhiteboardRemembersViewportZoomAcrossSwitchAndRestart(t *testing.T) {
	a, tt := newTestApp(t)
	scene := whiteboard.NewScene()
	svg, err := whiteboard.ExportEmbeddedSVG(scene, whiteboardSVGPalette(pageStyle(false).Whiteboard))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.CreateFile(root(a), "", "Canvas", vault.ExtWhiteboard, svg); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Note.md", "# Note\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	boardRel := "Canvas" + vault.ExtWhiteboard
	a.open(boardRel)
	tt.Frame()
	if !a.doc.isWhiteboard() {
		t.Fatalf("expected whiteboard document, got %+v", a.doc)
	}
	a.doc.board.RestoreViewport(120, -45, 1.6)

	a.open("Note.md")
	tt.Frame()
	a.flushReadingPositions()

	reloaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.open(boardRel)
	panX, panY, zoom, custom := reloaded.doc.board.Viewport()
	if !custom || math.Abs(float64(zoom-1.6)) > 0.005 || math.Abs(float64(panX-120)) > 1 || math.Abs(float64(panY+45)) > 1 {
		t.Fatalf("restored whiteboard viewport = (%v, %v, %v, custom=%v); want (120, -45, 1.6, true)", panX, panY, zoom, custom)
	}

	// Out-of-range zoom values clamp to the interactive upper bound (4.0).
	reloaded.doc.board.RestoreViewport(10, 20, 7.5)
	_, _, clampedZ, _ := reloaded.doc.board.Viewport()
	if math.Abs(float64(clampedZ-4.0)) > 0.005 {
		t.Fatalf("expected whiteboard zoom 7.5 to clamp to 4.0, got %v", clampedZ)
	}
}

func TestMarkdownExplicit100PercentZoomReloadAndSplitIsolation(t *testing.T) {
	a, tt := newTestApp(t)
	if err := vault.Write(root(a), "DocA.md", "# A\n\nBody A\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "DocB.md", "# B\n\nBody B\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	// 1. A=150%, B explicitly reset to 100%, return to A (150%), then back to B (must stay 100%).
	a.open("DocA.md")
	tt.Frame()
	a.setPageZoom(1.5)

	a.open("DocB.md")
	tt.Frame()
	a.resetPageZoom()

	a.open("DocA.md")
	tt.Frame()
	if math.Abs(float64(a.pageZoom()-1.5)) > 0.005 {
		t.Fatalf("DocA zoom = %v; want 1.5", a.pageZoom())
	}

	// Reload DocA and verify per-document zoom survives reload + switch + restart.
	a.reload()
	tt.Frame()
	if math.Abs(float64(a.pageZoom()-1.5)) > 0.005 {
		t.Fatalf("DocA zoom after reload = %v; want 1.5", a.pageZoom())
	}

	a.open("DocB.md")
	tt.Frame()
	if math.Abs(float64(a.pageZoom()-1.0)) > 0.005 {
		t.Fatalf("DocB explicitly reset to 100%% was polluted to %v", a.pageZoom())
	}

	// Split panes evaluate each document's own zoom independently.
	docA := a.openDoc(a.state.ActiveSpace(), "DocA.md", "# A\n\nBody A\n", false)
	a.restoreReadingPosition(docA)
	docB := a.openDoc(a.state.ActiveSpace(), "DocB.md", "# B\n\nBody B\n", false)
	a.restoreReadingPosition(docB)
	if math.Abs(float64(a.pageZoomFor(docA)-1.5)) > 0.005 || math.Abs(float64(a.pageZoomFor(docB)-1.0)) > 0.005 {
		t.Fatalf("split docs zoom = (A:%v, B:%v); want (1.5, 1.0)", a.pageZoomFor(docA), a.pageZoomFor(docB))
	}

	// Restart persistence verifies both 150% and explicit 100% survive reload.
	a.flushReadingPositions()
	reloaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	reloaded.open("DocA.md")
	if math.Abs(float64(reloaded.pageZoom()-1.5)) > 0.005 {
		t.Fatalf("reloaded DocA zoom = %v; want 1.5", reloaded.pageZoom())
	}
	reloaded.open("DocB.md")
	if math.Abs(float64(reloaded.pageZoom()-1.0)) > 0.005 {
		t.Fatalf("reloaded DocB zoom = %v; want 1.0", reloaded.pageZoom())
	}
}
