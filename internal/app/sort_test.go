package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/egoist/mygo/ui"
)

func TestFolderSortByNameAndTime(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	dir := filepath.Join(root(a), "Journal")
	base := time.Now().Add(-time.Hour)
	for i, name := range []string{"b.md", "a.md", "c.md"} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("# x\n"), 0o644)
		at := base.Add(time.Duration(i) * time.Minute)
		os.Chtimes(p, at, at)
	}
	idea := filepath.Join(dir, "Ideas.md")
	os.Chtimes(idea, base.Add(-time.Hour), base.Add(-time.Hour))
	a.refreshTree()
	settle(tt)
	names := func() string {
		out := ""
		for _, n := range a.childrenOf("Journal") {
			out += n.Title() + ","
		}
		return out
	}
	sp := a.state.ActiveSpace()
	if err := tt.RightClick("Journal"); err != nil {
		t.Fatal(err)
	}
	if err := uitest.ChooseMenuItem(tt, "排序方式", "按修改时间（新→旧）"); err != nil {
		t.Fatal(err, uitest.Menu(tt))
	}
	tt.Frame()
	if names() != "c,a,b,Ideas," {
		t.Fatal("newest first", names())
	}
	a.setSort(sp, "Journal", "name")
	if names() != "a,b,c,Ideas," {
		t.Fatal("by name", names())
	}
	if sp.SortOf("Journal") != "name" {
		t.Fatal("kept")
	}
}

