package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/dashboard"
	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestSpaceDashboardOptionalAndToggle(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if sp.Dashboard {
		t.Fatal("dashboard should default to off for existing/new spaces")
	}
	tt.Frame()
	if tt.HasText("空间首页") {
		t.Fatalf("sidebar should not show 空间首页 when disabled: %q", tt.Texts())
	}

	// Enable via toggleSpaceDashboard — immediately switches to Space Dashboard.
	a.toggleSpaceDashboard(sp)
	tt.Frame()
	if !sp.Dashboard || !a.showingDashboard() || a.doc != nil {
		t.Fatalf("expected active dashboard: enabled=%v showing=%v doc=%v", sp.Dashboard, a.showingDashboard(), a.doc)
	}
	for _, want := range []string{"近期文件", "待办事项", "写作活跃度", "问空间"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in dashboard texts: %q", want, tt.Texts())
		}
	}
	// Empty Pinned strip stays hidden at rest (appears only while dragging or when pins exist).
	for _, hidden := range []string{"置顶入口", "拖动近期文件到此处即可置顶", "自定义", "统计数据", "空间便签", "快捷入口"} {
		if tt.HasText(hidden) {
			t.Errorf("%q should stay hidden at rest: %q", hidden, tt.Texts())
		}
	}
	// Welcome.md has 2 unchecked tasks in firstRun.
	if !tt.HasText("Drag a document onto a folder to move it") {
		t.Errorf("expected task from Welcome.md in dashboard: %q", tt.Texts())
	}

	// Disabling falls back cleanly to emptyState without crashing.
	a.toggleSpaceDashboard(sp)
	tt.Frame()
	if sp.Dashboard || a.showingDashboard() {
		t.Fatalf("expected dashboard off: enabled=%v showing=%v", sp.Dashboard, a.showingDashboard())
	}
	if tt.HasText("近期文件") || tt.HasText("待办事项") {
		t.Fatalf("dashboard content still rendered after disabling: %q", tt.Texts())
	}
}

func TestSpaceDashboardPinnedRecentAndTasksInteractive(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()

	if err := vault.Write(root(a), "Roadmap.md", "# 季度路线图\n\n- [ ] 完成空间首页交互评审\n- [x] 确认视觉规范\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Projects/Release.md", "# 发布清单\n\n- [ ] 补齐单元测试\n"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	os.Chtimes(filepath.Join(root(a), "Welcome.md"), now.Add(-3*time.Hour), now.Add(-3*time.Hour))
	os.Chtimes(filepath.Join(root(a), "Roadmap.md"), now.Add(-10*time.Minute), now.Add(-10*time.Minute))
	os.Chtimes(filepath.Join(root(a), "Projects", "Release.md"), now.Add(-2*time.Minute), now.Add(-2*time.Minute))

	sp.Pin("Roadmap.md", 0)
	sp.Pin("Projects", 1)
	a.refreshTree()

	// Open dashboard via shortcut ⌥⌘H (enables Dashboard for this space).
	tt.Key(ui.Cmd|ui.Alt, ui.KeyH)
	tt.Frame()
	if !a.showingDashboard() {
		t.Fatal("shortcut did not open Space Dashboard")
	}
	for _, want := range []string{"Roadmap", "Projects", "Release", "完成空间首页交互评审", "补齐单元测试"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q on dashboard: %q", want, tt.Texts())
		}
	}

	// Toggle a task checkbox directly on the Dashboard.
	if err := tt.Click("勾选完成：完成空间首页交互评审"); err != nil {
		t.Fatalf("click task checkbox: %v", err)
	}
	tt.Frame()
	raw, err := vault.Read(root(a), "Roadmap.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "- [x] 完成空间首页交互评审") {
		t.Fatalf("disk markdown not updated: %q", raw)
	}
	// Under default "待办" filter, completed task disappears.
	if tt.HasText("完成空间首页交互评审") {
		t.Errorf("completed task should not appear under open filter")
	}

	// Switch filter to "已完成" — toggled task appears.
	if err := tt.Click("已完成"); err != nil {
		t.Fatalf("click done filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("完成空间首页交互评审") || !tt.HasText("确认视觉规范") {
		t.Errorf("done tasks missing under 已完成 filter: %q", tt.Texts())
	}

	// Click task body to open document and reveal block.
	if err := tt.Click("完成空间首页交互评审"); err != nil {
		t.Fatalf("click task to open doc: %v", err)
	}
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Roadmap.md" {
		t.Fatalf("expected Roadmap.md open, got %+v", a.doc)
	}

	// Back shortcut returns cleanly to Space Dashboard.
	tt.Key(ui.Cmd, ui.KeyBracketLeft)
	tt.Frame()
	if !a.showingDashboard() || a.doc != nil {
		t.Fatalf("back did not return to dashboard: showing=%v doc=%v", a.showingDashboard(), a.doc)
	}

	// Forward shortcut returns to Roadmap.md.
	tt.Key(ui.Cmd, ui.KeyBracketRight)
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Roadmap.md" {
		t.Fatalf("forward did not return to Roadmap.md: %+v", a.doc)
	}

	// Clicking the top space header (merged button) navigates back to dashboard,
	// without any separate "空间首页" row in the sidebar.
	if err := tt.Click(sp.Name); err != nil {
		t.Fatalf("click top space header %q: %v", sp.Name, err)
	}
	tt.Frame()
	if !a.showingDashboard() {
		t.Fatal("clicking top space header did not open dashboard")
	}

	// Clicking the active space header again while already on dashboard is a clean no-op.
	if err := tt.Click(sp.Name); err != nil {
		t.Fatalf("click active space header again: %v", err)
	}
	tt.Frame()
	if !a.showingDashboard() || a.spaceForm.open {
		t.Fatalf("unexpected side effect from clicking active space header: showing=%v form=%+v", a.showingDashboard(), a.spaceForm)
	}

	// RecentPlaces in command bar never exposes empty path from dashboard history.
	for _, p := range a.recentPlaces(10) {
		if p.rel == "" {
			t.Fatalf("recentPlaces leaked empty dashboard path: %+v", p)
		}
	}
}

