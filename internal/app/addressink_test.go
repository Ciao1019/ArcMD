package app

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/vault"
)

// The fallback emoji font must not move the filename off the path's line.
// Compare the visible ink, not the different heights of the layout boxes.
func TestAddressAndSidebarEmojiFitText(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.UIFontFamily = "LXGW WenKai"
	tt.Resize(1320, 540)
	tt.SetScale(2)
	const dir = "01 纸张与书籍"
	if err := os.MkdirAll(filepath.Join(root(a), dir), 0755); err != nil {
		t.Fatal(err)
	}
	a.state.ActiveSpace().SetExpanded(dir, true)
	for _, icon := range []string{"💡", "📒", "🏔️", "🚀"} {
		label := map[string]string{"💡": "灯泡", "📒": "线圈笔记本", "🏔️": "山峰", "🚀": "火箭"}[icon]
		name := icon + " " + label + ".md"
		rel := dir + "/" + name
		if err := vault.Write(root(a), rel, "# Notes\n"); err != nil {
			t.Fatal(err)
		}
		a.refreshTree()
		a.open(rel)
		settle(tt)
		addr, ok := tt.Find("文档路径")
		prefix, hasPrefix := tt.Find("Personal / " + dir + " /")
		file, hasFile := tt.Find(name)
		if !ok || !hasPrefix || !hasFile || !addr.Contains(file.Center()) {
			t.Fatalf("missing address for %q", name)
		}
		im := tt.Image()
		type span struct{ top, bottom int }
		bounds := func(left, right, cy, bgX float32) span {
			t.Helper()
			b := span{im.Bounds().Max.Y, 0}
			for y := int(2*cy) - 24; y < int(2*cy)+24; y++ {
				bg := im.RGBAAt(int(2*bgX), y)
				for x := int(2 * left); x < int(2*right); x++ {
					c := im.RGBAAt(x, y)
					diff := math.Abs(float64(c.R)-float64(bg.R)) + math.Abs(float64(c.G)-float64(bg.G)) + math.Abs(float64(c.B)-float64(bg.B))
					if diff > 60 {
						b.top = min(b.top, y)
						b.bottom = max(b.bottom, y)
						break
					}
				}
			}
			if b.top > b.bottom {
				t.Fatalf("no ink at %.1f..%.1f", left, right)
			}
			return b
		}
		check := func(where string, glyph, text span) {
			t.Helper()
			// Allow one logical pixel of baseline rounding and a little
			// extra variation in the outline of a rasterized color glyph.
			if math.Abs(float64(glyph.bottom-text.bottom)) > 2 || math.Abs(float64((glyph.bottom-glyph.top)-(text.bottom-text.top))) > 4 {
				t.Errorf("%s %s at 2x: icon %+v, text %+v", where, icon, glyph, text)
			}
		}
		y, bg := addr.Center().Y, addr.X+1
		check("path", bounds(addr.X, prefix.X, y, bg), bounds(prefix.X, prefix.X+prefix.W, y, bg))
		check("filename", bounds(file.X, file.X+16, y, bg), bounds(file.X+18, file.X+file.W, y, bg))
		row, found := tt.Find(label)
		if !found {
			t.Fatal("missing sidebar label")
		}
		y, bg = row.Center().Y, row.X+92
		check("sidebar", bounds(row.X-26, row.X-2, y, bg), bounds(row.X, row.X+83, y, bg))

	}
}
