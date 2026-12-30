package dbview_test

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/egoist/mygo/ui"
)

// A decimal comma typed into a number cell counts, as in an imported CSV file.
func TestTypedDecimalCommaInNumberCell(t *testing.T) {
	for _, tc := range []struct {
		typed string
		want  float64
	}{
		{"2.5", 2.5},
		{"1,234", 1234},
		{"1,5", 1.5},
		{"0,125", 0.125},
		{"1.234,56", 1234.56},
	} {
		t.Run(tc.typed, func(t *testing.T) {
			st := buildTestStore(t)
			state, tt, _, _, _ := makeTester(t, st)
			var id string
			for _, rec := range st.Records() {
				if rec.Props["prop_owner"].Text == "Alice" {
					id = rec.ID
				}
			}
			if err := tt.Click("Alice"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Key(0, ui.KeyLeft)
			tt.Frame()
			for _, r := range tc.typed {
				tt.Type(string(r))
				tt.Frame()
			}
			if !state.Editing.Peek() || state.EditText != tc.typed {
				t.Fatalf("not typing in the cell: %v %q", state.Editing.Peek(), state.EditText)
			}
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			got := st.Record(id).Props["prop_score"]
			if got.Kind != database.ValNumber || got.Number != tc.want {
				t.Fatalf("typed %q, the cell has %v", tc.typed, got.Number)
			}
		})
	}
}
