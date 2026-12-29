package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/dbview"
	"github.com/Ciao1019/ArcMD/internal/prefs"
)

func TestDatabaseRecordDefaultOpenModeSetting(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1240, 800)
	_, dbRel := seedAppDatabase(t, a, "Tasks")
	sp := a.state.ActiveSpace()
	writeSpaceFiles(t, sp, map[string]string{
		"Tasks/first.md":  "---\nstatus: 未开始\n---\n\n# 第一条记录\n\n第一条正文。\n",
		"Tasks/second.md": "---\nstatus: 进行中\n---\n\n# 第二条记录\n\n第二条正文。\n",
	})
	a.refreshTree()
	a.open(dbRel)
	settle(tt)

	rec := a.doc.dbView.Store.RecordByPath("Tasks/first.md")
	if rec == nil {
		t.Fatal("missing Tasks/first.md")
	}
	if got := a.dbRecordOpenMode(); got != dbview.OpenSidePeek {
		t.Fatalf("default record open mode = %q, want side", got)
	}

	// Set center peek as the default from the preview header's pin button.
	a.openRecordPeek(a.doc, a.doc.dbView.Store, sp, rec, dbview.OpenSidePeek)
	settle(tt)
	if err := tt.Click("居中弹窗"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("设为默认打开方式"); err != nil {
		t.Fatalf("missing default shortcut: %v", err)
	}
	settle(tt)
	if got := a.prefs.DBRecordOpenMode; got != prefs.DBRecordOpenCenter {
		t.Fatalf("stored record open mode = %q, want center", got)
	}
	if got := a.dbRecordOpenMode(); got != dbview.OpenCenterPeek {
		t.Fatalf("effective record open mode = %q, want center", got)
	}
	loaded, err := a.prefStore.Load()
	if err != nil || loaded.EffectiveDBRecordOpenMode() != prefs.DBRecordOpenCenter {
		t.Fatalf("persisted record open mode = %q, %v", loaded.EffectiveDBRecordOpenMode(), err)
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	// Clicking the table row's open action now opens the center peek directly.
	rowTitle, ok := tt.Find("第一条记录")
	if !ok {
		t.Fatalf("missing table row title: %v", tt.Texts())
	}
	tt.MoveTo(rowTitle.Center())
	settle(tt)
	if err := tt.Click("打开"); err != nil {
		t.Fatalf("missing row open action: %v", err)
	}
	settle(tt)
	if !a.dbPeek.open || a.dbPeek.mode != dbview.OpenCenterPeek || a.dbPeek.recordID != rec.ID {
		t.Fatalf("record click did not use center default: open=%v mode=%q record=%q", a.dbPeek.open, a.dbPeek.mode, a.dbPeek.recordID)
	}
	if err := tt.Click("关闭预览"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	// Full-page default opens a record with a file as a page.
	a.setDBRecordOpenMode(dbview.OpenFullPage)
	settle(tt)
	rowTitle, ok = tt.Find("第一条记录")
	if !ok {
		t.Fatalf("missing table row title after reopening: %v", tt.Texts())
	}
	tt.MoveTo(rowTitle.Center())
	settle(tt)
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.dbPeek.open || a.doc == nil || a.doc.rel != "Tasks/first.md" {
		t.Fatalf("record click did not open full page: peek=%v doc=%v", a.dbPeek.open, a.doc)
	}
}
