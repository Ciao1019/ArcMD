package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Issue #557: cloud-sync deletes on Android must use the recent-deleted bin
// instead of calling the unsupported system trash API.
func TestPhonePluginTrashUsesRecentDeleted(t *testing.T) {
	a, _ := newTestApp(t)
	a.cfg.Phone = true
	sp := a.state.ActiveSpace()
	if sp == nil {
		t.Fatal("expected an active space")
	}
	const rel = "同步删除说明.md"
	full := filepath.Join(sp.Root, filepath.FromSlash(rel))
	if err := os.WriteFile(full, []byte("# 说明\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	called := false
	a.trashFile = func(string) error { called = true; return errors.ErrUnsupported }
	if err := a.trashPluginFile(sp.ID, sp.Name, sp.Root, rel); err != nil {
		t.Fatalf("phone plugin trash failed: %v", err)
	}
	if called {
		t.Fatal("phone plugin trash called the system trash")
	}
	if _, err := os.Lstat(full); !os.IsNotExist(err) {
		t.Fatalf("expected the synced file to be removed, stat err=%v", err)
	}
	items, err := a.bin.List(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Path != rel {
		t.Fatalf("expected the file in recent deleted, got %+v", items)
	}
}
