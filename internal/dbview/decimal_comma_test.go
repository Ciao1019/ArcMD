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

// The same holds for the number of a form.
func TestTypedDecimalCommaInForm(t *testing.T) {
	st := buildTestStore(t)
	if err := st.AddView(database.ViewConfig{
		ID: "view_form", Name: "Form", Type: database.ViewForm, Form: &database.FormViewConfig{SubmitText: "提交需求"},
	}, true); err != nil {
		t.Fatal(err)
	}
	_, tt, _, created, _ := makeTesterWithOptions(t, st, nil)
	clickRole(t, tt, ui.RoleTextField, "名称")
	tt.Type("One")
	tt.Frame()
	clickRole(t, tt, ui.RoleTextField, "权重")
	tt.Type("1,5")
	tt.Frame()
	clickRole(t, tt, ui.RoleButton, "提交需求")
	if len(*created) != 1 {
		t.Fatalf("the form was not accepted: %v", tt.Texts())
	}
	if got := (*created)[0].Props["prop_score"]; got.Number != 1.5 {
		t.Fatalf("the record has %v", got.Number)
	}
}

// And for the number that a filter compares with.
func TestTypedDecimalCommaInFilter(t *testing.T) {
	st := buildFilterInputTestStore(t)
	vc := st.Database().Views[0].Clone()
	vc.Filter = &database.FilterGroup{Conjunction: "and", Rules: []database.FilterRule{
		{ID: "fr_qty", PropertyID: "prop_qty", Op: database.OpGTE},
	}}
	if err := st.UpdateView(vc); err != nil {
		t.Fatal(err)
	}
	state, tt, _, _, _ := makeTester(t, st)
	if err := tt.Click("筛选 (1)"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickFilterValueField(t, tt)
	for _, r := range "1,5" {
		tt.Type(string(r))
		tt.Frame()
		tt.Frame()
	}
	if got := state.FilterDrafts["fr_qty"]; got != "1,5" {
		t.Fatalf("the field shows %q", got)
	}
	if got := state.ActiveView().Filter.Rules[0].Value.Number; got != 1.5 {
		t.Fatalf("the filter compares with %v", got)
	}
	// The quantities are 1, 2 and 3.
	if tt.HasText("计划开发") || !tt.HasText("界面设计") || !tt.HasText("质量验收") {
		t.Fatalf("wrong records: %v", tt.Texts())
	}
}
