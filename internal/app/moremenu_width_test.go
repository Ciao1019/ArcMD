package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/i18n"
)

// TestMoreMenuSubmenuFitsItsLabels checks that the import submenu is wide
// enough for the rows it holds: a label takes the width its row leaves it,
// shown whole rather than cut to an ellipsis. The Notion imports were cut
// on systems whose font drew them wider than the fixed 240-DIP submenu
// allowed; in English the longest takes 225 DIP where that submenu left
// 182.5 for a label.
//
// The submenu's width is measured from its labels when it is built, so the
// English submenu must be wider than the fixed one: what it holds for a
// label grows past 182.5 DIP.
func TestMoreMenuSubmenuFitsItsLabels(t *testing.T) {
	// The width the import submenu had before it was measured (7 padding
	// and 1 border each side, 9 and 14.5 + 9 in the row).
	const fixed = moreSubMenuWidth + 24
	const fixedLabelWidth = fixed - moreSubmenuRowInset

	for _, tc := range []struct {
		name     string
		language string
		// cut reports whether the fixed submenu cut the longest label.
		cut bool
	}{
		{"en", "en", true},
		{"zh-Hans", "zh-Hans", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer i18n.SetLanguage("zh-Hans")
			a, tt := newTestApp(t)
			tt.SetSize(1400, 800)
			a.prefs.Language = tc.language
			a.applyLanguage()
			tt.SetLocale(tc.language)
			settle(tt)

			if err := tt.Click(i18n.T("更多")); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			trigger, ok := tt.Find(i18n.T("导入数据"))
			if !ok {
				t.Fatal("missing the import submenu's row")
			}
			// Open the submenu by pointing at the row that opens it.
			tt.Move(trigger.X+trigger.W/2, trigger.Y+trigger.H/2)
			settle(tt)
			settle(tt)

			longest := i18n.T("从 Notion 导出导入 (文件夹)…")
			row, ok := tt.Find(longest)
			if !ok {
				t.Fatalf("missing %q in the import submenu", longest)
			}
			// The row is the submenu's inside, less the row's own insets.
			labelWidth := row.W - (2*9 + 14.5 + 9)
			if !tc.cut {
				if labelWidth < fixedLabelWidth {
					t.Fatalf("the submenu shrank: it holds %.1f DIP for a label, not the %.1f it had", labelWidth, fixedLabelWidth)
				}
				return
			}
			if labelWidth <= fixedLabelWidth+0.5 {
				t.Fatalf("the submenu holds %.1f DIP for a label, no more than the fixed %.1f: %q is still cut", labelWidth, fixedLabelWidth, longest)
			}
		})
	}
}
