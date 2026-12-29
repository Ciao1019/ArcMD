//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Windows renames no file that another program has open. A new document gets the
// name of its title once that is over.
func TestTitleNamesAFileThatWasInUse(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	a.renaming, a.renameSpace = a.doc.rel, a.doc.space.ID // so that it is saved first
	tt.Type("Plan")
	settle(tt)
	held, err := os.Open(filepath.Join(root(a), untitled+".md"))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	a.renaming = ""
	a.modelChanged()
	settle(tt)
	if a.doc.rel != untitled+".md" || a.doc.hasUnsavedChanges() {
		t.Fatalf("setup: the file is %q", a.doc.rel)
	}
	held.Close()
	tt.Advance(2 * time.Second)
	settle(tt)
	if a.doc.rel != "Plan.md" {
		t.Errorf("the file is %q, want Plan.md", a.doc.rel)
	}
}
