package whiteboard

import (
	"strings"
	"testing"
)

// An arrow keeps the heads it was given when the board is saved and read again.
func TestArrowheadsSurviveSaving(t *testing.T) {
	for _, tc := range []struct{ start, end Arrowhead }{
		{ArrowNone, ArrowNone},
		{ArrowNone, ArrowOpen},
		{ArrowNone, ArrowTriangle},
		{ArrowOpen, ArrowNone},
		{ArrowTriangle, ArrowOpen},
	} {
		s := NewScene()
		el := NewElement(KindArrow, 0, 0, 260, 40)
		el.StartArrowhead, el.EndArrowhead = tc.start, tc.end
		s.Elements = append(s.Elements, el)
		saved, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		again, err := Decode(saved)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.Elements[0]; got.StartArrowhead != tc.start || got.EndArrowhead != tc.end {
			t.Errorf("the heads %q and %q are %q and %q after saving", tc.start, tc.end, got.StartArrowhead, got.EndArrowhead)
		}
	}
}

// Excalidraw writes null for an arrow without a head. A board that does not
// tell keeps the usual one, and a line has none.
func TestArrowheadsOfOtherBoards(t *testing.T) {
	for heads, want := range map[string]Arrowhead{
		``:                     ArrowOpen,
		`,"endArrowhead":null`: ArrowNone,
		`,"startArrowhead":null,"endArrowhead":null`: ArrowNone,
		`,"endArrowhead":""`:                         ArrowNone,
		`,"endArrowhead":"triangle"`:                 ArrowTriangle,
		`,"startArrowhead":"arrow"`:                  ArrowNone,
	} {
		board := `{"type":"excalidraw","version":2,"elements":[{"id":"a","type":"arrow","x":0,"y":0,"width":100,"height":0,"strokeColor":"ink","strokeWidth":2,"seed":1,"version":1` + heads + `}]}`
		s, err := Decode(board)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Elements[0].EndArrowhead; got != want {
			t.Errorf("%s: the arrow ends in %q, want %q", heads, got, want)
		}
	}
	s := NewScene()
	s.Elements = append(s.Elements, NewElement(KindLine, 0, 0, 10, 10))
	if saved, err := s.Encode(); err != nil || strings.Contains(saved, "endArrowhead") {
		t.Errorf("a line is saved as %s (%v)", saved, err)
	}
}

// A head that is not text is an error, like any other field of the wrong type,
// so that saving the board does not replace it.
func TestArrowheadOfTheWrongTypeIsAnError(t *testing.T) {
	for _, head := range []string{`5`, `true`, `{}`, `["arrow"]`} {
		element := `{"id":"a","type":"arrow","width":100,"endArrowhead":` + head + `}`
		if _, err := Decode(`{"type":"excalidraw","version":2,"elements":[` + element + `]}`); err == nil {
			t.Errorf("a board with the head %s is read", head)
		}
		if _, ok := DecodeClipboard(`{"type":"excalidraw/clipboard","elements":[` + element + `]}`); ok {
			t.Errorf("copied elements with the head %s are read", head)
		}
	}
}
