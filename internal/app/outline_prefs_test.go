package app

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestGeneratedChaptersReopenInHeadingOutline(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1280, 820)
	const file = "Recovered.md"
	const source = "# Page\n\n<!-- arcmd:chapter {\"id\":\"a\",\"level\":1,\"title\":\"First\"} -->\n\n__Body__\n\n<!-- arcmd:chapter {\"id\":\"b\",\"level\":2,\"title\":\"Second\"} -->\n\nLast paragraph\n"
	if err := vault.Write(root(a), file, source); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open(file)
	a.setOutline(true)
	settle(tt)
	for _, title := range []string{"First", "Second"} {
		if err := tt.Click("跳到 " + title); err != nil {
			t.Fatalf("ordinary heading navigation: %v", err)
		}
	}
	settle(tt)
	if raw, err := vault.Read(root(a), file); err != nil || raw != source || a.doc.dirty() {
		t.Fatalf("opening or navigating changed the saved document: %q, %v", raw, err)
	}
	if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
		savePNG(t, filepath.Join(dir, "recovered-heading-outline.png"), tt)
	}
	ed := a.doc.ed
	last := ed.Doc.Blocks[len(ed.Doc.Blocks)-1]
	caretOn(a, last.ID)
	ed.ReplaceText(nil, "Edited ")
	if !a.flush() {
		t.Fatal("failed to save the edited document")
	}
	raw, err := vault.Read(root(a), file)
	const want = "# Page\n\n## First\n\n__Body__\n\n### Second\n\nEdited Last paragraph\n"
	if err != nil || raw != want {
		t.Fatalf("saved Markdown: %q, %v", raw, err)
	}
	for _, cmd := range a.actions() {
		if strings.HasPrefix(cmd.title, "章节：") {
			t.Errorf("retired command still available: %q", cmd.title)
		}
	}
}

func TestOutlineStaysVisibleWhileTyping(t *testing.T) {
	for _, tc := range []struct {
		name     string
		block    int
		bookmark bool
		rowLabel string
	}{
		{"paragraph", 2, false, ""},
		{"bookmarked paragraph", 2, true, "跳到书签 "},
		{"heading", 1, false, "跳到 "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			if err := vault.Write(root(a), "Notes.md", "# Notes\n\n## First\n\nBody\n\n## Second"); err != nil {
				t.Fatal(err)
			}
			a.refreshTree()
			a.open("Notes.md")
			focusDocument(a, tt)
			caretOn(a, a.doc.ed.Doc.Blocks[tc.block].ID)
			if tc.bookmark {
				tt.Key(ui.Cmd, ui.KeyD)
			}
			settle(tt)

			row, ok := tt.Find("跳到 Second")
			if !ok {
				t.Fatal("missing unchanged outline row")
			}
			before := tt.Image()
			bounds := image.Rect(int(row.X), int(row.Y), int(row.X+row.W), int(row.Y+row.H))
			original := a.doc.ed.Doc.Blocks[tc.block].Text()
			typed := ""
			for _, ch := range []string{"x", "y"} {
				tt.Type(ch)
				// Type paints the first frame after the edit. A panel fading
				// back in can still have every row in the accessibility tree.
				frame := tt.Image()
				for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
					for x := bounds.Min.X; x < bounds.Max.X; x++ {
						if frame.RGBAAt(x, y) != before.RGBAAt(x, y) {
							t.Fatalf("unchanged outline row flickered after typing %q at pixel (%d, %d)", ch, x, y)
						}
					}
				}
				typed += ch
				want := typed + original
				if got := a.doc.ed.Doc.Blocks[tc.block].Text(); got != want {
					t.Fatalf("edited block = %q, want %q", got, want)
				}
				if tc.rowLabel != "" {
					if _, ok := tt.Find(tc.rowLabel + want); !ok {
						t.Fatalf("outline missing updated entry %q", want)
					}
				}
			}
		})
	}
}

