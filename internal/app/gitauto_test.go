package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/spacegit"
)

func enableGitAutoCommit(a *App, minutes int) {
	a.prefs.GitAutoCommit = true
	a.prefs.GitAutoCommitInterval = minutes
	a.gitAutoCommitChanged()
}

func gitHeadAndChanges(t *testing.T, root string) (string, int) {
	t.Helper()
	snap, err := spacegit.Status(root)
	if err != nil {
		t.Fatal(err)
	}
	return snap.HeadHash, len(snap.Changes)
}

func TestGitAutoCommitOffByDefaultAndOnInterval(t *testing.T) {
	d := newGitDemo(t)
	d.changes(3)
	d.show()
	head := d.a.gitPanel.snap.HeadHash
	remote := d.remoteHead("main")

	// Off by default: time passing leaves changes alone.
	if d.a.prefs.GitAutoCommit || d.a.prefs.GitAutoCommitInterval != 0 {
		t.Fatalf("auto-commit must be off by default: %+v", d.a.prefs)
	}
	d.tt.Advance(2 * time.Hour)
	d.tt.Frame()
	if got, changes := gitHeadAndChanges(t, d.root); got != head || changes == 0 {
		t.Fatalf("auto-commit ran while off: head %s, changes %d", got, changes)
	}

	enableGitAutoCommit(d.a, 5)
	d.tt.Frame()
	d.tt.Advance(5*time.Minute - time.Second)
	d.tt.Frame()
	if got, _ := gitHeadAndChanges(t, d.root); got != head {
		t.Fatalf("auto-commit ran before the interval: %s", got)
	}
	d.tt.Advance(time.Second)
	settleGit(d.tt)

	got, changes := gitHeadAndChanges(t, d.root)
	if got == head || changes != 0 {
		t.Fatalf("expected a new commit and no changes, got %s with %d changes", got, changes)
	}
	tl, err := spacegit.BuildTimeline(d.root, 1)
	if err != nil || len(tl.Nodes) != 1 || tl.Nodes[0].Title != i18n.T("自动提交") {
		t.Fatalf("expected the auto commit title, got %+v, %v", tl.Nodes, err)
	}
	if d.remoteHead("main") != remote {
		t.Fatal("auto-commit must not push")
	}

	// Nothing changed: the next interval does not make an empty commit.
	d.tt.Advance(5 * time.Minute)
	settleGit(d.tt)
	if again, _ := gitHeadAndChanges(t, d.root); again != got {
		t.Fatalf("made an empty auto commit: %s -> %s", got, again)
	}
}

func TestGitAutoCommitAllRepositories(t *testing.T) {
	for _, way := range []gitOwner{gitEach, gitShared} {
		t.Run(map[gitOwner]string{gitEach: "each", gitShared: "shared"}[way], func(t *testing.T) {
			d := newGitWays(t, way)
			d.changes(2)
			writeGitTestDoc(t, d.work.Root, "工作清单.md", gitLines("工作清单", 9))
			writeGitTestDoc(t, d.books.Root, "读书清单.md", gitLines("读书清单", 9))

			var roots []string
			for _, sp := range []*space.Space{d.home, d.work, d.books} {
				root, _ := d.a.gitPlaceOf(sp)
				if root != "" && !slices.Contains(roots, root) {
					roots = append(roots, root)
				}
			}
			before := map[string]string{}
			for _, root := range roots {
				head, changes := gitHeadAndChanges(t, root)
				if changes == 0 {
					t.Fatalf("expected changes in %s", root)
				}
				before[root] = head
			}

			enableGitAutoCommit(d.a, 5)
			d.tt.Frame()
			d.tt.Advance(5 * time.Minute)
			settleGit(d.tt)
			d.settle()

			for _, root := range roots {
				head, changes := gitHeadAndChanges(t, root)
				if head == before[root] || changes != 0 {
					t.Fatalf("%s was not auto-committed: %s -> %s, %d changes", root, before[root], head, changes)
				}
				tl, err := spacegit.BuildTimeline(root, 1)
				if err != nil || len(tl.Nodes) != 1 || tl.Nodes[0].Title != i18n.T("自动提交") {
					t.Fatalf("%s: expected an auto commit, got %+v, %v", root, tl.Nodes, err)
				}
			}
		})
	}
}

