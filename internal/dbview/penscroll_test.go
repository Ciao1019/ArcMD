package dbview_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/dbview"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGalleryPenScrollAndClickSuppression(t *testing.T) {
	st := buildTestStore(t)
	for i := 1; i <= 18; i++ {
		if _, err := st.CreateRecord(fmt.Sprintf("Gallery Card %02d", i), nil, ""); err != nil {
			t.Fatalf("CreateRecord %d: %v", i, err)
		}
	}
	galCfg := dbview.NewViewConfig(database.ViewGallery, "画廊", st.Database())
	galCfg.Gallery = &database.GalleryViewConfig{CardSize: "medium", CoverSource: "none"}
	if err := st.AddView(galCfg, true); err != nil {
		t.Fatalf("AddView: %v", err)
	}

	state := dbview.NewState(st)
	var opened []string
	opts := dbview.Options{
		PenScroll: true,
		Now:       time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC),
		OnOpenRecord: func(rec *database.Record, mode string) {
			if rec != nil {
				opened = append(opened, rec.Title)
			}
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(ui.LightTheme())
		ui.Column().Key("host").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			dbview.View(state, opts)
		})
	}, 900, 420)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	cardRect, ok := tt.Find("Gallery Card 04")
	if !ok {
		t.Fatal("missing Gallery Card 04")
	}
	cx := cardRect.X + cardRect.W/2
	cy := cardRect.Y + cardRect.H/2

	// Dragging with stylus starting on a card scrolls the gallery without opening the card.
	tt.UsePointer(ui.PointerPen, 0.5)
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Advance(20 * time.Millisecond)
	tt.MoveTo(ui.Point{X: cx, Y: cy - 140})
	tt.Advance(140 * time.Millisecond)
	tt.Release(ui.Point{X: cx, Y: cy - 140})
	tt.Frame()

	if state.GalleryScroll.Y() < 80 {
		t.Fatalf("gallery did not scroll with stylus drag on card: y=%.1f", state.GalleryScroll.Y())
	}
	if len(opened) != 0 {
		t.Fatalf("stylus drag on gallery card accidentally opened records: %v", opened)
	}

	// Stylus tap on a card still opens it.
	tapRect, ok := tt.Find("Gallery Card 08")
	if !ok {
		t.Fatal("missing Gallery Card 08 after scroll")
	}
	tapPt := ui.Point{X: tapRect.X + tapRect.W/2, Y: tapRect.Y + tapRect.H/2}
	tt.Press(tapPt, 0)
	tt.Advance(20 * time.Millisecond)
	tt.Release(tapPt)
	tt.Frame()
	if len(opened) != 1 || opened[0] != "Gallery Card 08" {
		t.Fatalf("stylus tap on gallery card opened %v, want [Gallery Card 08]", opened)
	}
}