func TestOutlineAppearanceSettingsAndPalette(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1360, 860)
	md := "# 页面标题\n\n正文段落。\n\n## 第一章\n\n内容一。\n\n### 第一节\n\n内容二。\n"
	if err := vault.Write(root(a), "OutlineTest.md", md); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("OutlineTest.md")
	settle(tt)

	rowOf := func() (float32, float32) {
		t.Helper()
		r, ok := tt.Find("跳到 第一章")
		if !ok {
			t.Fatal("outline row not found")
		}
		return r.X, r.H
	}
	docX := func() float32 {
		t.Helper()
		r, ok := tt.Find("文档")
		if !ok {
			t.Fatal("document surface not found")
		}
		return r.X
	}

	leftX, stdH := rowOf()
	if stdH != 28 || leftX >= docX() {
		t.Fatalf("expected default standard left outline: rowX=%v docX=%v rowH=%v", leftX, docX(), stdH)
	}

	// Drag resize outline narrower on the editor card.
	div, ok := tt.Find("调整目录宽度")
	if !ok {
		t.Fatal("outline resize handle not found")
	}
	cx, cy := div.X+div.W/2, div.Y+div.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.MoveTo(ui.Point{X: cx - 48, Y: cy})
	tt.Release(ui.Point{X: cx - 48, Y: cy})
	tt.Frame()
	if a.prefs.OutlineWidth != 200 {
		t.Fatalf("expected dragged outlineWidth 200, got %v", a.prefs.OutlineWidth)
	}

	// Switch outline row height and position in Settings -> Appearance.
	a.openSettings(tabAppearance)
	tt.Frame()
	scrollSettingsTo(t, tt, "目录位置")
	clickSegmentInRow := func(rowLabel, segLabel string) {
		t.Helper()
		lbl, ok := tt.Find(rowLabel)
		if !ok {
			t.Fatalf("settings row %q not found", rowLabel)
		}
		for _, info := range tt.AccessAll() {
			if info.Name == segLabel && info.Bounds.Y+info.Bounds.H > lbl.Y-8 && info.Bounds.Y < lbl.Y+lbl.H+8 {
				tt.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
				tt.Frame()
				return
			}
		}
		t.Fatalf("segment %q on row %q not found", segLabel, rowLabel)
	}
	clickSegmentInRow("目录行高", "紧凑")
	if a.prefs.OutlineDensity != "compact" {
		t.Fatalf("expected compact outlineDensity, got %q", a.prefs.OutlineDensity)
	}
	clickSegmentInRow("目录位置", "右侧")
	if !a.prefs.OutlineOnRight() {
		t.Fatalf("expected right outlinePosition, got %q", a.prefs.OutlinePosition)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	rightX, compactH := rowOf()
	docRight, ok := tt.Find("文档")
	if !ok {
		t.Fatal("document surface not found after moving outline right")
	}
	if compactH != 24 || rightX <= docRight.X {
		t.Fatalf("expected compact right outline: rowX=%v docX=%v rowH=%v", rightX, docRight.X, compactH)
	}
	divRight, ok := tt.Find("调整目录宽度")
	if !ok {
		t.Fatal("outline resize handle not found after moving outline right")
	}
	if math.Abs(float64(divRight.X-(docRight.X+docRight.W))) > 1 {
		t.Fatalf("expected resize handle at right outline inner edge (%v), got %+v", docRight.X+docRight.W, divRight)
	}

	// Command palette toggles side and resets custom width.
	a.openPalette()
	tt.Frame()
	tt.Type("恢复默认宽度")
	tt.Frame()
	if err := tt.Click("目录：恢复默认宽度"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.OutlineWidth != 0 || a.prefs.EffectiveOutlineWidth() != prefs.DefaultOutlineWidth {
		t.Fatalf("palette did not reset outline width: %v", a.prefs.OutlineWidth)
	}

	// Reset appearance restores all outline settings to defaults.
	a.prefs.OutlineWidth = 188
	a.openSettings(tabAppearance)
	tt.Frame()
	scrollSettingsTo(t, tt, "恢复默认外观")
	if err := tt.Click("恢复默认外观"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.OutlineDensity != "" || a.prefs.OutlinePosition != "" || a.prefs.OutlineWidth != 0 {
		t.Fatalf("reset appearance did not clear outline prefs: %+v", a.prefs)
	}
}

func TestOutlineResizeHandleCachedDocAndBottomPanel(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1360, 860)
	mdA := "# 文档甲\n\n## 第一节\n\n正文甲。\n\n## 第二节\n\n内容甲。\n"
	mdB := "# 文档乙\n\n## 第一节\n\n正文乙。\n"
	if err := vault.Write(root(a), "DocA.md", mdA); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "DocB.md", mdB); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()

	sp := a.state.ActiveSpace()
	a.open("DocA.md")
	settle(tt)
	a.togglePin(sp, "DocA.md")
	settle(tt)
	edA := a.doc.ed

	assertNear := func(name string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > 1 {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	}
	findDocAndHandle := func() (ui.Rect, ui.Rect) {
		t.Helper()
		docR, ok := tt.Find("文档")
		if !ok {
			t.Fatal("document surface not found")
		}
		divR, ok := tt.Find("调整目录宽度")
		if !ok {
			t.Fatal("outline resize handle not found")
		}
		return docR, divR
	}

	// DocA opens with a left-side outline handle flush against the document's left edge.
	docR, divR := findDocAndHandle()
	assertNear("left handle right edge", divR.X+divR.W, docR.X)

	// Switch to DocB while DocA stays cached in openDocs, then move outline to right.
	a.open("DocB.md")
	settle(tt)
	if a.openDocs[place{sp.ID, "DocA.md"}] == nil {
		t.Fatal("expected pinned DocA.md to remain cached in openDocs")
	}

	a.openPalette()
	tt.Frame()
	tt.Type("目录：移到右侧")
	tt.Frame()
	if err := tt.Click("目录：移到右侧"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.prefs.OutlineOnRight() {
		t.Fatalf("expected palette command to move outline right, got %q", a.prefs.OutlinePosition)
	}

	// Returning to cached DocA must place the resize handle on the right outline's inner edge.
	a.open("DocA.md")
	settle(tt)
	if a.doc.ed != edA {
		t.Fatal("expected returning to pinned DocA.md to reuse cached editor")
	}
	docR, divR = findDocAndHandle()
	assertNear("cached doc right handle X", divR.X, docR.X+docR.W)

	// Drag resize and double-click reset work on the returned cached document.
	cx, cy := divR.X+divR.W/2, divR.Y+divR.H/2
	tt.MoveTo(ui.Point{X: cx, Y: cy})
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.MoveTo(ui.Point{X: cx + 48, Y: cy})
	tt.Release(ui.Point{X: cx + 48, Y: cy})
	tt.Frame()
	if a.prefs.OutlineWidth != 200 {
		t.Fatalf("cached doc right drag outlineWidth = %v, want 200", a.prefs.OutlineWidth)
	}
	_, divR = findDocAndHandle()
	cx, cy = divR.X+divR.W/2, divR.Y+divR.H/2
	tt.ClickCount(ui.Point{X: cx, Y: cy}, 2)
	tt.Frame()
	if a.prefs.OutlineWidth != 0 || a.prefs.EffectiveOutlineWidth() != prefs.DefaultOutlineWidth {
		t.Fatalf("cached doc double-click did not reset outlineWidth: %v", a.prefs.OutlineWidth)
	}

	// Opening and closing the bottom Git panel shrinks and restores the handle height with the editor viewport.
	docBefore, divBefore := findDocAndHandle()
	assertNear("handle height matches short-doc viewport before Git panel", divBefore.H, docBefore.H)

	a.prefs.PanelPlace = prefs.PanelBottom
	a.openGitPanel()
	settleGit(tt)
	_, divWithGit := findDocAndHandle()
	if a.lowerPanelShown < 80 {
		t.Fatalf("expected bottom Git panel to take height, got lowerPanelShown=%v", a.lowerPanelShown)
	}
	assertNear("handle height shrinks by bottom Git panel height", divBefore.H-divWithGit.H, a.lowerPanelShown)

	a.toggleGitPanel()
	settleGit(tt)
	docAfter, divAfter := findDocAndHandle()
	assertNear("handle height restores after closing bottom Git panel", divAfter.H, divBefore.H)
	assertNear("handle height matches viewport after closing bottom Git panel", divAfter.H, docAfter.H)
}

func TestOutlineLayoutSnapshots(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render outline layout snapshots")
	for _, tc := range []struct {
		name     string
		density  string
		position string
		width    float32
		settings bool
	}{
		{name: "outline-compact-narrow", density: "compact", width: 190},
		{name: "outline-right", density: "", position: "right", width: 248},
		{name: "outline-settings-appearance", density: "compact", position: "right", settings: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			if err := vault.Write(root(a), "Writing.md", writingSample); err != nil {
				t.Fatal(err)
			}
			a.prefs.OutlineDensity = tc.density
			a.prefs.OutlinePosition = tc.position
			a.prefs.OutlineWidth = tc.width
			a.refreshTree()
			a.open("Writing.md")
			tt.Resize(1280, 880)
			tt.Frame()
			if tc.settings {
				a.openSettings(tabAppearance)
				tt.Frame()
				scrollSettingsTo(t, tt, "目录位置")
			}
			f, err := os.Create(filepath.Join(dir, tc.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
