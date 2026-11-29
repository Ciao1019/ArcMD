package tex

import (
	"strings"
	"testing"
)

func TestArrayColumnAlignmentAndRules(t *testing.T) {
	b := layout(t, `\begin{array}{l|c|r} aa & bb & cc \\ \hline x & y & z \end{array}`)
	if got := strings.Join(texts(b), ""); got != "aabbccxyz" {
		t.Fatalf("array text = %q", got)
	}
	var glyphs []Op
	var horizontal, vertical []Op
	for _, op := range b.Ops {
		switch {
		case op.Kind == "text":
			glyphs = append(glyphs, op)
		case op.Kind == "rule" && op.W > op.H:
			horizontal = append(horizontal, op)
		case op.Kind == "rule":
			vertical = append(vertical, op)
		}
	}
	if len(horizontal) != 1 || len(vertical) != 2 {
		t.Fatalf("wanted two vertical rules and one hline, got %+v, %+v", vertical, horizontal)
	}
	// The shorter cell stays at the left, advances halfway, or advances by a full letter.
	letter := glyphs[1].X - glyphs[0].X
	for j, offset := range []float32{0, letter / 2, letter} {
		if dx := glyphs[6+j].X - glyphs[2*j].X; dx < offset-0.001 || dx > offset+0.001 {
			t.Errorf("column %d is misaligned by %g; want %g", j, dx, offset)
		}
	}
	h := horizontal[0]
	if h.W != b.W || h.Y <= glyphs[0].Y+4 || h.Y+h.H >= glyphs[6].Y-16 {
		t.Fatalf("hline must span the grid between rows: %+v", h)
	}
	for j, v := range vertical {
		if v.X <= glyphs[2*j+1].X+10 || v.X+v.W >= glyphs[2*j+2].X || v.Y != -b.Ascent || v.H != b.Ascent+b.Descent {
			t.Fatalf("vertical rule does not separate the columns: %+v", v)
		}
	}
}

func TestArrayOuterAndRepeatedRules(t *testing.T) {
	b := layout(t, `\begin{array}{|c||c|}\hline\hline a & b \\ \hline\end{array}`)
	if strings.Join(texts(b), "") != "ab" || kinds(b, "rule") != 7 {
		t.Fatalf("bad outer or repeated rules: %+v", b.Ops)
	}
}