func TestSpaceDashboardDefaultOnSpaceSwitch(t *testing.T) {
	a, tt := newTestApp(t)
	a.state.Favorites = nil
	first := a.state.ActiveSpace()
	a.toggleSpaceDashboard(first)
	tt.Frame()
	if !a.showingDashboard() {
		t.Fatal("first space dashboard not active")
	}

	// Open a document inside the first space before leaving it.
	a.open("Journal/Ideas.md")
	tt.Frame()
	if a.doc == nil || a.doc.rel != "Journal/Ideas.md" {
		t.Fatalf("expected Ideas.md open, got %+v", a.doc)
	}

	// Create and switch to a second space (whose Dashboard is off by default).
	a.newSpaceForm()
	a.spaceForm.name = "Work"
	a.submitSpace()
	tt.Frame()
	work := a.state.ActiveSpace()
	if work.ID == first.ID || work.Dashboard || a.showingDashboard() {
		t.Fatalf("second space should not inherit dashboard: %+v", work)
	}

	// Switching back to the first space defaults to its Space Dashboard
	// even though a document was open before leaving.
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if a.state.ActiveSpace().ID != first.ID || !a.showingDashboard() || a.doc != nil {
		t.Fatalf("switching back did not default to Space Dashboard: active=%v showing=%v doc=%v", a.state.ActiveSpace().ID, a.showingDashboard(), a.doc)
	}
}