func TestFolderSortByNameNatural(t *testing.T) {
	a, tt := newTestApp(t)
	for _, name := range []string{"第10章", "第2章"} {
		if err := os.Mkdir(filepath.Join(root(a), "Journal", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, title := range []string{"2026-12", "2026-1", "2026-9"} {
		writeElsewhere(t, a, "Journal/"+title+".md", "# "+title)
	}
	a.refreshTree()
	settle(tt)
	if err := tt.RightClick("Journal"); err != nil {
		t.Fatal(err)
	}
	if err := uitest.ChooseMenuItem(tt, "排序方式", "按名称"); err != nil {
		t.Fatal(err, uitest.Menu(tt))
	}
	check := func(want ...string) {
		t.Helper()
		settle(tt)
		var lastY float32
		for _, title := range want {
			row, ok := tt.AccessByRole(ui.RoleTreeItem, title)
			if !ok || row.Bounds.Y <= lastY {
				t.Fatalf("missing or misplaced row %q, want %v", title, want)
			}
			lastY = row.Bounds.Y
		}
	}
	check("第2章", "第10章", "2026-1", "2026-9", "2026-12", "Ideas")

	// Autosave renames a new note in place without re-reading the tree.
	a.newDoc("Journal")
	tt.Frame()
	tt.Type("2026-10")
	saveSettle(tt)
	check("第2章", "第10章", "2026-1", "2026-9", "2026-10", "2026-12", "Ideas")
}

func TestDefaultNaturalOrderAndManualReorder(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	a.state.Favorites = nil
	for _, name := range []string{"第10章", "第2章"} {
		if err := os.Mkdir(filepath.Join(sp.Root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, title := range []string{"0-架构", "10-学习版", "2-政务助手", "9-对照指南"} {
		writeElsewhere(t, a, title+".md", "# "+title)
	}
	a.refreshTree()
	settle(tt)

	if sp.SortOf("") != "" {
		t.Fatalf("expected default manual sort mode, got %q", sp.SortOf(""))
	}
	wantDefault := []string{"Journal", "第2章", "第10章", "0-架构.md", "2-政务助手.md", "9-对照指南.md", "10-学习版.md", "Welcome.md"}
	if got := rootNames(a); !slices.Equal(got, wantDefault) {
		t.Fatalf("default natural order: got %v, want %v", got, wantDefault)
	}

	// Auto-renaming a new note in default mode keeps natural order.
	a.newDoc("")
	tt.Frame()
	tt.Type("3-编排服务")
	saveSettle(tt)
	wantAfterNew := []string{"Journal", "第2章", "第10章", "0-架构.md", "2-政务助手.md", "3-编排服务.md", "9-对照指南.md", "10-学习版.md", "Welcome.md"}
	if got := rootNames(a); !slices.Equal(got, wantAfterNew) {
		t.Fatalf("after auto-rename in default mode: got %v, want %v", got, wantAfterNew)
	}

	// Manual drag reorder still overrides natural order and persists.
	dragTo(a, tt, "10-学习版.md", "2-政务助手.md", 0.2, nil)
	wantManual := []string{"Journal", "第2章", "第10章", "0-架构.md", "10-学习版.md", "2-政务助手.md", "3-编排服务.md", "9-对照指南.md", "Welcome.md"}
	if got := rootNames(a); !slices.Equal(got, wantManual) {
		t.Fatalf("after manual drag: got %v, want %v", got, wantManual)
	}

	// New files outside Space.Order append at the end in natural order.
	for _, title := range []string{"11-进阶", "4-网关"} {
		writeElsewhere(t, a, title+".md", "# "+title)
	}
	a.refreshTree()
	settle(tt)
	wantWithExtra := append(slices.Clone(wantManual), "4-网关.md", "11-进阶.md")
	if got := rootNames(a); !slices.Equal(got, wantWithExtra) {
		t.Fatalf("new files after manual order: got %v, want %v", got, wantWithExtra)
	}

	// Dragging an untitled note to a custom slot and auto-renaming it keeps its manual slot.
	a.newDoc("")
	tt.Frame()
	dragTo(a, tt, a.doc.rel, "0-架构.md", 0.2, nil)
	a.doc.ed.Focus()
	tt.Frame()
	tt.Type("99-置前笔记")
	saveSettle(tt)
	if got := rootNames(a); got[3] != "99-置前笔记.md" {
		t.Fatalf("auto-renamed manual slot lost: got %v", got)
	}
}

func TestPaletteRecentCommandsAndConfirm(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	a.openPalette()
	a.palette.query = "开启打字机滚动"
	a.modelChanged()
	tt.Frame()
	a.runPaletteAction(a.results()[0])
	if !a.prefs.Typewriter || len(a.prefs.RecentCommands) != 1 || a.prefs.RecentCommands[0] != "开启打字机滚动" {
		t.Fatal("remembered", a.prefs.RecentCommands)
	}
	a.prefs.Typewriter = false
	a.openPalette()
	tt.Frame()
	idle := a.idleResults()
	first := -1
	for i, act := range idle {
		if act.kind == "命令" {
			first = i
			break
		}
	}
	if first < 0 || idle[first].title != "开启打字机滚动" {
		t.Fatal("the command used last comes first", idle)
	}
	// A dangerous command asks twice.
	ran := 0
	act := action{kind: "命令", title: "放弃修改并关闭", danger: true, run: func() { ran++ }}
	a.runPaletteAction(act)
	if ran != 0 || a.palette.confirm != act.title || !a.palette.open {
		t.Fatal("the first Enter asks")
	}
	a.runPaletteAction(act)
	if ran != 1 {
		t.Fatal("the second runs it")
	}
}

// Modified sort keeps folders above documents, matching name sort's grouping (#228).
func TestFolderSortModifiedFoldersFirst(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	sp := a.state.ActiveSpace()
	dir := filepath.Join(root(a), "Journal")
	for _, name := range []string{"Archive", "Projects"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "Draft.md"), []byte("# Draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Oldest to newest. Within each group, newest-first reverses name order.
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{"Draft.md", "Archive", "Projects", "Ideas.md"} {
		at := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	a.setSort(sp, "Journal", "modified")
	settle(tt)
	var names []string
	for _, n := range a.childrenOf("Journal") {
		names = append(names, n.Name)
	}
	want := []string{"Projects", "Archive", "Ideas.md", "Draft.md"}
	if !slices.Equal(names, want) {
		t.Fatalf("modified folders-first: got %v want %v", names, want)
	}
	// Name sort still folders first, then by title.
	a.setSort(sp, "Journal", "name")
	var byName []string
	for _, n := range a.childrenOf("Journal") {
		byName = append(byName, n.Name)
	}
	wantName := []string{"Archive", "Projects", "Draft.md", "Ideas.md"}
	if !slices.Equal(byName, wantName) {
		t.Fatalf("name folders-first: got %v want %v", byName, wantName)
	}
}

func TestNewDocAndFolderScrollSidebarIntoView(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1100, 620)
	sp := a.state.ActiveSpace()
	a.state.Favorites = nil
	for i := 2; i <= 30; i++ {
		title := fmt.Sprintf("%d-项目文档", i)
		writeElsewhere(t, a, title+".md", "# "+title)
	}
	a.refreshTree()
	settle(tt)

	sess := a.session(sp.ID)
	if sess.tree.MaxY() <= 100 {
		t.Fatalf("expected overflowing sidebar tree, got MaxY=%v", sess.tree.MaxY())
	}
	if sess.tree.Y() != 0 {
		t.Fatalf("expected initial scroll at top, got Y=%v", sess.tree.Y())
	}

	assertRowVisible := func(label string) {
		t.Helper()
		vp := a.sideRows.viewport.LayoutBounds()
		node, ok := tt.AccessByRole(ui.RoleTreeItem, label)
		if !ok {
			t.Fatalf("missing sidebar tree item %q", label)
		}
		if node.Bounds.Y < vp.Y-0.5 || node.Bounds.Y+node.Bounds.H > vp.Y+vp.H+0.5 {
			t.Fatalf("row %q bounds %+v outside sidebar viewport %+v (scrollY=%v maxY=%v)",
				label, node.Bounds, vp, sess.tree.Y(), sess.tree.MaxY())
		}
	}

	// Creating a new document at the bottom scrolls the sidebar down while keeping editor focus.
	tt.Key(ui.Cmd, ui.KeyN)
	settle(tt)
	if sess.tree.Y() <= 0 {
		t.Fatalf("sidebar did not scroll down to newly created document: scrollY=%v", sess.tree.Y())
	}
	assertRowVisible("未命名")
	if !tt.Focused("文档") {
		t.Fatal("scrolling sidebar stole focus from the document editor")
	}

	// Auto-renaming the new document to "1-插入首部" moves it to the top and scrolls back up.
	tt.Type("1-插入首部")
	saveSettle(tt)
	settle(tt)
	assertRowVisible("1-插入首部")

	// Scroll back to the bottom, then create a new folder (which sorts among folders at the top).
	a.sideRows.viewport.ScrollTo(0, sess.tree.MaxY())
	settle(tt)
	if sess.tree.Y() < sess.tree.MaxY()-1 {
		t.Fatalf("expected scroll at bottom, got Y=%v maxY=%v", sess.tree.Y(), sess.tree.MaxY())
	}
	a.newFolder("")
	settle(tt)
	var folderRow *rowFrame
	for i := range a.rows {
		if a.rows[i].rel == "新建文件夹" {
			folderRow = &a.rows[i]
			break
		}
	}
	if folderRow == nil {
		t.Fatal("missing newly created folder rowFrame")
	}
	vp := a.sideRows.viewport.LayoutBounds()
	rb := folderRow.el.LayoutBounds()
	if rb.Y < vp.Y-0.5 || rb.Y+rb.H > vp.Y+vp.H+0.5 {
		t.Fatalf("new folder bounds %+v outside sidebar viewport %+v (scrollY=%v)", rb, vp, sess.tree.Y())
	}

	// Typing directly replaces the pre-selected default folder name ("新建文件夹").
	tt.Type("第0章-前言")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, err := os.Stat(filepath.Join(sp.Root, "第0章-前言")); err != nil {
		t.Fatalf("expected renamed folder 第0章-前言 on disk, got err=%v (rows=%v)", err, rootNames(a))
	}

	// Creating a database at the bottom also reveals its auto-expanded "表格视图" child row.
	a.newDatabaseNamed("", "99-项目台账")
	settle(tt)
	assertRowVisible("99-项目台账")
	assertRowVisible("表格视图")
}

func TestVirtualizedSidebarScrollsOnNewDocAndRenameAcrossRebuild(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1100, 620)
	sp := a.state.ActiveSpace()
	a.state.Favorites = nil
	for i := 10; i < 210; i++ {
		title := fmt.Sprintf("%d-压测文档", i)
		writeElsewhere(t, a, title+".md", "# "+title)
	}
	a.refreshTree()
	settle(tt)

	sess := a.session(sp.ID)
	if sess.tree.Y() != 0 {
		t.Fatalf("expected initial virtualized scroll at 0, got %v", sess.tree.Y())
	}

	assertRowVisible := func(label string) {
		t.Helper()
		vp := a.sideRows.viewport.LayoutBounds()
		node, ok := tt.AccessByRole(ui.RoleTreeItem, label)
		if !ok {
			t.Fatalf("missing virtualized sidebar tree item %q (scrollY=%v maxY=%v)", label, sess.tree.Y(), sess.tree.MaxY())
		}
		if node.Bounds.Y < vp.Y-0.5 || node.Bounds.Y+node.Bounds.H > vp.Y+vp.H+0.5 {
			t.Fatalf("virtualized row %q bounds %+v outside viewport %+v (scrollY=%v maxY=%v)",
				label, node.Bounds, vp, sess.tree.Y(), sess.tree.MaxY())
		}
	}

	// Simulate real-machine watcher/index rebuild firing right after Ctrl+N before scroll settles.
	tt.Key(ui.Cmd, ui.KeyN)
	a.sidebarRevision++
	a.modelChanged()
	tt.Frame()
	a.sidebarRevision++
	a.modelChanged()
	settle(tt)
	if sess.tree.Y() <= 0 {
		t.Fatalf("virtualized sidebar stayed at top after rebuild: scrollY=%v", sess.tree.Y())
	}
	assertRowVisible("未命名")
	if !tt.Focused("文档") {
		t.Fatal("virtualized sidebar scroll stole focus from editor")
	}

	// Auto-renaming to "0-虚拟列表置顶" jumps back to top even across intervening tree rebuilds.
	tt.Type("0-虚拟列表置顶")
	tt.Frame()
	tt.Advance(autosaveDelay + 50*time.Millisecond)
	a.sidebarRevision++
	a.modelChanged()
	tt.Frame()
	a.sidebarRevision++
	a.modelChanged()
	settle(tt)
	assertRowVisible("0-虚拟列表置顶")

	// Scroll to bottom of virtualized list, create folder, force intervening rebuilds, and type directly to replace "新建文件夹".
	sess.tree.SetY(sess.tree.MaxY())
	settle(tt)
	a.newFolder("")
	a.sidebarRevision++
	a.modelChanged()
	tt.Frame()
	a.sidebarRevision++
	a.modelChanged()
	settle(tt)
	tt.Type("第00章-导读")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if _, err := os.Stat(filepath.Join(sp.Root, "第00章-导读")); err != nil {
		t.Fatalf("virtualized new folder did not select default name across rebuilds: %v (rows=%v)", err, rootNames(a)[:5])
	}

	// Creating from "+ 新建" modal pulses the sticky button briefly and returns it to idle after 260ms.
	if err := tt.Click("新建"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("新建数据库"); err != nil {
		t.Fatal(err)
	}
	if a.newDocPulse.IsZero() {
		t.Fatal("expected newDocPulse armed after modal creation")
	}
	tt.MoveTo(ui.Point{X: 600, Y: 300})
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	settle(tt)
	if !a.newDocPulse.IsZero() {
		t.Fatalf("expected newDocPulse cleared after pulse duration, still %v", a.newDocPulse)
	}
}

// Focus alone scrolls the field of a new row only partly into view, which
// leaves its lower part under the "+ 新建" footer.
func TestDuplicateAndGroupFolderScrollSidebarIntoView(t *testing.T) {
	for _, tc := range []struct {
		name, renaming string
		run            func(a *App)
	}{
		{"duplicate", "39-项目文档 2.md", func(a *App) { a.duplicateEntry(a.state.ActiveSpace(), "39-项目文档.md") }},
		{"folder with a group", "新建文件夹", func(a *App) { a.newFolderWithGroup([]string{"38-项目文档.md", "39-项目文档.md"}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Resize(1100, 620)
			a.state.Favorites = nil
			for i := 10; i < 40; i++ {
				title := fmt.Sprintf("%d-项目文档", i)
				writeElsewhere(t, a, title+".md", "# "+title)
			}
			a.refreshTree()
			settle(tt)
			sess := a.session(a.state.ActiveSpace().ID)
			if sess.tree.MaxY() <= 100 || sess.tree.Y() != 0 {
				t.Fatalf("expected an overflowing list at its top, got Y=%v maxY=%v", sess.tree.Y(), sess.tree.MaxY())
			}

			tc.run(a)
			settle(tt)
			if a.renaming != tc.renaming {
				t.Fatalf("renaming %q, want %q", a.renaming, tc.renaming)
			}
			i := slices.IndexFunc(a.rows, func(r rowFrame) bool { return r.rel == tc.renaming })
			if i < 0 {
				t.Fatalf("no row for %q", tc.renaming)
			}
			vp, r := a.sideRows.viewport.LayoutBounds(), a.rows[i].el.LayoutBounds()
			if r.Y < vp.Y-0.5 || r.Y+r.H > vp.Y+vp.H+0.5 {
				t.Fatalf("row %q bounds %+v outside sidebar viewport %+v (scrollY=%v maxY=%v)", tc.renaming, r, vp, sess.tree.Y(), sess.tree.MaxY())
			}
		})
	}
}
