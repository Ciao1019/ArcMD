package database

import "testing"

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