func TestSpaceDashboardDragRecentDocToPin(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	a.state.Favorites = nil
	if err := vault.Write(root(a), "DesignSpec.md", "# DesignSpec\n\nNotes.\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "SprintNotes.md", "# SprintNotes\n\nNotes.\n"); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.openDashboard()
	// Fold sidebar so tt.Find unambiguously targets the Dashboard's Recent Documents rows.
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(time.Second)
	tt.Frame()

	// 1. Empty Pinned section is hidden at rest, then dynamically reveals its
	// drop strip as soon as the user starts dragging DesignSpec from Recent Docs.
	if _, found := tt.Find("拖到此处置顶"); found {
		t.Fatal("empty pin drop zone should stay hidden until a document drag begins")
	}
	src, ok := tt.Find("DesignSpec")
	if !ok {
		t.Fatalf("recent row DesignSpec not found: %q", tt.Texts())
	}
	x0, y0 := src.X+24, src.Y+src.H/2
	tt.Press(x0, y0)
	tt.Frame()
	// Move slightly upward to initiate drag so the drop strip dynamically appears.
	tt.Move(x0, y0-16)
	tt.Frame()
	tt.Frame()
	dst, ok := tt.Find("拖到此处置顶")
	if !ok {
		t.Fatalf("dynamic pin drop zone did not appear while dragging: %q", tt.Texts())
	}
	x1, y1 := dst.X+40, dst.Y+dst.H/2
	for i := 1; i <= 6; i++ {
		k := float32(i) / 6
		tt.Move(x0+(x1-x0)*k, (y0-16)+(y1-(y0-16))*k)
		tt.Frame()
	}
	tt.Frame()
	tt.Release(x1, y1)
	tt.Frame()
	if !sp.IsPinned("DesignSpec.md") {
		t.Fatalf("DesignSpec.md was not pinned by drag: pins=%v", sp.Pins)
	}

	// 2. Drag SprintNotes from Recent Documents onto the pinned DesignSpec card
	// to pin SprintNotes before it.
	src2, ok := tt.Find("SprintNotes")
	if !ok {
		t.Fatalf("recent row SprintNotes not found: %q", tt.Texts())
	}
	dst2, ok := tt.Find("DesignSpec")
	if !ok {
		t.Fatalf("pinned card DesignSpec not found: %q", tt.Texts())
	}
	sx0, sy0 := src2.X+24, src2.Y+src2.H/2
	sx1, sy1 := dst2.X+24, dst2.Y+dst2.H/2
	tt.Press(sx0, sy0)
	for i := 1; i <= 6; i++ {
		k := float32(i) / 6
		tt.Move(sx0+(sx1-sx0)*k, sy0+(sy1-sy0)*k)
		tt.Frame()
	}
	tt.Frame()
	tt.Release(sx1, sy1)
	tt.Frame()
	if len(sp.Pins) != 2 || sp.Pins[0] != "SprintNotes.md" || sp.Pins[1] != "DesignSpec.md" {
		t.Fatalf("expected [SprintNotes.md DesignSpec.md], got %v", sp.Pins)
	}
}

func TestSpaceDashboardRecentDocsSortedByOpenTime(t *testing.T) {
	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	if err := vault.Write(root(a), "OlderFile.md", "# OlderFile\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "NewerFile.md", "# NewerFile\n"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	os.Chtimes(filepath.Join(root(a), "OlderFile.md"), now.Add(-48*time.Hour), now.Add(-48*time.Hour))
	os.Chtimes(filepath.Join(root(a), "NewerFile.md"), now.Add(-1*time.Minute), now.Add(-1*time.Minute))
	a.refreshTree()
	tt.Frame()

	// Open NewerFile first, advance clock, then open OlderFile.
	a.open("NewerFile.md")
	tt.Advance(5 * time.Minute)
	tt.Frame()
	a.open("OlderFile.md")
	tt.Advance(2 * time.Minute)
	tt.Frame()
	a.openDashboard()
	tt.Frame()

	ordered := dashboard.RecentDocs(a.docs, sp.RecentOpened, 0)
	if len(ordered) < 2 || ordered[0].Path != "OlderFile.md" || ordered[1].Path != "NewerFile.md" {
		t.Fatalf("recent docs not sorted by open time: %+v (opened=%v)", ordered, sp.RecentOpened)
	}

	// Verify rendered Y order on the dashboard places OlderFile above NewerFile.
	tt.Key(ui.Cmd, ui.KeyBackslash)
	tt.Advance(time.Second)
	tt.Frame()
	rOld, okOld := tt.Find("OlderFile")
	rNew, okNew := tt.Find("NewerFile")
	if !okOld || !okNew || !(rOld.Y < rNew.Y) {
		t.Fatalf("expected OlderFile above NewerFile on dashboard: old=%+v(%v) new=%+v(%v)", rOld, okOld, rNew, okNew)
	}
}

func TestSpaceDashboardWidgetCustomization(t *testing.T) {
	prev := dashboardWidgetsCustomizable
	dashboardWidgetsCustomizable = true
	defer func() { dashboardWidgetsCustomizable = prev }()

	a, tt := newTestApp(t)
	sp := a.state.ActiveSpace()
	a.openDashboard()
	tt.Frame()

	// Default 4 widgets: pinned, recent, tasks, activity (synced across all spaces).
	if got := a.state.Widgets(); len(got) != 4 || got[0].Kind != space.WidgetPinned || got[1].Kind != space.WidgetRecent || got[2].Kind != space.WidgetTasks || got[3].Kind != space.WidgetActivity {
		t.Fatalf("unexpected default widgets: %+v", got)
	}

	// Add optional Stats, Space Note, and Quick Actions widgets.
	if _, ok := a.state.AddWidget(space.WidgetStats); !ok {
		t.Fatal("failed to add stats widget")
	}
	noteW, ok := a.state.AddWidget(space.WidgetNote)
	if !ok {
		t.Fatal("failed to add note widget")
	}
	sp.SetDashboardNote(noteW.ID, "本季度目标：打磨小组件首页")
	if _, ok := a.state.AddWidget(space.WidgetQuick); !ok {
		t.Fatal("failed to add quick widget")
	}
	tt.Frame()
	for _, want := range []string{"统计数据", "文档总数", "总字数", "近 7 天更新", "待办进度", "空间便签", "快捷入口"} {
		if !tt.HasText(want) {
			t.Fatalf("added widget text %q not rendered: %q", want, tt.Texts())
		}
	}

	// Switching to another space with Dashboard enabled automatically shows the
	// exact same synced widgets while keeping per-space note content separate.
	a.newSpaceForm()
	a.spaceForm.name = "Work"
	a.submitSpace()
	a.openDashboard()
	tt.Frame()
	for _, want := range []string{"统计数据", "空间便签", "快捷入口"} {
		if !tt.HasText(want) {
			t.Fatalf("synced widget %q missing on second space: %q", want, tt.Texts())
		}
	}
	if a.state.ActiveSpace().DashboardNote(noteW.ID) != "" {
		t.Fatalf("second space unexpectedly inherited first space note text: %q", a.state.ActiveSpace().DashboardNote(noteW.ID))
	}

	// Removing all widgets shows empty canvas with reset option.
	for _, w := range append([]space.DashboardWidget(nil), a.state.Widgets()...) {
		a.state.RemoveWidget(w.ID)
	}
	tt.Frame()
	if !tt.HasText("还没有添加小组件") {
		t.Fatalf("empty canvas prompt missing: %q", tt.Texts())
	}
	if err := tt.Click("恢复默认小组件"); err != nil {
		t.Fatalf("click 恢复默认小组件: %v", err)
	}
	tt.Frame()
	if len(a.state.Widgets()) != 4 || !tt.HasText("待办事项") || !tt.HasText("写作活跃度") {
		t.Fatalf("reset did not restore default widgets: %+v", a.state.Widgets())
	}

	// Verify the dedicated Widget Gallery modal opens from "自定义",
	// previews all widget skeletons, and toggles widgets on/off.
	if err := tt.Click("空间首页小组件"); err != nil {
		t.Fatalf("open widget gallery: %v", err)
	}
	tt.Frame()
	if !a.dashboard.galleryOpen || !tt.HasText("空间首页小组件") || !tt.HasText("统计数据") || !tt.HasText("空间便签") || !tt.HasText("快捷入口") {
		t.Fatalf("widget gallery modal did not render expected catalog: open=%v texts=%q", a.dashboard.galleryOpen, tt.Texts())
	}
	if err := tt.Click("添加 统计数据"); err != nil {
		t.Fatalf("click add stats in gallery: %v", err)
	}
	tt.Frame()
	if !a.state.HasWidgetKind(space.WidgetStats) {
		t.Fatal("adding stats from gallery did not update state")
	}
	if err := tt.Click("移除 统计数据"); err != nil {
		t.Fatalf("click remove stats in gallery: %v", err)
	}
	tt.Frame()
	if a.state.HasWidgetKind(space.WidgetStats) {
		t.Fatal("removing stats from gallery did not update state")
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("close widget gallery: %v", err)
	}
	tt.Frame()
	if a.dashboard.galleryOpen {
		t.Fatal("widget gallery did not close on 完成")
	}
}

func TestSpaceDashboardResponsiveLayout(t *testing.T) {
	// 1. Wide viewport (1200x800): Recent & Tasks sit side-by-side (2 columns).
	a, tt := newTestApp(t)
	a.openDashboard()
	tt.Frame()

	recWide, okRec := tt.Find("近期文件")
	taskWide, okTask := tt.Find("待办事项")
	if !okRec || !okTask {
		t.Fatalf("expected Recent and Tasks on wide dashboard: rec=%v task=%v texts=%q", okRec, okTask, tt.Texts())
	}
	if !(recWide.X < taskWide.X-100) {
		t.Fatalf("expected side-by-side 2-column layout on wide viewport: rec=%+v task=%+v", recWide, taskWide)
	}
	dy := recWide.Y - taskWide.Y
	if dy < -4 || dy > 4 {
		t.Fatalf("expected Recent and Tasks top-aligned in same row: rec=%+v task=%+v", recWide, taskWide)
	}

	// 2. Narrow viewport (840x800 -> cardWidth ~824, maxW ~752 < 780):
	// widgets automatically stack into full-width single-column flow.
	ttNarrow := ui.NewTester(a.View, 840, 800)
	ttNarrow.Frame()
	recNarrow, okRec := ttNarrow.Find("近期文件")
	taskNarrow, okTask := ttNarrow.Find("待办事项")
	if !okRec || !okTask {
		t.Fatalf("expected Recent and Tasks on narrow dashboard: rec=%v task=%v", okRec, okTask)
	}
	if !(recNarrow.Y < taskNarrow.Y-40) {
		t.Fatalf("expected stacked single-column flow on narrow viewport: rec=%+v task=%+v", recNarrow, taskNarrow)
	}
	dx := recNarrow.X - taskNarrow.X
	if dx < -4 || dx > 4 {
		t.Fatalf("expected Recent and Tasks left-aligned when stacked: rec=%+v task=%+v", recNarrow, taskNarrow)
	}
}

func TestSpaceDashboardLiveTaskAndArcmdToggle(t *testing.T) {
	a, tt := newTestApp(t)

	// Create an .arcmd document with a task.
	doc := editor.ImportMarkdown("# 架构评审\n\n- [ ] 检查 .arcmd 任务勾选\n")
	encoded, err := doc.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root(a), "Review.arcmd", encoded); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.openDashboard()
	tt.Frame()
	if !tt.HasText("检查 .arcmd 任务勾选") {
		t.Fatalf("arcmd task not shown: %q", tt.Texts())
	}
	if err := tt.Click("勾选完成：检查 .arcmd 任务勾选"); err != nil {
		t.Fatalf("toggle arcmd task: %v", err)
	}
	tt.Frame()
	raw, err := vault.Read(root(a), "Review.arcmd")
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := model.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Blocks) < 2 || !decoded.Blocks[1].Checked {
		t.Fatalf("arcmd task not checked on disk: %+v", decoded.Blocks)
	}
}

