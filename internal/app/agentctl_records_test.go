package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// taskDatabase creates Work/Tasks.db.md with one record and returns its file.
func taskDatabase(t *testing.T, title, body string) (Config, string) {
	t.Helper()
	cfg := testControlConfig(t)
	sp, _ := mustControl(t, cfg, "space.create", map[string]any{"name": "Work", "switch": true})
	mustControl(t, cfg, "database.schema", map[string]any{"op": "create", "path": "Tasks.db.md", "title": "Tasks", "sourceType": "folder",
		"properties": []any{
			map[string]any{"name": "Due", "type": "date"}, map[string]any{"name": "Points", "type": "number"},
			map[string]any{"name": "Done", "type": "checkbox"}, map[string]any{"name": "Tags", "type": "multi_select"},
		}})
	mustControl(t, cfg, "database.records", map[string]any{"op": "add", "path": "Tasks.db.md", "title": title, "body": body,
		"fields": map[string]any{"Due": "2026-12-01", "Points": 5, "Done": false}})
	files, _ := filepath.Glob(filepath.Join(sp["root"].(string), "Tasks", "*.md"))
	if len(files) != 1 {
		t.Fatalf("records: %q", files)
	}
	return cfg, files[0]
}

// A value that the column cannot hold changes nothing, rather than clear the cell.
func TestRecordUpdateRefusesUnreadableValues(t *testing.T) {
	cfg, file := taskDatabase(t, "Ship", "Text")
	before, _ := os.ReadFile(file)
	update := func(fields map[string]any) error {
		raw, _ := json.Marshal(map[string]any{"op": "update", "path": "Tasks.db.md", "record": "Ship", "fields": fields})
		_, _, err := ExecuteControl(context.Background(), cfg, ControlRequest{Action: "database.records", Params: raw})
		return err
	}
	for _, fields := range []map[string]any{
		{"Due": "next Friday"}, {"Due": "2027-02-30"}, {"Due": map[string]any{"start": "soon"}},
		{"Due": map[string]any{}}, {"Due": map[string]any{"end": "2027-01-03"}}, {"Due": map[string]any{"start": "2027-01-02", "end": "later"}},
		{"Points": "about 8"}, {"Points": 8, "Due": "later"},
		{"Done": "not yet"}, {"Done": "未完成"}, {"Done": []any{"not yet"}}, {"Done": map[string]any{"x": 1}},
	} {
		err := update(fields)
		if after, _ := os.ReadFile(file); err == nil || string(after) != string(before) {
			t.Errorf("%v: %v, the record is now\n%s", fields, err, after)
		}
	}
	for _, tc := range []struct {
		fields map[string]any
		want   map[string]any
	}{
		{map[string]any{"Due": "2027-01-02", "Points": "8", "Done": "yes", "Tags": []any{"a", "b"}}, map[string]any{"Points": 8.0, "Done": true}},
		{map[string]any{"Done": "否", "Points": 0}, map[string]any{"Points": 0.0, "Done": false}},
		{map[string]any{"Due": map[string]any{"start": "2027-01-02", "end": "2027-01-05"}, "Done": []any{}}, map[string]any{"Done": nil}},
		{map[string]any{"Due": nil, "Points": "", "Tags": []any{}}, map[string]any{"Due": nil, "Points": nil}},
	} {
		if err := update(tc.fields); err != nil {
			t.Fatalf("%v: %v", tc.fields, err)
		}
		res, _ := mustControl(t, cfg, "database.records", map[string]any{"op": "query", "path": "Tasks.db.md"})
		rows, _ := json.Marshal(res["records"])
		var got []struct {
			Fields map[string]any `json:"fields"`
		}
		if err := json.Unmarshal(rows, &got); err != nil || len(got) != 1 {
			t.Fatalf("%s: %v", rows, err)
		}
		for name, want := range tc.want {
			if got[0].Fields[name] != want {
				t.Errorf("%v: %s is %v, want %v", tc.fields, name, got[0].Fields[name], want)
			}
		}
	}
	raw, _ := json.Marshal(map[string]any{"op": "add", "path": "Tasks.db.md", "title": "Other", "fields": map[string]any{"Due": "someday"}})
	if _, _, err := ExecuteControl(context.Background(), cfg, ControlRequest{Action: "database.records", Params: raw}); err == nil {
		t.Error("a new record lost its date without a word")
	}
}

