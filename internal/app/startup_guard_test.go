package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/ui"
)

func TestStartupGuardRecoversFromPreviousRestoreCrash(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "docs"),
		StartupGuard: true,
	}

	// First run creates Welcome.md and arms startup.pending until the first frame finishes.
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	guardPath := filepath.Join(cfg.ConfigDir, "startup.pending")
	if _, err := os.Stat(guardPath); err != nil {
		t.Fatalf("expected startup.pending before first frame: %v", err)
	}
	if a.doc == nil || a.doc.rel != "Welcome.md" {
		t.Fatalf("expected Welcome.md restored on first run, got %+v", a.doc)
	}

	tt := ui.NewTester(a.View, 1240, 800)
	tt.Frame()
	if _, err := os.Stat(guardPath); !os.IsNotExist(err) {
		t.Fatalf("expected startup.pending cleared after first frame, stat err=%v", err)
	}

	// Simulate a crash during startup restore: lastOpen and split are configured,
	// and startup.pending was left behind before a frame could complete.
	sp := a.state.ActiveSpace()
	if err := vault.Write(sp.Root, "Heavy.md", "# Heavy\n\nBody\n"); err != nil {
		t.Fatalf("write Heavy.md: %v", err)
	}
	sp.LastOpen = "Heavy.md"
	sp.Split = &space.Split{
		Shown: true,
		Panes: []space.SplitPane{
			{Space: sp.ID, Path: "Welcome.md", Share: 0.5},
			{Space: sp.ID, Path: "Heavy.md", Share: 0.5},
		},
	}
	if err := a.store.Save(a.state); err != nil {
		t.Fatalf("save state: %v", err)
	}
	if err := os.WriteFile(guardPath, []byte("Heavy.md"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	// Next launch sees startup.pending, skips restoring the crashing doc/split,
	// clears them from state, removes the sentinel, and queues a notice.
	recovered, err := New(cfg)
	if err != nil {
		t.Fatalf("recovered New: %v", err)
	}
	if recovered.doc != nil {
		t.Fatalf("expected startup restore skipped after crash sentinel, got %q", recovered.doc.rel)
	}
	if recovered.split != nil {
		t.Fatalf("expected split restore skipped after crash sentinel")
	}
	if _, err := os.Stat(guardPath); !os.IsNotExist(err) {
		t.Fatalf("expected startup.pending removed during recovery, err=%v", err)
	}
	if act := recovered.state.ActiveSpace(); act.LastOpen != "" || act.Split != nil {
		t.Fatalf("expected LastOpen and Split cleared, got lastOpen=%q split=%+v", act.LastOpen, act.Split)
	}

	tt2 := ui.NewTester(recovered.View, 1240, 800)
	tt2.Frame()
	if !tt2.HasText("上次启动时恢复文档发生异常，已跳过自动恢复。") {
		t.Fatal("expected recovery notice toast after skipped restore")
	}

	// Opening a document afterwards works normally and restores cleanly on the next launch.
	recovered.open("Welcome.md")
	next, err := New(cfg)
	if err != nil {
		t.Fatalf("next New: %v", err)
	}
	if next.doc == nil || next.doc.rel != "Welcome.md" {
		t.Fatalf("expected normal restore on subsequent launch, got %+v", next.doc)
	}
	tt3 := ui.NewTester(next.View, 1240, 800)
	tt3.Frame()
	if _, err := os.Stat(guardPath); !os.IsNotExist(err) {
		t.Fatalf("expected startup.pending cleared on subsequent normal launch, err=%v", err)
	}
}

func TestStartupLastOpenCalloutTableDocumentRendersCleanly(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "docs"),
		StartupGuard: true,
	}
	seed, err := New(cfg)
	if err != nil {
		t.Fatalf("seed New: %v", err)
	}
	ttSeed := ui.NewTester(seed.View, 1240, 800)
	ttSeed.Frame()

	var md strings.Builder
	md.WriteString("# 大型技术文档\n\n")
	md.WriteString("> [!NOTE]\n> 关键字段表\n>\n> | 字段 | 类型 | 说明 |\n> | --- | --- | --- |\n> | id | string | 主键 |\n\n")
	for range 76 {
		md.WriteString("| ColA | ColB | ColC |\n| --- | --- | --- |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n\n")
	}
	sp := seed.state.ActiveSpace()
	if err := vault.Write(sp.Root, "LargeReport.md", md.String()); err != nil {
		t.Fatalf("write LargeReport.md: %v", err)
	}
	sp.LastOpen = "LargeReport.md"
	if err := seed.store.Save(seed.state); err != nil {
		t.Fatalf("save state: %v", err)
	}

	restarted, err := New(cfg)
	if err != nil {
		t.Fatalf("restarted New: %v", err)
	}
	if restarted.doc == nil || restarted.doc.rel != "LargeReport.md" {
		t.Fatalf("expected LargeReport.md restored, got %+v", restarted.doc)
	}
	tt := ui.NewTester(restarted.View, 1240, 800)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(cfg.ConfigDir, "startup.pending")); !os.IsNotExist(err) {
		t.Fatalf("expected startup.pending cleared after clean render, err=%v", err)
	}
}
