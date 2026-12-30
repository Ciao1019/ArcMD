package app

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestEmojiIconsIgnoreUIFont(t *testing.T) {
	render := func(font string) []byte {
		theme := *ui.LightTheme()
		theme.Font = font
		tt := ui.NewTester(func() {
			ui.Themed(&theme).Children(func() {
				ui.Row().Style(style.Height(32), style.Align(style.Center)).Children(func() {
					fileIcon("Notes.md", "📓 Notes", 16)
					spaceGlyph("🧭", "", "Personal", 17, theme.Text)
				})
			})
		}, 64, 32)
		tt.Frame()
		return tt.Image().Pix
	}
	want := render("system-ui")
	for _, font := range []string{"serif", "monospace", "LXGW WenKai"} {
		if !bytes.Equal(render(font), want) {
			t.Errorf("document or space emoji moved with UI font %q", font)
		}
	}
}

// Apple Color Emoji places the mountain low in its line. Check the visible
// ink, since the text box itself is centered even without any correction.
func TestDocumentEmojiOpticalCenter(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Apple Color Emoji metrics")
	}
	for _, icon := range []string{"🏔️", "📓", "🎯"} {
		tt := ui.NewTester(func() {
			ui.Row().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center), style.Background(ui.LightTheme().Background)).Children(func() {
				fileIcon("Notes.md", icon+" Notes", 16)
			})
		}, 32, 32)
		tt.SetScale(2)
		tt.Frame()
		im := tt.Image()
		var ink, moment float64
		for y := range im.Rect.Dy() {
			for x := range im.Rect.Dx() {
				c := im.RGBAAt(x, y)
				weight := float64(255 - min(c.R, c.G, c.B))
				ink += weight
				moment += (float64(y) + 0.5) * weight
			}
		}
		if ink == 0 || math.Abs(moment/ink-32) > 4 {
			t.Errorf("%s ink center %.2f px, want within 4 px of 32", icon, moment/ink)
		}
	}
}

func TestLeadingEmoji(t *testing.T) {
	for title, want := range map[string]string{
		"📚 读书笔记":     "📚",
		"✈️ Trip":    "✈️",
		"👩‍💻 Work":   "👩‍💻",
		"👍🏽 Yes":     "👍🏽",
		"🇨🇳 China":   "🇨🇳",
		"1️⃣ First":  "", // a digit is a letter here
		"周报":         "",
		"Roadmap":    "",
		"  🌱 garden": "🌱",
	} {
		if got := leadingEmoji(title); got != want {
			t.Errorf("leadingEmoji(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestDocName(t *testing.T) {
	for title, want := range map[string]string{"✈️ Trip": "Trip", "📚读书": "读书", "🌱": "🌱", "Plan": "Plan"} {
		if got := docName(title); got != want {
			t.Errorf("docName(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestDocInitial(t *testing.T) {
	for title, want := range map[string]string{
		"roadmap":  "R",
		"  plan":   "P",
		"周报":       "周",
		"📚 读书笔记":   "读",
		"2026 规划":  "2",
		"---":      "·",
		"":         "·",
		"   🚀✨   ": "·",
	} {
		if got := docInitial(title); got != want {
			t.Errorf("docInitial(%q) = %q, want %q", title, got, want)
		}
	}
}

// Each supported file type gets its own distinct monochrome Lucide icon.
func TestFileIconGlyphsDistinct(t *testing.T) {
	samples := map[string]string{
		"markdown":   "Roadmap.md",
		"database":   "Tasks.db.md",
		"whiteboard": "Diagram.excalidraw.svg",
		"pdf":        "Paper.pdf",
		"epub":       "Novel.epub",
		"html":       "Page.html",
		"mdz":        "Bundle.mdz",
		"picture":    "Photo.png",
	}
	seen := map[*ui.SVG]string{}
	for kind, rel := range samples {
		g := fileIconGlyph(rel)
		if g == nil {
			t.Fatalf("fileIconGlyph(%q) returned nil", rel)
		}
		if prev, dup := seen[g]; dup {
			t.Errorf("%s and %s share the same icon glyph", prev, kind)
		}
		seen[g] = kind
	}
}

// TestDocIconSnapshot renders favorites and a tree of varied file types, for
// review.
func TestDocIconSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render the document icons")
	for _, dark := range []bool{false, true} {
		name := "doc-icons"
		if dark {
			name += "-dark"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := newTestApp(t)
			tt.Resize(1000, 640)
			tt.SetDark(dark)
			sp := a.state.ActiveSpace()
			files := []struct {
				rel, content string
				fav          bool
			}{
				{"周报.md", "# 周报\n", true},
				{"Roadmap.md", "# Roadmap\n", true},
				{"📚 读书笔记.md", "# 读书笔记\n", true},
				{"✈️ Trip.md", "# Trip\n", true},
				{"会议记录.md", "# 会议记录\n", false},
				{"项目看板.db.md", "# 项目看板\n", false},
				{"架构草图.excalidraw.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", false},
				{"设计规范.pdf", "%PDF-1.4\n", false},
				{"三体.epub", "", false},
				{"产品页.html", "<html><body>Hi</body></html>", false},
			}
			for _, f := range files {
				os.WriteFile(filepath.Join(sp.Root, f.rel), []byte(f.content), 0o644)
				if f.fav {
					a.state.ToggleFavorite(sp.ID, f.rel)
				}
			}
			a.refreshTree()
			settle(tt)
			writePNG(t, filepath.Join(dir, fmt.Sprint(name, ".png")), tt.Image())
		})
	}
}