// The days of a date object are written the way a date is, so that they read back.
func TestRecordDateObjectReadsBack(t *testing.T) {
	for _, tc := range []struct {
		due  map[string]any
		want any
	}{
		{map[string]any{"start": "Jan 2, 2027"}, "2027-01-02"},
		{map[string]any{"start": "Jan 2, 2027", "end": "Jan 5, 2027"}, map[string]any{"start": "2027-01-02", "end": "2027-01-05"}},
		{map[string]any{"start": "2027-01-02 → 2027-01-05"}, map[string]any{"start": "2027-01-02", "end": "2027-01-05"}},
		{map[string]any{"start": "2027-01-02T14:30", "end": ""}, "2027-01-02T14:30"},
	} {
		cfg, _ := taskDatabase(t, "Ship", "Text")
		mustControl(t, cfg, "database.records", map[string]any{"op": "update", "path": "Tasks.db.md", "record": "Ship", "fields": map[string]any{"Due": tc.due}})
		res, _ := mustControl(t, cfg, "database.records", map[string]any{"op": "query", "path": "Tasks.db.md"})
		got := res["records"].([]any)[0].(map[string]any)["fields"].(map[string]any)["Due"]
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%v reads back as %v, want %v", tc.due, got, tc.want)
		}
	}
}

// A value that is refused in one of the records of a new database leaves no files
// of the others, which a second try would add again.
func TestRefusedDatabaseLeavesNoRecords(t *testing.T) {
	cfg := testControlConfig(t)
	sp, _ := mustControl(t, cfg, "space.create", map[string]any{"name": "Work", "switch": true})
	create := func(due string, overwrite bool, titles ...string) error {
		raw, _ := json.Marshal(map[string]any{"op": "create", "path": "Plan.db.md", "title": "Plan", "sourceType": "folder", "overwrite": overwrite,
			"properties": []any{map[string]any{"name": "Due", "type": "date"}},
			"records": []any{
				map[string]any{"title": titles[0], "fields": map[string]any{"Due": "2027-01-02"}},
				map[string]any{"title": titles[1], "fields": map[string]any{"Due": due}},
			}})
		_, _, err := ExecuteControl(context.Background(), cfg, ControlRequest{Action: "database.schema", Params: raw})
		return err
	}
	expect := func(when string, want ...string) {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(sp["root"].(string), "Plan", "*.md"))
		for i, file := range files {
			files[i] = filepath.Base(file)
		}
		if fmt.Sprint(files) != fmt.Sprint(want) {
			t.Errorf("%s: the records are %q, want %q", when, files, want)
		}
	}
	if err := create("next Friday", false, "One", "Two"); err == nil {
		t.Error("a new database lost a date without a word")
	}
	expect("refused")
	if err := create("2027-01-08", false, "One", "Two"); err != nil {
		t.Fatal(err)
	}
	expect("tried again", "One.md", "Two.md")
	if err := create("soon", true, "Three", "Four"); err == nil {
		t.Error("an overwritten database lost a date without a word")
	}
	expect("refused to overwrite", "One.md", "Two.md")
}

// A new body leaves the title alone, also one that is no file name.
func TestRecordBodyKeepsTitle(t *testing.T) {
	for _, tc := range []struct {
		params      map[string]any
		title, text string
	}{
		{map[string]any{"body": "Second"}, "Fix: login?", "# Fix: login?\n\nSecond\n"},
		{map[string]any{"body": "Second", "title": "New: name"}, "New: name", "# New: name\n\nSecond\n"},
		{map[string]any{"body": "# Other\n\nSecond"}, "Other", "# Other\n\nSecond\n"},
		{map[string]any{"body": "# Other\n\nSecond", "title": "New: name"}, "New: name", "# New: name\n\nSecond\n"},
		{map[string]any{"body": ""}, "Fix: login?", "# Fix: login?\n"},
	} {
		cfg, file := taskDatabase(t, "Fix: login?", "First")
		tc.params["op"], tc.params["path"], tc.params["record"] = "update", "Tasks.db.md", "Fix: login?"
		res, _ := mustControl(t, cfg, "database.records", tc.params)
		if got := res["record"].(map[string]any)["title"]; got != tc.title {
			t.Errorf("%v: the title is %q", tc.params, got)
		}
		const properties = "---\nDue: 2026-12-01\nPoints: 5\nDone: false\n---\n\n"
		if got, _ := os.ReadFile(file); string(got) != properties+tc.text {
			t.Errorf("%v: the file is\n%q\nwant\n%q", tc.params, got, properties+tc.text)
		}
	}
}
