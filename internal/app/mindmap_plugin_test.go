package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/plugin"
)

func buildTestMindMapStudioZip(t *testing.T) ([]byte, plugin.Listing) {
	t.Helper()
	categories := []struct {
		cat     string
		layouts []struct {
			id    string
			label string
		}
	}{
		{"mindmap", []struct{ id, label string }{{"mindmap", "思维导图"}}},
		{"logic", []struct{ id, label string }{{"logic-right", "向右逻辑图"}, {"logic-left", "向左逻辑图"}}},
		{"org", []struct{ id, label string }{{"org-down", "向下组织结构图"}, {"org-up", "向上组织结构图"}}},
		{"timeline", []struct{ id, label string }{{"timeline", "时间轴"}}},
		{"fishbone", []struct{ id, label string }{{"fishbone", "鱼骨图"}}},
		{"tree", []struct{ id, label string }{{"tree", "树状图"}}},
	}
	shapes := []struct{ id, label string }{{"rect", "矩形"}, {"pill", "胶囊"}}
	conns := []struct{ id, conn, label string }{{"ortho", "ortho", "折线"}, {"round", "rounded", "圆角折线"}, {"curve", "curve", "曲线"}}

	var structs []plugin.MindMapStructure
	for _, c := range categories {
		for _, l := range c.layouts {
			for _, sh := range shapes {
				for _, cn := range conns {
					id := l.id + "-" + sh.id + "-" + cn.id
					structs = append(structs, plugin.MindMapStructure{
						ID:        id,
						Category:  c.cat,
						Title:     l.label + " · " + sh.label + " · " + cn.label,
						Layout:    l.id,
						NodeShape: sh.id,
						Connector: cn.conn,
					})
				}
			}
		}
	}

	man := plugin.Manifest{
		ID:          "dev.arcmd.mindmap-studio",
		Name:        "思维导图工作室",
		Version:     "0.1.0",
		Description: "48 种导图结构与 Arc 风格配色插件",
		Author:      "ArcMD Community",
		Icon:        "mindmap",
		Runtime:     plugin.RuntimeWASM,
		Main:        "plugin.wasm",
		Permissions: []plugin.Permission{plugin.PermMindMap, plugin.PermDocumentRead},
		Contributes: plugin.Contributes{
			MindMap: &plugin.MindMapContribution{
				FloatingDock:   true,
				QuickActions:   true,
				DefaultLayout:  "logic-right-rect-ortho",
				DefaultTheme:   "arc-space",
				DefaultSpacing: "standard",
				Structures:     structs,
				Themes: []plugin.MindMapThemeSpec{
					{ID: "arc-space", Name: "跟随空间", Mode: "auto", MatchSpace: true},
					{
						ID: "feishu-iris", Name: "飞书鸢尾", Mode: "light",
						Background: "#F9FAFE", Surface: "#FFFFFF", Border: "#DFE3F2",
						Text: "#1F2329", TextMuted: "#646A73", Accent: "#4E46E5",
						RootFill: "#4E46E5", RootText: "#FFFFFF",
						BranchColors: []string{"#4E46E5", "#2563EB", "#0891B2", "#0D9488", "#7C3AED", "#DB2777"},
					},
					{
						ID: "arc-zen", Name: "禅意极简", Mode: "light",
						Background: "#FAF9F7", Surface: "#FFFFFF", Border: "#E4E1DB",
						Text: "#232220", TextMuted: "#726E67", Accent: "#3B3A37",
						RootFill: "#272624", RootText: "#FAF9F7",
						BranchColors: []string{"#3F3F46", "#57534E", "#475569", "#52525B"},
					},
					{
						ID: "midnight-neon", Name: "极夜深空", Mode: "dark",
						Background: "#16181F", Surface: "#1F222D", Border: "#303546",
						Text: "#E8EBF5", TextMuted: "#949CB2", Accent: "#818CF8",
						RootFill: "#6366F1", RootText: "#FFFFFF",
						BranchColors: []string{"#818CF8", "#38BDF8", "#34D399", "#FBBF24", "#F472B6"},
					},
				},
				Spacings: []plugin.MindMapSpacingSpec{
					{ID: "compact", Label: "紧凑", ScaleX: 0.78, ScaleY: 0.76},
					{ID: "standard", Label: "标准", ScaleX: 1.0, ScaleY: 1.0},
					{ID: "spacious", Label: "宽松", ScaleX: 1.32, ScaleY: 1.35},
				},
			},
		},
	}
	manJSON, err := json.Marshal(man)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string][]byte{
		plugin.ManifestFile: manJSON,
		"plugin.wasm":       []byte("\x00asm\x01\x00\x00\x00"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, plugin.Listing{
		ID:      man.ID,
		Name:    man.Name,
		Version: man.Version,
		SHA256:  hex.EncodeToString(sum[:]),
	}
}

func TestMindMapStudioPluginLifecycleAndControls(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1440, 880)
	openSample(t, a, "Studio.arcmd", "# 产品规划\n\n## 核心架构\n- 插件宿主扩展\n- 原生渲染引擎\n\n## 视觉与交互\n- 悬浮工具条\n- 48 种结构\n\n## 交付\n- 单元测试\n- 跨平台构建")
	if !a.folded() {
		a.toggleSidebar()
	}
	toggleDocumentMap(a.doc)
	a.modelChanged()
	tt.Frame()
	tt.Frame()

	// Without plugin installed, floating studio dock must not appear.
	if _, ok := tt.Find("导图结构"); ok {
		t.Fatal("floating studio dock appeared before plugin was installed")
	}

	// Install & enable Mind Map Studio plugin.
	archive, listing := buildTestMindMapStudioZip(t)
	if _, err := a.plugins.InstallArchive(archive, listing); err != nil {
		t.Fatalf("InstallArchive: %v", err)
	}
	a.reloadPlugins()
	tt.Frame()
	tt.Frame()

	// Floating dock buttons should now be mounted.
	if _, ok := tt.Find("导图结构"); !ok {
		t.Fatal("missing floating dock Structure button after enabling plugin")
	}
	if _, ok := tt.Find("主题配色"); !ok {
		t.Fatal("missing floating dock Theme button after enabling plugin")
	}

	// Open Structure popover and pick Org Chart + Timeline + Quick Actions.
	if err := tt.Click("导图结构"); err != nil {
		t.Fatalf("click 导图结构: %v", err)
	}
	tt.Frame()
	if !tt.HasText("思维导图") || !tt.HasText("逻辑图") || !tt.HasText("组织结构图") {
		t.Fatal("structure popover missing expected category headers")
	}
	if err := tt.Click("向下组织结构图 · 矩形 · 折线"); err != nil {
		t.Fatalf("click org-down structure: %v", err)
	}
	tt.Frame()
	if a.prefs.MindMapStructure != "org-down-rect-ortho" {
		t.Fatalf("MindMapStructure = %q; want org-down-rect-ortho", a.prefs.MindMapStructure)
	}

	// Toggle Quick Actions ("···") inside Structure popover.
	if err := tt.Click("更多导图快捷操作"); err != nil {
		t.Fatalf("click quick actions: %v", err)
	}
	tt.Frame()
	if err := tt.Click("紧凑"); err != nil {
		t.Fatalf("click compact spacing: %v", err)
	}
	tt.Frame()
	if a.prefs.MindMapSpacing != "compact" {
		t.Fatalf("MindMapSpacing = %q; want compact", a.prefs.MindMapSpacing)
	}
	if err := tt.Click("记住文档布局"); err != nil {
		t.Fatalf("click remember doc layout: %v", err)
	}
	tt.Frame()
	if !a.prefs.MindMapRememberByDoc || len(a.prefs.MindMapDocLayouts) == 0 {
		t.Fatalf("remember-by-doc not persisted: on=%v map=%+v", a.prefs.MindMapRememberByDoc, a.prefs.MindMapDocLayouts)
	}

	// Switch to Theme popover and select a custom theme.
	if err := tt.Click("主题配色"); err != nil {
		t.Fatalf("click 主题配色: %v", err)
	}
	tt.Frame()
	if err := tt.Click("飞书鸢尾"); err != nil {
		t.Fatalf("click feishu-iris theme: %v", err)
	}
	tt.Frame()
	if a.prefs.MindMapTheme != "feishu-iris" {
		t.Fatalf("MindMapTheme = %q; want feishu-iris", a.prefs.MindMapTheme)
	}
	if err := tt.Click("统一主色"); err != nil {
		t.Fatalf("click monochrome: %v", err)
	}
	tt.Frame()
	if !a.prefs.MindMapMonochrome {
		t.Fatal("MindMapMonochrome not enabled")
	}
	if err := tt.Click("加粗"); err != nil {
		t.Fatalf("click thick line width: %v", err)
	}
	tt.Frame()
	if a.prefs.MindMapLineWidth != "thick" {
		t.Fatalf("MindMapLineWidth = %q; want thick", a.prefs.MindMapLineWidth)
	}

	// Open floating XMind node search bar.
	if err := tt.Click("搜索导图节点"); err != nil {
		t.Fatalf("click node search: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("关闭搜索"); !ok {
		t.Fatal("floating node search bar did not open")
	}
	if err := tt.Click("关闭搜索"); err != nil {
		t.Fatalf("close node search: %v", err)
	}
	tt.Frame()

	// Disabling the plugin removes the floating dock cleanly.
	a.setPluginEnabled(listing.ID, false)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("主题配色"); ok {
		t.Fatal("floating dock remained visible after disabling plugin")
	}

	// Re-enabling brings it back with saved structure & theme.
	a.setPluginEnabled(listing.ID, true)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("主题配色"); !ok {
		t.Fatal("floating dock did not return after re-enabling plugin")
	}
}

func TestMindMapStudioPluginSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render mind map studio snapshots")
	a, tt := newTestApp(t)
	tt.Resize(1480, 900)
	openSample(t, a, "MindMapStudio.arcmd", "# ArcMD 思维导图工作室\n\n## 核心结构\n- 思维导图\n  - 双侧平衡\n  - 矩形 / 胶囊\n- 逻辑图\n  - 向右 / 向左\n- 组织结构图\n  - 向下 / 向上\n- 时间轴\n  - 上下交替\n\n## 主题风格\n- 跟随 Arc Space\n- 多套精选色板\n- 深浅模式自适应\n\n## 效率增强\n- 展开层级\n- 间距调节\n- 文档布局记忆")
	if !a.folded() {
		a.toggleSidebar()
	}
	archive, listing := buildTestMindMapStudioZip(t)
	if _, err := a.plugins.InstallArchive(archive, listing); err != nil {
		t.Fatal(err)
	}
	a.reloadPlugins()
	toggleDocumentMap(a.doc)
	a.doc.mapFraction = 0.62
	a.modelChanged()

	tt.Frame()
	tt.Frame()

	saveShot := func(name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Light mode + Structure popover open (mirrors reference screenshot!)
	if err := tt.Click("导图结构"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	saveShot("studio-structure-light.png")

	// 2. Dark mode + Structure popover + Quick Actions expanded
	if err := tt.Click("更多导图快捷操作"); err != nil {
		t.Fatal(err)
	}
	tt.SetDark(true)
	settle(tt)
	saveShot("studio-structure-dark.png")

	// 3. Light mode + Org Chart + Theme popover open ("飞书鸢尾")
	tt.SetDark(false)
	settle(tt)
	if err := tt.Click("向下组织结构图 · 矩形 · 折线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("主题配色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("飞书鸢尾"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	saveShot("studio-theme-org.png")

	// 4. Timeline + Pill + Curve + Midnight Neon theme (popover closed for clean canvas view)
	if err := tt.Click("极夜深空"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	a.applyPluginMindMapData(map[string]any{
		"structure": "timeline-pill-curve",
		"fit":       true,
	})
	settle(tt)
	if err := tt.Click("主题配色"); err != nil { // close popover
		t.Fatal(err)
	}
	settle(tt)
	saveShot("studio-timeline-midnight.png")

	// 5. XMind Fishbone diagram (light mode, Nordic/Arc Space) + Search bar
	tt.SetDark(false)
	a.applyPluginMindMapData(map[string]any{
		"structure": "fishbone-rect-round",
		"theme":     "feishu-iris",
		"fit":       true,
	})
	settle(tt)
	saveShot("studio-fishbone.png")

	// 6. XMind Tree Chart (pill + rounded elbow)
	a.applyPluginMindMapData(map[string]any{
		"structure": "tree-pill-round",
		"theme":     "arc-space",
		"fit":       true,
	})
	settle(tt)
	saveShot("studio-tree.png")
}