func TestGitAutoCommitSkipsMergeAndRunningOperations(t *testing.T) {
	t.Run("pending merge", func(t *testing.T) {
		d := newGitDemo(t)
		d.conflict()
		if d.a.gitPanel.snap.PendingMerge == nil {
			t.Fatal("expected a pending merge")
		}
		head := d.a.gitPanel.snap.HeadHash
		enableGitAutoCommit(d.a, 5)
		d.tt.Frame()
		d.tt.Advance(5 * time.Minute)
		settleGit(d.tt)
		snap, err := spacegit.Status(d.root)
		if err != nil {
			t.Fatal(err)
		}
		if snap.PendingMerge == nil || snap.HeadHash != head {
			t.Fatalf("auto-commit changed a merge waiting for decisions: head %s -> %s, pending %v", head, snap.HeadHash, snap.PendingMerge != nil)
		}
	})

	t.Run("running operation", func(t *testing.T) {
		d := newGitDemo(t)
		d.changes(2)
		d.show()
		d.a.gitPanel.ensure()
		head := d.a.gitPanel.snap.HeadHash
		d.a.gitPanel.running[d.root] = 1
		enableGitAutoCommit(d.a, 5)
		d.tt.Frame()
		d.tt.Advance(5 * time.Minute)
		settleGit(d.tt)
		if got, changes := gitHeadAndChanges(t, d.root); got != head || changes == 0 {
			t.Fatalf("auto-commit ran during another operation: head %s, changes %d", got, changes)
		}
		delete(d.a.gitPanel.running, d.root)
		d.tt.Advance(5 * time.Minute)
		settleGit(d.tt)
		if got, changes := gitHeadAndChanges(t, d.root); got == head || changes != 0 {
			t.Fatalf("auto-commit did not run after the operation ended: head %s, changes %d", got, changes)
		}
	})
}

func TestGitAutoCommitSavesOpenDocument(t *testing.T) {
	d := newGitDemo(t)
	d.a.prefs.NoAutosave = true
	d.show()
	d.a.doc.ed.ReplaceText(nil, "要自动提交的话。")
	if !d.a.doc.hasUnsavedChanges() {
		t.Fatal("expected unsaved edits")
	}
	if strings.Contains(d.read(gitDemoMinutes), "要自动提交的话。") {
		t.Fatal("autosave must be off for this test")
	}
	head := d.a.gitPanel.snap.HeadHash
	enableGitAutoCommit(d.a, 5)
	d.tt.Frame()
	d.tt.Advance(5 * time.Minute)
	settleGit(d.tt)
	d.settle()
	if d.a.doc.hasUnsavedChanges() {
		t.Fatal("auto-commit left the open document unsaved")
	}
	if !strings.Contains(d.read(gitDemoMinutes), "要自动提交的话。") {
		t.Fatalf("the open document was not saved before auto-commit: %q", d.read(gitDemoMinutes))
	}
	if got, changes := gitHeadAndChanges(t, d.root); got == head || changes != 0 {
		t.Fatalf("expected the saved document committed, got head %s, %d changes", got, changes)
	}
}

func TestGitAutoCommitSettingsAndCommand(t *testing.T) {
	a, tt := newTestApp(t)
	a.openSettings(tabSpaces)
	settle(tt)
	scrollSettingsTo(t, tt, "自动提交本地改动")
	if !tt.HasText("自动提交本地改动") {
		t.Fatalf("missing auto-commit setting: %v", tt.Texts())
	}
	if err := tt.Click("自动提交本地改动"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if saved, err := a.prefStore.Load(); err != nil || !saved.GitAutoCommit {
		t.Fatalf("auto-commit setting not saved: %+v, %v", saved, err)
	}
	scrollSettingsTo(t, tt, "自动提交间隔")
	if !tt.HasText("每 15 分钟") {
		t.Fatalf("missing default interval: %v", tt.Texts())
	}
	if err := tt.Click("每 15 分钟"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("每 30 分钟"); err != nil {
		t.Fatalf("missing interval choices: %v", err)
	}
	settle(tt)
	if saved, err := a.prefStore.Load(); err != nil || saved.GitAutoCommitInterval != 30 {
		t.Fatalf("auto-commit interval not saved: %+v, %v", saved, err)
	}

	a.settingsOpen = false
	a.modelChanged()
	settle(tt)
	a.openPalette()
	tt.Frame()
	tt.Type("自动提交设置")
	settle(tt)
	if err := tt.Click("Git：自动提交设置…"); err != nil {
		t.Fatalf("auto-commit command missing: %v", err)
	}
	settle(tt)
	if !a.settingsOpen || a.settingsTab != tabSpaces {
		t.Fatalf("command did not open the space settings: open=%v tab=%q", a.settingsOpen, a.settingsTab)
	}
}
