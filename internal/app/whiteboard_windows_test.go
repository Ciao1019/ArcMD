package app

import (
	"os"
	"syscall"
	"testing"
)

// While a sync or a virus scanner has the file of a board, nobody else can read
// it. The board opens with all it has once the other is done, though its file
// did not change.
func TestEmbeddedBoardLockedForAMoment(t *testing.T) {
	b := embedBoard(t, boardFile, boardFile, boardWith(t, "one", "two"))
	b.a.wbCache = nil
	name, err := syscall.UTF16PtrFromString(b.full)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, lock := os.ReadFile(b.full)
	_, _, before := b.a.loadWhiteboardFor(b.a.doc, boardFile)
	opened := b.open()
	_, after := os.ReadFile(b.full)
	closed := syscall.CloseHandle(h)
	if opened {
		t.Errorf("a board that cannot be read opens: reading the file gives %v and then %v, loading the board %v, unlocking %v", lock, after, before, closed)
	}
	settle(b.tt)
	if !b.open() {
		t.Fatal("the board does not open now that it can be read")
	}
	b.draw(40, nil)
	b.want("one", "two", "rectangle")
}
