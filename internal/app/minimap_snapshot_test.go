package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func minimapSample() string {
	var b strings.Builder
	b.WriteString(writingSample)
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "\n\n## 章节 %d\n\n这是第 %d 节的正文，用来说明文档小地图如何缩略整篇文档，并在长文里保留段落、代码块与表格的轮廓。\n\n```go\nfunc section%d() string {\n    return \"keep it simple\"\n}\n```\n", i+1, i+1, i+1)
	}
	return b.String()
}

// TestMinimapSnapshot renders the overview strip on and off, in both paper
// colors, and the narrow case where it steps aside.
func TestMinimapSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the document minimap")
	for _, tc := range []struct {
		name          string
		on, dark      bool
		width, height int
		rightOutline  bool
		outlineOpen   bool
	}{
		{"minimap-off", false, false, 1240, 940, false, false},
		{"minimap-on", true, false, 1240, 940, false, false},
		{"minimap-on-dark", true, true, 1240, 940, false, false},
		{"minimap-on-narrow", true, false, 620, 700, false, false},
		{"minimap-on-right-outline", true, false, 1500, 940, true, true},
		{"minimap-on-right-outline-closed", true, false, 1500, 940, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.SetSize(tc.width, tc.height)
			tt.SetDark(tc.dark)
			a.prefs.Minimap = tc.on
			a.prefs.OutlineClosed = !tc.outlineOpen
			if tc.rightOutline {
				a.prefs.OutlinePosition = "right"
			}
			openSample(t, a, "Minimap.arcmd", minimapSample())
			settle(tt)
			a.doc.ed.Scroll.Y = 1200
			settle(tt)
			savePNG(t, filepath.Join(dir, tc.name+".png"), tt)
		})
	}
}
