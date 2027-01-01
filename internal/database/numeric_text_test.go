package database

import (
	"testing"
	"time"
)

// A number alone does not say what "1,234" means; it stays a thousand.
func TestNumericTextWithCommas(t *testing.T) {
	for raw, want := range map[string]float64{
		"1,5": 1.5, "0,125": .125, "-1,5": -1.5, "1.234,56": 1234.56, "€ 1,5": 1.5, "12,5%": .125,
		"1,234": 1234, "1,234,567": 1234567, "1,000.50": 1000.5, "$1,234.5": 1234.5, "1.5": 1.5,
	} {
		if got, ok := parseNumericText(raw); !ok || got != want {
			t.Errorf("%q is read as %v (%v), want %v", raw, got, ok, want)
		}
	}
	if n, ok := parseNumericText("a,b"); ok {
		t.Errorf("text is read as %v", n)
	}
}

// The YAML of a record, a formula and a rule saved as text read the same numbers.
func TestDecimalCommaOutsideCells(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	points := Property{ID: "points", Name: "Points", Key: "Points", Type: PropNumber}
	for raw, want := range map[string]float64{"1,5": 1.5, "1.234,56": 1234.56, "1,234": 1234} {
		rec := ExtractRecordFromMarkdown([]Property{points}, "T/a.md", "---\nPoints: "+raw+"\n---\n\n# A\n", now, now)
		if got := rec.Props["points"]; got.Kind != ValNumber || got.Number != want {
			t.Errorf("%q in YAML is read as %v, want %v", raw, got.Number, want)
		}
		if got := EvaluateFormula(nil, &Record{}, `toNumber("`+raw+`")`, now); got.Kind != ValNumber || got.Number != want {
			t.Errorf("%q in a formula is read as %v, want %v", raw, got.Number, want)
		}
		group := compileFilterGroup(FilterGroup{Rules: []FilterRule{
			{ID: "r", PropertyID: "points", Op: OpGTE, Value: TextValue(raw)},
		}}, map[string]Property{"points": points}, now)
		if got := group.rules[0]; !got.hasNum || got.numTarget != want {
			t.Errorf("%q in a rule is read as %v, want %v", raw, got.numTarget, want)
		}
	}
}
