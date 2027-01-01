package app

import "testing"

// Numbers that the command line or an agent writes as text read like typed ones.
func TestRecordNumbersWithCommas(t *testing.T) {
	cfg := testControlConfig(t)
	mustControl(t, cfg, "space.create", map[string]any{"name": "Work", "switch": true})
	mustControl(t, cfg, "database.schema", map[string]any{"op": "create", "path": "Tasks.db.md", "title": "Tasks", "sourceType": "folder",
		"properties": []any{map[string]any{"name": "Points", "type": "number"}}})
	mustControl(t, cfg, "database.records", map[string]any{"op": "add", "path": "Tasks.db.md", "title": "Ship"})
	for typed, want := range map[string]float64{
		"1,5": 1.5, "0,125": .125, "1.234,56": 1234.56, "12,5%": .125, "1,234": 1234, "$1,234.5": 1234.5, "8": 8,
	} {
		mustControl(t, cfg, "database.records", map[string]any{"op": "update", "path": "Tasks.db.md", "record": "Ship",
			"fields": map[string]any{"Points": typed}})
		res, _ := mustControl(t, cfg, "database.records", map[string]any{"op": "query", "path": "Tasks.db.md"})
		fields := res["records"].([]any)[0].(map[string]any)["fields"].(map[string]any)
		if fields["Points"] != want {
			t.Errorf("%q is stored as %v, want %v", typed, fields["Points"], want)
		}
	}
}
