package mermaid

import (
	"strings"
	"testing"
)

func TestPacket32Bit16BitRelativeAndSpanningRows(t *testing.T) {
	src32 := `---
title: "TCP 报文首部结构"
---
packet-beta
0-15: "Source Port"
16-31: "Destination Port"
32-63: "Sequence Number"
64-95: "Acknowledgment Number"
96-99: "Offset"
100-103: "Res"
104: "C"
105: "E"
106: "U"
107: "A"
108: "P"
109: "R"
110: "S"
111: "F"
112-127: "Window Size"
128-143: "Checksum"
144-159: "Urgent Pointer"
160-223: "Options and Payload"
`
	d, err := ParseAndLayout(src32, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout packet 32-bit failed: %v", err)
	}
	if d.Kind != "packet" {
		t.Fatalf("Kind = %q, want packet", d.Kind)
	}
	for _, lb := range d.Labels {
		if lb.X < -0.5 || lb.Y < -0.5 || lb.X+lb.W > d.W+0.5 || lb.Y+lb.H > d.H+0.5 {
			t.Errorf("packet label %q (%.1f,%.1f %.1fx%.1f) overflows %.1fx%.1f", lb.Text, lb.X, lb.Y, lb.W, lb.H, d.W, d.H)
		}
	}
	// Verify top ruler labels do not overlap row-0 bit index labels.
	for i := 0; i < len(d.Labels); i++ {
		for j := i + 1; j < len(d.Labels); j++ {
			a, b := d.Labels[i], d.Labels[j]
			if a.X < b.X+b.W-0.5 && a.X+a.W > b.X+0.5 && a.Y < b.Y+b.H-0.5 && a.Y+a.H > b.Y+0.5 {
				t.Errorf("packet labels overlap: %q (%.1f,%.1f %.1fx%.1f) vs %q (%.1f,%.1f %.1fx%.1f)",
					a.Text, a.X, a.Y, a.W, a.H, b.Text, b.X, b.Y, b.W, b.H)
			}
		}
	}
	svg := ExportSVG(d, testPalette(), "协议报文图")
	if !strings.Contains(svg, `aria-label="协议报文图"`) || !strings.Contains(svg, "Source Port") || !strings.Contains(svg, "Options and Payload (cont.)") {
		t.Fatalf("exported packet SVG missing expected content")
	}

	// Relative +bits syntax with 16-bit rows and showBits: false.
	src16 := `---
title: "Custom RPC Frame"
config:
  packet:
    bitsPerRow: 16
    showBits: false
---
packet
+4: "Ver"
+4: "Type"
+8: "Flags"
+16: "Stream ID"
+24: "Spanning Field"
`
	d16, err := ParseAndLayout(src16, nil)
	if err != nil {
		t.Fatalf("packet 16-bit relative failed: %v", err)
	}
	// Verify no bit-index labels like "32" or "55" appear when showBits: false (row offsets are "+0", "+16", "+32").
	for _, lb := range d16.Labels {
		if lb.Text == "55" || lb.Text == "31" {
			t.Errorf("unexpected bit index %q when showBits is false", lb.Text)
		}
	}
}

func TestPacketErrorsPreserveLineNumbers(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"empty", "packet-beta\n", "no fields"},
		{"missing_colon", "\npacket-beta\n0-7 Version\n", "line 3:"},
		{"reversed_range", "packet-beta\n15-8: \"Bad\"\n", "line 2: invalid bit range"},
		{"zero_relative", "packet-beta\n+0: \"Zero\"\n", "line 2: invalid relative bit count"},
		{"overlap", "packet-beta\n0-15: \"A\"\n8-23: \"B\"\n", "line 3: bit range 8-23 overlaps"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndLayout(tc.src, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}
