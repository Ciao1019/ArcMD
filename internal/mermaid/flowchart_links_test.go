package mermaid

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func flowNodeLabels(d Diagram) []string {
	var out []string
	for _, lb := range d.Labels {
		if lb.Shape > 0 {
			out = append(out, lb.Text)
		}
	}
	slices.Sort(out)
	return out
}

// Mermaid makes a link longer with extra dashes, dots or equals signs. The link
// and the node after it must stay whatever its length.
func TestFlowchartLongerLinks(t *testing.T) {
	for _, tc := range []struct {
		link       string
		style      EdgeKind
		start, end MarkerKind
		label      string
	}{
		{"-->", EdgeSolid, MarkerNone, MarkerArrow, ""},
		{"--->", EdgeSolid, MarkerNone, MarkerArrow, ""},
		{"---->", EdgeSolid, MarkerNone, MarkerArrow, ""},
		{"----", EdgeSolid, MarkerNone, MarkerNone, ""},
		{"---->|No|", EdgeSolid, MarkerNone, MarkerArrow, "No"},
		{"-- No ---->", EdgeSolid, MarkerNone, MarkerArrow, "No"},
		{"====>", EdgeThick, MarkerNone, MarkerArrow, ""},
		{"====", EdgeThick, MarkerNone, MarkerNone, ""},
		{"-..->", EdgeDashed, MarkerNone, MarkerArrow, ""},
		{"-...->", EdgeDashed, MarkerNone, MarkerArrow, ""},
		{"-...-", EdgeDashed, MarkerNone, MarkerNone, ""},
		{"-. No ..->", EdgeDashed, MarkerNone, MarkerArrow, "No"},
		{"== No ====>", EdgeThick, MarkerNone, MarkerArrow, "No"},
		{"-- No ----", EdgeSolid, MarkerNone, MarkerNone, "No"},
		{"----o", EdgeSolid, MarkerNone, MarkerCircle, ""},
		{"----x", EdgeSolid, MarkerNone, MarkerCross, ""},
		{"<---->", EdgeSolid, MarkerArrow, MarkerArrow, ""},
		{"<====>", EdgeThick, MarkerArrow, MarkerArrow, ""},
		{"<-..->", EdgeDashed, MarkerArrow, MarkerArrow, ""},
	} {
		t.Run(tc.link, func(t *testing.T) {
			d, err := ParseAndLayout("flowchart TD\nA[Start] "+tc.link+" B[End]", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := flowNodeLabels(d); !slices.Equal(got, []string{"End", "Start"}) {
				t.Fatalf("nodes %q, want Start and End", got)
			}
			if len(d.Paths) != 1 {
				t.Fatalf("%d links, want 1", len(d.Paths))
			}
			if p := d.Paths[0]; p.Style != tc.style || p.StartMarker != tc.start || p.EndMarker != tc.end {
				t.Errorf("link style %v, markers %v and %v", p.Style, p.StartMarker, p.EndMarker)
			}
			label := ""
			for _, lb := range d.Labels {
				if lb.Path > 0 {
					label = lb.Text
				}
			}
			if label != tc.label {
				t.Errorf("link label %q, want %q", label, tc.label)
			}
		})
	}
}

// The example of the Mermaid documentation's flowchart page.
func TestFlowchartDocumentedLongLink(t *testing.T) {
	d, err := ParseAndLayout(`flowchart TD
    A[Start] --> B{Is it?}
    B -->|Yes| C[OK]
    C --> D[Rethink]
    D --> B
    B ---->|No| E[End]`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := flowNodeLabels(d); !slices.Equal(got, []string{"End", "Is it?", "OK", "Rethink", "Start"}) {
		t.Fatalf("nodes %q", got)
	}
}

// Without spaces, an o or x after the dashes stays a part of the name.
func TestFlowchartLinksBetweenNamesWithO(t *testing.T) {
	d, err := ParseAndLayout("flowchart TD\nfoo---order\nfoo---xylem", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := flowNodeLabels(d); !slices.Equal(got, []string{"foo", "order", "xylem"}) {
		t.Fatalf("nodes %q", got)
	}
}

// A node named just o or x is a name too, not the end of a link to nowhere.
func TestFlowchartLinksToNodesNamedO(t *testing.T) {
	for _, tc := range []struct {
		line  string
		nodes []string
		links int
	}{
		{"z---x", []string{"x", "z"}, 1},
		{"z ----o", []string{"o", "z"}, 1},
		{"z---x --> y", []string{"x", "y", "z"}, 2},
		{"z---x -. No .-> y", []string{"x", "y", "z"}, 2},
		{"z---o & y", []string{"o", "y", "z"}, 2},
		{"z---x [Text]", []string{"Text", "z"}, 1},
	} {
		t.Run(tc.line, func(t *testing.T) {
			d, err := ParseAndLayout("flowchart LR\n"+tc.line, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := flowNodeLabels(d); !slices.Equal(got, tc.nodes) {
				t.Fatalf("nodes %q, want %q", got, tc.nodes)
			}
			if len(d.Paths) != tc.links {
				t.Errorf("%d links, want %d", len(d.Paths), tc.links)
			}
			for _, p := range d.Paths {
				if p.EndMarker == MarkerCircle || p.EndMarker == MarkerCross {
					t.Errorf("the name was also drawn as marker %v", p.EndMarker)
				}
			}
		})
	}
}

// Looking for the end of a label from every dot of a long run took several
// seconds on this line, and the window did not respond meanwhile.
func TestFlowchartLongRunsOfDots(t *testing.T) {
	line := "A " + strings.Repeat("-.a", 1500) + strings.Repeat(".", 4500)
	start := time.Now()
	splitFlowChain(line)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v", took)
	}
}
