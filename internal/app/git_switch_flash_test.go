package app

import (
	"testing"
)

// Issue #578: switching between spaces that use Git must not show the
// "Git isn't turned on" start card while the new repository is being read.
func TestGitSwitchDoesNotShowStartCardWhileReading(t *testing.T) {
	gitFor(t, gitEach)
	d := newGitWays(t, gitEach)
	d.show()
	if !d.a.gitPanel.snap.IsRepo {
		t.Fatalf("expected the first space to have a repository")
	}

	var held func() func()
	d.a.gitPanel.background = func(work func() func()) { held = work }
	t.Cleanup(func() { d.a.gitPanel.background = nil })

	d.a.switchSpace(d.work.ID)
	if d.a.gitPanel.reading == 0 || held == nil {
		t.Fatalf("expected the new space's repository read to be in flight")
	}
	d.tt.Frame()
	if d.tt.HasText("还没有开启 Git") || d.tt.HasText("开启 Git") {
		t.Fatalf("start card showed while reading the new repository: %v", d.tt.Texts())
	}

	held()()
	d.settle()
	if d.a.gitPanel.reading != 0 || !d.a.gitPanel.snap.IsRepo {
		t.Fatalf("expected the new repository to be read, reading=%d repo=%v", d.a.gitPanel.reading, d.a.gitPanel.snap.IsRepo)
	}
	d.lacks("还没有开启 Git")
}