func TestSpaceDashboardFocusSearchAndAsk(t *testing.T) {
	a, tt := newTestApp(t)
	a.openDashboard()
	tt.Frame()

	// 1. Typing in the focus search bar and pressing Enter opens Command Palette
	// pre-filled with the query.
	a.dashboard.query = "Welcome"
	tt.Frame()
	if err := tt.Click("搜索「Personal」中的文档、内容，或直接输入提问…"); err != nil {
		t.Fatalf("focus dashboard search input: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.palette.open || a.palette.query != "Welcome" {
		t.Fatalf("expected palette open with query Welcome, got open=%v query=%q", a.palette.open, a.palette.query)
	}
	if a.dashboard.query != "" {
		t.Fatalf("dashboard search query not cleared after submit: %q", a.dashboard.query)
	}

	// Close palette, then click "问空间" to toggle Space Q&A panel.
	a.palette.open = false
	tt.Frame()
	if err := tt.Click("问空间"); err != nil {
		t.Fatalf("click 问空间: %v", err)
	}
	tt.Frame()
	if !a.qa.open {
		t.Fatal("clicking 问空间 did not open Space Q&A panel")
	}
}

func TestSpaceDashboardSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render space dashboard snapshots")
	for _, tc := range []struct {
		name    string
		dark    bool
		w, h    int
		pins    bool
		stats   bool
		gallery bool
	}{
		{"dashboard-light", false, 1200, 800, true, false, false},
		{"dashboard-dark", true, 1200, 800, true, false, false},
		{"dashboard-empty-pins", false, 1200, 800, false, false, false},
		{"dashboard-narrow", false, 840, 880, true, false, false},
		{"dashboard-stats", false, 1200, 800, false, true, false},
		{"dashboard-gallery-light", false, 1200, 800, true, false, true},
		{"dashboard-gallery-dark", true, 1200, 800, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.stats || tc.gallery {
				prev := dashboardWidgetsCustomizable
				dashboardWidgetsCustomizable = true
				defer func() { dashboardWidgetsCustomizable = prev }()
			}
			a, _ := newTestApp(t)
			tt := ui.NewTester(a.View, tc.w, tc.h)
			tt.SetDark(tc.dark)
			sp := a.state.ActiveSpace()
			sp.Name = "产品工作台"
			sp.SetIcon("🚀", "")

			files := map[string]string{
				"🎯 Q4 产品路线图.md":          "# Q4 产品路线图\n\n- [ ] 完成空间首页上线前视觉走查\n- [ ] 整理插件市场开发者文档\n- [x] 确定 v0.5 核心能力清单\n",
				"📋 每周例会纪要.md":            "# 每周例会纪要\n\n- [ ] 同步移动端排版适配进度\n- [x] 复盘上周用户反馈\n",
				"研究/设计语言参考.md":           "# 设计语言参考\n\n- [ ] 补充深色纸面对比度测试\n",
				"研究/交互细节备忘.md":           "# 交互细节备忘\n\n安静克制的排版节奏。\n",
				"数据/需求排期.db.md":          "# 需求排期\n",
				"草图/信息架构.excalidraw.svg": `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
				"归档/Q3 复盘.md":            "# Q3 复盘\n\n回顾核心指标与体验优化。\n",
				"归档/插件规范草案.md":           "# 插件规范草案\n\nWASM 沙箱接口设计。\n",
			}
			base := time.Now()
			offsets := map[string]time.Duration{
				"🎯 Q4 产品路线图.md":          -5 * time.Minute,
				"📋 每周例会纪要.md":            -42 * time.Minute,
				"研究/设计语言参考.md":           -26 * time.Hour,
				"研究/交互细节备忘.md":           -3 * 24 * time.Hour,
				"数据/需求排期.db.md":          -6 * 24 * time.Hour,
				"草图/信息架构.excalidraw.svg": -12 * 24 * time.Hour,
				"归档/Q3 复盘.md":            -21 * 24 * time.Hour,
				"归档/插件规范草案.md":           -35 * 24 * time.Hour,
			}
			for rel, body := range files {
				if err := vault.Write(root(a), rel, body); err != nil {
					t.Fatal(err)
				}
				full := filepath.Join(root(a), filepath.FromSlash(rel))
				ts := base.Add(offsets[rel])
				_ = os.Chtimes(full, ts, ts)
			}
			if tc.pins {
				sp.Pin("🎯 Q4 产品路线图.md", 0)
				sp.Pin("📋 每周例会纪要.md", 1)
				sp.Pin("研究", 2)
			}
			if tc.stats {
				a.state.AddWidget(space.WidgetStats)
			}
			a.refreshTree()
			// Open one pinned doc briefly so it shows the active open dot.
			a.open("🎯 Q4 产品路线图.md")
			tt.Frame()
			a.openDashboard()
			if tc.gallery {
				a.openWidgetGallery()
			}
			for range 4 {
				tt.Frame()
				tt.Advance(200 * time.Millisecond)
			}
			tt.Frame()
			savePNG(t, filepath.Join(dir, tc.name+".png"), tt)
		})
	}
}
