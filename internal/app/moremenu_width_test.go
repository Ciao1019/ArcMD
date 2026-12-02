package app

import (
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// TestMoreMenuSubmenuFitsItsLabels checks that a submenu is wide enough for
// the rows it holds: the width a row leaves its label must be at least what
// the label takes drawn whole, so no label is cut to an ellipsis. The width
// is the panel's own, taken from what it renders, so this holds whatever
// font the reader's system draws the labels in, and in either language.
//
// It covers the import and the export submenus in both languages; the
// row only a database shows is covered by
// TestMoreMenuDatabaseSubmenuFitsItsLabels.
func TestMoreMenuSubmenuFitsItsLabels(t *testing.T) {
	for _, tc := range []struct {
		name     string
		language string
	}{
		{"en", "en"},
		{"zh-Hans", "zh-Hans"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer i18n.SetLanguage("zh-Hans")
			a, tt := newMoreMenuTestApp(t)
			tt.SetSize(1400, 800)
			a.prefs.Language = tc.language
			a.applyLanguage()
			tt.SetLocale(tc.language)
			settle(tt)

			// A plain document: the import submenu lists the Notion imports,
			// the export submenu its rows for a page.
			if err := tt.Click(i18n.T("更多")); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			checkSubmenuLabels(t, a, tt, i18n.T("导入数据"), []string{
				i18n.T("导入文件夹…"),
				i18n.T("从 CSV 导入数据库…"),
				i18n.T("从 Notion 导出导入 (ZIP)…"),
				i18n.T("从 Notion 导出导入 (文件夹)…"),
			})
			checkSubmenuLabels(t, a, tt, i18n.T("导出"), []string{
				i18n.T("导出 PDF"),
				i18n.T("导出 Word (.docx)"),
				i18n.T("导出 Markdown 文件"),
			})
		})
	}
}

// TestMoreMenuDatabaseSubmenuFitsItsLabels covers the import row only a
// database document shows, "Import CSV into This Database…", which the
// import submenu adds in place of the CSV import for a page.
func TestMoreMenuDatabaseSubmenuFitsItsLabels(t *testing.T) {
	defer i18n.SetLanguage("zh-Hans")
	a, tt := newMoreMenuTestApp(t)
	tt.SetSize(1400, 800)
	tt.SetLocale("en")
	_, dbRel := seedAppDatabase(t, a, "Roadmap")
	a.refreshTree()
	a.open(dbRel)
	tt.Frame()
	if !a.doc.isDatabase() {
		t.Fatal("expected a database document")
	}
	a.prefs.Language = "en"
	a.applyLanguage()
	settle(tt)

	if err := tt.Click(i18n.T("更多")); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	row, ok := tt.Find(i18n.T("导入数据"))
	if !ok {
		t.Fatalf("missing the import row; texts=%v", tt.Texts())
	}
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	settle(tt)
	settle(tt)
	checkSubmenuLabels(t, a, tt, i18n.T("导入数据"), []string{
		i18n.T("Import CSV into This Database…"),
	})
}

// checkSubmenuLabels opens the submenu whose row is labeled trigger, and
// checks that the submenu is wide enough for each of labels: the panel's
// width, less what a row takes around its label, is at least what the label
// takes drawn whole. A label is measured while the frame is built, the only
// time its Context can measure text.
func checkSubmenuLabels(t *testing.T, a *App, tt *ui.Tester, trigger string, labels []string) {
	t.Helper()
	row, ok := tt.Find(trigger)
	if !ok {
		t.Fatalf("missing the %q row", trigger)
	}
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	settle(tt)
	settle(tt)

	var wanted []string
	wanted = append(wanted, labels...)
	moreMenuMeasure = func(c *ui.Context) {
		for _, label := range wanted {
			if w, _ := c.MeasureText(0, ui.Span{Text: label, Font: "system-ui", Size: 13}); w > 0 {
				moreMenuProbes[a].widths[label] = w
			}
		}
	}
	tt.Frame()
	moreMenuMeasure = nil

	// The submenu's panel is the popup that holds its rows; a row is the
	// panel's inside, less the panel's padding (7) and border (1) each side.
	// A row of the submenu itself gives the panel, not the main-menu row
	// that opens it.
	first, ok := tt.Find(labels[0])
	if !ok {
		t.Fatalf("missing %q in the submenu", labels[0])
	}
	panelWidth := first.W + 2*(7+1)
	const rowInset = 2*9 + 14.5 + 9
	for _, label := range labels {
		if !tt.HasText(label) {
			t.Fatalf("missing %q in the submenu", label)
		}
		measured, ok := moreMenuProbes[a].widths[label]
		if !ok {
			t.Fatalf("%q was not measured while the frame was built", label)
		}
		if held := panelWidth - rowInset; held+0.01 < measured {
			t.Fatalf("%q is cut: the submenu holds %.1f DIP for a label, the label takes %.1f", label, held, measured)
		}
	}
	tt.Move(0, 0)
	settle(tt)
}

// moreMenuProbe is what a test reads back from the frames an App's view
// was built in: the widths the labels it asked about took, measured while
// the build was live, which is the only time a Context measures text.
type moreMenuProbe struct {
	widths map[string]float32
}

var moreMenuProbes = map[*App]*moreMenuProbe{}

// moreMenuMeasure, when set, is asked during the build for the widths of
// the labels a test wants measured.
var moreMenuMeasure func(c *ui.Context)

// newMoreMenuTestApp is newTestApp whose View also records its Context.
func newMoreMenuTestApp(t testing.TB) (*App, *ui.Tester) {
	t.Helper()
	// The same app newTestApp makes, but its tester drives a view that
	// records the Context the menu is built with.
	dir := t.TempDir()
	a, err := New(Config{ConfigDir: filepath.Join(dir, "config"), DocumentsDir: filepath.Join(dir, "docs")})
	if err != nil {
		t.Fatal(err)
	}
	a.tour = tour{}
	a.tourSeen()
	a.qa.listModels = func(agent.Settings) ([]string, error) { return nil, errors.New("offline") }
	a.pluginsUI.sync = true
	a.pluginsUI.httpClient = &http.Client{Transport: offlineTransport{}}
	t.Cleanup(a.closePlugins)
	probe := &moreMenuProbe{widths: map[string]float32{}}
	moreMenuProbes[a] = probe
	tt := ui.NewTester(func(c *ui.Context) {
		if moreMenuMeasure != nil {
			moreMenuMeasure(c)
		}
		a.View(c)
	}, 1200, 760)
	tt.SetLocale("zh-Hans")
	tt.SetTitleBar(ui.TitleBar{Height: 46, Left: 78})
	t.Cleanup(func() {
		delete(moreMenuProbes, a)
		moreMenuMeasure = nil
	})
	return a, tt
}
