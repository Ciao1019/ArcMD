package app

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestReadOnlyShortcut(t *testing.T) {
	a, tt := newTestApp(t)
	if got := a.keyLabel("read-only"); got != "" {
		t.Fatalf("unexpected default shortcut %q", got)
	}
	a.openSettings(tabShortcuts)
	const field = "更改快捷键：切换文档只读模式"
	scrollSettingsTo(t, tt, field)
	if err := tt.Click(field); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	focusDocument(a, tt)
	d := a.doc
	before := d.ed.Text()
	tt.KeyPress(0, ui.KeyF8)
	tt.Frame()
	if !d.locked() || !tt.HasText("只读，点击恢复编辑") {
		t.Fatal("shortcut did not lock the document and update the toolbar")
	}
	tt.KeyRepeat(0, ui.KeyF8)
	tt.KeyRelease(0, ui.KeyF8)
	tt.Type("blocked")
	tt.Frame()
	if !d.locked() || d.ed.Text() != before || d.dirty() {
		t.Fatal("repeat or typing changed the locked document")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() == "" {
		t.Fatal("could not select and copy while locked")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Key(0, ui.KeyF8)
	if _, open := d.ed.FindQuery(); !open || !d.locked() {
		t.Fatal("shortcut interfered with the find field")
	}
	tt.Key(0, ui.KeyEscape)
	focusDocument(a, tt)
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	if d.locked() || !tt.HasText("编辑中，点击设为只读") {
		t.Fatal("second press did not restore editing")
	}
	if err := tt.Click("编辑中，点击设为只读"); err != nil {
		t.Fatal(err)
	}
	k := combo(0, ui.KeyF9)
	if !a.rebind("read-only", &k) {
		t.Fatal("could not rebind the shortcut")
	}
	tt.Frame()
	const unlock = "只读，点击恢复编辑"
	if btn, ok := tt.AccessByRole(ui.RoleButton, unlock); !ok || btn.Description != a.withKey(unlock, "read-only") {
		t.Fatalf("lock tooltip after rebinding: %q", btn.Description)
	}
	tt.Key(0, ui.KeyF8)
	if !d.locked() {
		t.Fatal("old shortcut still unlocks the document")
	}
	tt.Key(0, ui.KeyF9)
	tt.Frame()
	if d.locked() {
		t.Fatal("new shortcut did not release the toolbar lock")
	}
	focusDocument(a, tt)
	d.ed.SetSelection(0, 0)
	tt.Type("ok")
	if d.ed.Text() != "ok"+before {
		t.Fatal("typing did not resume after unlocking")
	}
	p, err := a.prefStore.Load()
	if err != nil || p.Keys["read-only"] != k.String() {
		t.Fatalf("shortcut not saved: %v, %v", p, err)
	}
}

func TestReadOnlyShortcutToolbarOverflow(t *testing.T) {
	a, _ := newTestApp(t)
	a.setToolbarItems([]string{prefs.ToolbarReadOnly, prefs.ToolbarFormat})
	k := combo(0, ui.KeyF8)
	a.rebind("read-only", &k)
	tt := ui.NewTester(func() { a.documentToolbar(a.doc, func() float32 { return 30 }, false) }, 480, 420)
	defer tt.Close()
	settle(tt)
	for _, label := range []string{"设为只读", "恢复编辑"} {
		clickToolbarPicker(t, tt, "更多快捷工具")
		if row, ok := tt.AccessNamed(label); !ok || row.KeyShortcuts == "" || !tt.HasText(k.Label()) {
			t.Fatalf("missing shortcut for %s", label)
		}
		clickToolbarPicker(t, tt, label)
	}
}

func TestReadOnlyShortcutArchiveWindow(t *testing.T) {
	a, _ := newTestApp(t)
	k := combo(0, ui.KeyF8)
	a.rebind("read-only", &k)
	raw, _ := buildRichEditableTestMDZ(t)
	const rel = "Pack.mdz"
	if err := vault.Write(root(a), rel, string(raw)); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.newWindow = func(title string, view func(), close func() bool) windowHandle {
		return &fakeWindow{title: title, view: view, close: close}
	}
	a.openInWindow(a.state.ActiveSpace(), rel)
	w := a.windows[0]
	tt := ui.NewTester(w.win.(*fakeWindow).view, 960, 720)
	settle(tt)
	for _, writable := range []bool{true, false} {
		tt.Key(0, ui.KeyF8)
		tt.Frame()
		if w.doc.mdz.writable != writable || w.doc.mdz.activeEditor().ReadOnly == writable ||
			w.doc.space.IsReadOnly(rel) || a.doc.locked() {
			t.Fatalf("archive edit mode should be local to its window, want writable=%v", writable)
		}
	}
}

func TestReadOnlyShortcutActivePane(t *testing.T) {
	a, tt := splitTestApp(t)
	k := combo(0, ui.KeyF8)
	a.rebind("read-only", &k)
	a.focusPane(1, true)
	tt.Frame()
	tt.Key(0, ui.KeyF8)
	a.focusPane(0, true)
	tt.Frame()
	left, right := a.split.panes[0].doc, a.split.panes[1].doc
	if left.locked() || !right.locked() {
		t.Fatal("shortcut should lock only the active pane")
	}
	reopened, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.closePlugins)
	if reopened.split == nil || len(reopened.split.panes) != 2 ||
		reopened.split.panes[0].doc.locked() || !reopened.split.panes[1].doc.locked() {
		t.Fatal("wrong locks after restoring split")
	}
}

func TestReadOnlyShortcutWithoutEditableDocument(t *testing.T) {
	a, tt := newTestApp(t)
	k := combo(0, ui.KeyF8)
	a.rebind("read-only", &k)
	a.openSpaceHome()
	tt.Frame()
	tt.Key(0, ui.KeyF8)
	if a.doc != nil {
		t.Fatal("shortcut opened a document on Space Desk")
	}
	const rel = "Sample.pdf"
	if err := vault.Write(root(a), rel, string(buildRichSamplePDF(t))); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open(rel)
	tt.Frame()
	if !a.doc.isPDF() || a.doc.loadErr != nil {
		t.Fatal("PDF did not open")
	}
	before := a.doc.ed.ReadOnly
	tt.Key(0, ui.KeyF8)
	if a.doc.space.IsReadOnly(rel) || a.doc.ed.ReadOnly != before {
		t.Fatal("shortcut changed an intrinsically read-only PDF")
	}
}

func TestReadOnlyShortcutSourceAndBoard(t *testing.T) {
	a, tt := newTestApp(t)
	focusDocument(a, tt)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	settle(tt)
	k := combo(0, ui.KeyF8)
	a.rebind("read-only", &k)
	tt.Frame()
	const label = "锁定文档（只读）"
	if btn, ok := tt.AccessByRole(ui.RoleButton, label); !ok || btn.Description != a.withKey(label, "read-only") {
		t.Fatalf("source lock tooltip after rebinding: %q", btn.Description)
	}
	tt.Key(0, ui.KeyF8)
	if !a.doc.source || !a.doc.locked() {
		t.Fatal("shortcut did not lock the source editor")
	}
	if err := tt.Click("解除只读"); err != nil || a.doc.locked() {
		t.Fatalf("source toolbar did not unlock the document: %v", err)
	}
	a.newWhiteboard("")
	settle(tt)
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	if !a.doc.isWhiteboard() || !a.doc.board.ReadOnly {
		t.Fatal("shortcut did not lock the whiteboard")
	}
	tt.Key(0, ui.KeyF8)
	tt.Frame()
	if a.doc.board.ReadOnly {
		t.Fatal("shortcut did not unlock the whiteboard")
	}
}
