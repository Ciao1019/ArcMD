package mermaid

import (
	"slices"
	"testing"
)

// Only double quotes delimit text in Mermaid. An apostrophe is a letter of the
// label and must not hide the rest of the line.
func TestFlowchartApostropheInLabels(t *testing.T) {
	for _, tc := range []struct {
		line  string
		nodes []string
		link  string
	}{
		{`A[Don't stop] --> B[Next]`, []string{"Don't stop", "Next"}, ""},
		{`A[User's page] --> B[Admin's page]`, []string{"Admin's page", "User's page"}, ""},
		{`A{Isn't it?} -->|yes| B[Done]`, []string{"Done", "Isn't it?"}, "yes"},
		{`A[Save] -->|can't| B[Retry]`, []string{"Retry", "Save"}, "can't"},
		{`A[It's one] & B[Two] --> C[Three]`, []string{"It's one", "Three", "Two"}, ""},
		{`A[Don't stop] --> B[Next];`, []string{"Don't stop", "Next"}, ""},
		{`A[Don't stop] --> B[Next] %% a comment`, []string{"Don't stop", "Next"}, ""},
		{`A["Don't stop"] --> B[Next]`, []string{"Don't stop", "Next"}, ""},
	} {
		t.Run(tc.line, func(t *testing.T) {
			d, err := ParseAndLayout("flowchart TD\n"+tc.line, nil)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			link := ""
			for _, lb := range d.Labels {
				if lb.Shape > 0 {
					got = append(got, lb.Text)
				} else if lb.Path > 0 {
					link = lb.Text
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.nodes) || link != tc.link {
				t.Errorf("nodes %q and link %q, want %q and %q", got, link, tc.nodes, tc.link)
			}
			if len(d.Paths) == 0 {
				t.Error("the link is missing")
			}
		})
	}
}
