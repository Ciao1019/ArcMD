package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

func TestExtractMarkdownTasksSkipsCodeAndFrontmatter(t *testing.T) {
	md := `---
title: Plan
todo: "- [ ] not a task"
---
# Sprint Plan

- [ ] Finish **dashboard** design
  - [x] Review [[Ideas|创意清单]] and [spec](https://example.com)
* [X] Run ` + "`go test`" + `
1. [ ] Publish release notes
- [ ]   

` + "```markdown\n- [ ] inside fenced code\n```\n" + `
~~~
- [ ] inside tilde fence
~~~

> - [ ] Quoted follow-up
`
	mod := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	got := ExtractMarkdownTasks("Sprint.md", md, mod)
	if len(got) != 5 {
		t.Fatalf("got %d tasks: %+v", len(got), got)
	}
	want := []struct {
		text    string
		checked bool
		idx     int
	}{
		{"Finish dashboard design", false, 0},
		{"Review 创意清单 and spec", true, 1},
		{"Run go test", true, 2},
		{"Publish release notes", false, 3},
		{"Quoted follow-up", false, 5}, // ordinal 4 was the empty task line
	}
	for i, w := range want {
		if got[i].Text != w.text || got[i].Checked != w.checked || got[i].TaskIndex != w.idx {
			t.Errorf("task[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestToggleMarkdownTaskPreservesFormat(t *testing.T) {
	md := "# Todo\r\n\r\n- [ ] First item\r\n  - [X] Second item\r\n"
	tasks := ExtractMarkdownTasks("Todo.md", md, time.Now())
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks", len(tasks))
	}
	updated, ok := ToggleMarkdownTask(md, tasks[0].Line, tasks[0].TaskIndex, true)
	if !ok {
		t.Fatal("toggle first failed")
	}
	if !strings.Contains(updated, "- [x] First item\r\n") {
		t.Fatalf("unexpected updated text: %q", updated)
	}
	updated2, ok := ToggleMarkdownTask(updated, tasks[1].Line, tasks[1].TaskIndex, false)
	if !ok {
		t.Fatal("toggle second failed")
	}
	if !strings.Contains(updated2, "  - [ ] Second item\r\n") {
		t.Fatalf("unexpected updated2 text: %q", updated2)
	}
}

func TestExtractDocumentTasks(t *testing.T) {
	doc := model.New()
	t1 := model.NewBlock("task", "Draft outline")
	t2 := model.NewBlock("task", "Ship v1")
	t2.Checked = true
	doc.Blocks = []*model.Block{
		model.NewBlock("heading", "Roadmap"),
		t1,
		t2,
	}
	tasks := ExtractDocumentTasks("Roadmap.arcmd", doc, time.Now())
	if len(tasks) != 2 {
		t.Fatalf("got %d tasks", len(tasks))
	}
	if tasks[0].Text != "Draft outline" || tasks[0].Checked || tasks[0].BlockID != t1.ID {
		t.Errorf("task[0] = %+v", tasks[0])
	}
	if tasks[1].Text != "Ship v1" || !tasks[1].Checked || tasks[1].BlockID != t2.ID {
		t.Errorf("task[1] = %+v", tasks[1])
	}
}

func TestScanSpaceCachesAndSorts(t *testing.T) {
	root := t.TempDir()
	if err := vault.Write(root, "Older.md", "- [ ] Old task\n"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Write(root, "Newer.md", "- [ ] New task\n- [x] Done task\n"); err != nil {
		t.Fatal(err)
	}
	olderTime := time.Now().Add(-2 * time.Hour)
	newerTime := time.Now().Add(-5 * time.Minute)
	os.Chtimes(filepath.Join(root, "Older.md"), olderTime, olderTime)
	os.Chtimes(filepath.Join(root, "Newer.md"), newerTime, newerTime)

	tree, err := vault.Tree(root)
	if err != nil {
		t.Fatal(err)
	}
	tasks, cache := ScanSpace(root, nil, tree, nil)
	if len(tasks) != 3 {
		t.Fatalf("got %d tasks: %+v", len(tasks), tasks)
	}
	if tasks[0].Path != "Newer.md" || tasks[0].Text != "New task" || tasks[2].Path != "Older.md" {
		t.Fatalf("unexpected task order: %+v", tasks)
	}
	open, done := CountTasks(tasks)
	if open != 2 || done != 1 {
		t.Fatalf("counts = %d/%d, want 2/1", open, done)
	}

	// Second scan reuses cache cleanly.
	tasks2, _ := ScanSpace(root, nil, tree, cache)
	if len(tasks2) != 3 {
		t.Fatalf("cached scan = %d", len(tasks2))
	}

	// PinnedEntries resolves both pinned docs and folders.
	if err := vault.Write(root, "Work/Spec.md", "# Spec\n"); err != nil {
		t.Fatal(err)
	}
	tree, _ = vault.Tree(root)
	sp := &space.Space{Pins: []string{"Work", "Newer.md", "Missing.md"}}
	pins := PinnedEntries(sp, tree)
	if len(pins) != 2 || !pins[0].Node.Dir || pins[0].DocCount != 1 || pins[0].Latest != "Work/Spec.md" || pins[1].Node.Path != "Newer.md" {
		t.Fatalf("pins = %+v", pins)
	}
}

func TestRecentDocsOrderedByOpenTime(t *testing.T) {
	base := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	docs := []*vault.Node{
		{Name: "NewestMod.md", Path: "NewestMod.md", Modified: base.Add(-1 * time.Minute)},
		{Name: "OldModOpenedLast.md", Path: "OldModOpenedLast.md", Modified: base.Add(-48 * time.Hour)},
		{Name: "MidModOpenedFirst.md", Path: "MidModOpenedFirst.md", Modified: base.Add(-10 * time.Hour)},
		{Name: "UnopenedOld.md", Path: "UnopenedOld.md", Modified: base.Add(-24 * time.Hour)},
	}
	opened := map[string]int64{
		"MidModOpenedFirst.md": base.Add(-20 * time.Minute).UnixNano(),
		"OldModOpenedLast.md":  base.Add(-2 * time.Minute).UnixNano(),
	}
	got := RecentDocs(docs, opened, 0)
	want := []string{"OldModOpenedLast.md", "MidModOpenedFirst.md", "NewestMod.md", "UnopenedOld.md"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Path != w {
			t.Errorf("got[%d] = %q, want %q", i, got[i].Path, w)
		}
	}
}

func TestCountWordsAndComputeStats(t *testing.T) {
	if got := CountWords("Hello world 你好世界 2026"); got != 7 {
		t.Fatalf("CountWords = %d, want 7", got)
	}
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	tree := []*vault.Node{
		{Name: "Notes", Path: "Notes", Dir: true, Children: []*vault.Node{
			{Name: "A.md", Path: "Notes/A.md", Modified: now.Add(-2 * time.Hour)},
		}},
		{Name: "Board.excalidraw.svg", Path: "Board.excalidraw.svg", Modified: now.Add(-20 * 24 * time.Hour)},
	}
	docs := []*vault.Node{tree[0].Children[0], tree[1]}
	pins := []PinnedEntry{{Node: docs[0]}}
	tasks := []Task{{Path: "Notes/A.md", Checked: false}, {Path: "Notes/A.md", Checked: true}}
	cache := map[string]CacheEntry{"Notes/A.md": {Words: 120}}
	st := ComputeStats(tree, docs, pins, tasks, cache, nil, now)
	if st.TotalDocs != 2 || st.MarkdownDocs != 1 || st.BoardDocs != 1 || st.Folders != 1 || st.PinnedCount != 1 || st.TotalWords != 120 || st.OpenTasks != 1 || st.DoneTasks != 1 || st.Recent7Days != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	// Live words overlay disk cache.
	st2 := ComputeStats(tree, docs, pins, tasks, cache, map[string]int{"Notes/A.md": 250}, now)
	if st2.TotalWords != 250 {
		t.Fatalf("live words not overlaid: %d", st2.TotalWords)
	}
}

func TestComputeActivity(t *testing.T) {
	now := time.Date(2026, 11, 27, 15, 0, 0, 0, time.UTC) // Friday
	docs := []*vault.Node{
		{Name: "A.md", Path: "A.md", Modified: now.Add(-2 * time.Hour)},
		{Name: "B.md", Path: "B.md", Modified: now.Add(-1 * time.Hour)},
		{Name: "C.md", Path: "C.md", Modified: now.AddDate(0, 0, -1)},
		{Name: "D.md", Path: "D.md", Modified: now.AddDate(0, 0, -10)},
	}
	opened := map[string]int64{
		"A.md": now.UnixNano(), // same day + same doc deduplicates
	}
	act := ComputeActivity(docs, opened, Stats{Recent7Days: 3, TotalWords: 420}, now, 12)
	if len(act.Days) != 12*7 || act.Weeks != 12 {
		t.Fatalf("unexpected grid size: %d weeks=%d", len(act.Days), act.Weeks)
	}
	if act.ActiveDays != 3 || act.StreakDays != 2 || act.WeekUpdated != 3 || act.TotalWords != 420 {
		t.Fatalf("unexpected activity summary: active=%d streak=%d week=%d words=%d", act.ActiveDays, act.StreakDays, act.WeekUpdated, act.TotalWords)
	}
	todayCount := 0
	futureCount := 0
	for _, d := range act.Days {
		if d.Today {
			todayCount = d.Count
			if d.Level != 2 {
				t.Fatalf("expected level 2 for 2 docs today, got %d", d.Level)
			}
		}
		if d.Future {
			futureCount++
		}
	}
	if todayCount != 2 || futureCount != 2 { // Sat + Sun after Friday
		t.Fatalf("todayCount=%d futureCount=%d", todayCount, futureCount)
	}
}
