package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/spacegit"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// speaks shows the window in another language until the test ends.
func (d *gitWays) speaks(language string) {
	i18n.SetLanguage(language)
	d.t.Cleanup(func() { i18n.SetLanguage("zh-Hans") })
	d.a.modelChanged()
	d.settle()
}

// low has the panel below the document of a window as small as many are.
func (d *gitWays) low() {
	d.tt.SetTitleBar(ui.TitleBar{Height: 46, Right: 138})
	d.tt.Resize(900, 795)
	d.a.prefs.PanelPlace = prefs.PanelBottom
}

// whole fails unless a text shows from its first letter to its last.
func (d *gitWays) whole(text string, size float32, weight style.Weight) ui.Rect {
	d.t.Helper()
	var at ui.Rect // a button may have the same name
	for _, x := range d.tt.AccessAll() {
		if x.Name == text && x.Bounds.W > at.W {
			at = x.Bounds
		}
	}
	if need := textWidth(text, size, weight); at.W < need-1 {
		d.t.Fatalf("%q has %v of %v", text, at.W, need)
	}
	return at
}

func TestGitTitleShowsWhatFits(t *testing.T) {
	for _, language := range []string{"zh-Hans", "en"} {
		for _, name := range []string{"off", "each", "shared", "old"} {
			t.Run(language+"/"+name, func(t *testing.T) {
				way := gitEach
				if name == "shared" || name == "old" {
					way = gitShared
				}
				d := newGitWays(t, way)
				d.tt.SetTitleBar(ui.TitleBar{Height: 46, Right: 138}) // as on Windows
				d.tt.Resize(1400, 800)
				if name == "off" {
					d.unused()
				}
				d.show()
				if name == "old" {
					d.a.gitRewindNow(spacegit.CommitNode{Hash: d.at("更新灰度范围"), When: d.now}, ui.Element{})
					d.settle()
				}
				d.speaks(language)
				for width := float32(320); width <= 640; width += 20 {
					d.a.prefs.GitPanelWidth = width
					d.a.modelChanged()
					d.settle()
					var row []ui.AccessInfo
					for _, x := range d.tt.AccessAll() {
						if x.Role == ui.RoleButton && x.Bounds.Y < 46 && x.Bounds.X > 1400-width-10 {
							row = append(row, x)
						}
					}
					slices.SortFunc(row, func(x, y ui.AccessInfo) int { return int(x.Bounds.X - y.Bounds.X) })
					for i, x := range row {
						if i > 0 && x.Bounds.X < row[i-1].Bounds.X+row[i-1].Bounds.W {
							t.Fatalf("%v wide: %q lies on %q", width, x.Name, row[i-1].Name)
						}
						if x.Bounds.X+x.Bounds.W > 1400-138 || x.Bounds.W < 20 {
							t.Fatalf("%v wide: %q is at %v", width, x.Name, x.Bounds)
						}
					}
					owner := float32(0)
					for _, x := range d.tt.AccessAll() {
						if x.Role == ui.RoleImage && strings.Contains(x.Name, " · ") && x.Bounds.Y < 46 {
							owner = x.Bounds.W
						}
					}
					shows := func(names ...string) {
						t.Helper()
						for _, name := range names {
							if owner >= gitOwnerWidth(name)-1 {
								return
							}
						}
						t.Fatalf("%v wide: %q has %v", width, names, owner)
					}
					title := i18n.T("版本控制")
					switch {
					case name == "off":
						d.whole(title, 14, 600)
					case width >= 420 && name == "each":
						shows("Personal")
					case width >= 420 && name == "shared":
						shows(i18n.T("所有空间"))
					case width >= 420:
						shows(i18n.T("所有空间"), i18n.T("全部"))
						if branch, _ := d.tt.Find("checkpoint-3"); branch.W < textWidth("checkpoint-3", 12.5, 400)-1 {
							t.Fatalf("%v wide: the branch is at %v", width, branch)
						}
					}
					if width == 640 {
						d.whole(title, 14, 600)
					}
				}
			})
		}
	}
}

func TestGitTextsFitBelowTheDocument(t *testing.T) {
	for _, language := range []string{"zh-Hans", "en"} {
		t.Run(language, func(t *testing.T) {
			hint := func(d *gitWays) string {
				field, ok := d.tt.AccessByRole(ui.RoleTextField, i18n.T("提交说明"))
				if !ok {
					t.Fatal("there is no message to write")
				}
				if need := 17 + textWidth(field.Placeholder, 13, 400); field.Bounds.W < need {
					t.Fatalf("%q has %v of %v", field.Placeholder, field.Bounds.W, need)
				}
				return field.Placeholder
			}
			d := newGitWays(t, gitEach)
			d.low()
			d.changes(3)
			d.show()
			d.speaks(language)
			if got := hint(d); got != i18n.T("这次改了什么？") {
				t.Fatalf("it asks %q", got)
			}
			d.whole(d.a.gitCountText(language == "en").text, 13, 400)
			d.whole(gitPlural("%d 个提交还没推送", 2), 12.5, 400)
			d.tt.Resize(1360, 820)
			d.settle()
			if got := hint(d); got != i18n.T("这次改了什么？可以不填") {
				t.Fatalf("with more room it asks %q", got)
			}

			d = newGitWays(t, gitEach)
			d.low()
			d.speaks(language)
			d.conflict()
			says := d.whole(i18n.T("正在合并远端的提交"), 12.5, 400)
			button, _ := d.tt.Find(i18n.T("放弃合并"))
			if says.X+says.W > button.X {
				t.Fatalf("the text at %v runs into the button at %v", says, button)
			}
		})
	}
}

// Who is asked for the first time sees the button that goes on.
func TestGitCanBeTurnedOnWithoutScrolling(t *testing.T) {
	for _, language := range []string{"zh-Hans", "en"} {
		d := newGitWays(t, gitEach)
		d.low()
		d.unused()
		d.show()
		d.speaks(language)
		for _, name := range []string{"开启 Git", "先设置远端…", gitWayNames[gitShared]} {
			at, ok := d.tt.Find(i18n.T(name))
			if !ok || at.Y+at.H > 795-8 {
				t.Fatalf("%s: %q is at %v", language, name, at)
			}
		}
	}
}

func TestGitDialogsAreReadable(t *testing.T) {
	for _, page := range space.PresetPages {
		for _, colors := range page.Swatches {
			for _, dark := range []bool{false, true} {
				theme := space.Theme{Colors: colors, Intensity: 1, Appearance: space.AppearanceLight}
				if dark {
					theme.Appearance = space.AppearanceDark
				}
				look := lookOf(theme, dark)
				on := spaceModalTheme(documentTheme(look.Dark), look)
				pal := gitDialogColors(on, look)
				behind := style.Hex("#B4B4B4")
				if look.Dark {
					behind = black
				}
				for _, stop := range spaceModalStops(on, look) {
					panel := stop.Color.Over(behind)
					for what, c := range map[string]style.Color{"note": pal.dim, "link": pal.link, "error": pal.err, "success": pal.ok} {
						if got := contrastRatio(c, panel); got < 4.5 {
							t.Errorf("%v dark=%v: %s has %.2f", colors, look.Dark, what, got)
						}
					}
				}
			}
		}
	}
}

func TestAddressFollowsTheNameOfTheSpace(t *testing.T) {
	d := newGitWays(t, gitEach)
	d.show()
	d.has("Personal / Journal /")
	d.home.Name = "随笔"
	d.a.modelChanged()
	d.settle()
	d.has("随笔 / Journal /")
	d.lacks("Personal / Journal /")
}

// A space outside the main folder may have no repository yet.
func TestGitMovesASpaceInBeforeItIsOn(t *testing.T) {
	for _, how := range []string{"panel", "command"} {
		t.Run(how, func(t *testing.T) {
			d := newGitWays(t, gitShared)
			d.show()
			d.noRepository(d.books)
			d.ask(gitEach)
			d.has("不受影响", "不在主目录里，还没有开启 Git")
			d.lacks("不在主目录里，仍然用自己的仓库")
			d.press("取消")
			d.visit(d.books)
			d.settle()
			d.has("「读书笔记」还没有开启 Git", "移进主目录…")
			if how == "panel" {
				d.press("移进主目录…")
			} else {
				d.a.openPalette()
				d.tt.Frame()
				d.tt.Type("git 移动")
				d.settle()
				d.press("Git：把「读书笔记」移进主目录…")
			}
			d.settle()
			d.has("把「读书笔记」移进主目录？")
			d.press("移动")
			d.settle()
			if want := filepath.Join(d.a.gitMain(), "Books"); d.books.Root != want || d.owned() != "所有空间" {
				t.Fatalf("it is in %s, of %q", d.books.Root, d.owned())
			}
			if _, err := os.Stat(filepath.Join(d.books.Root, "读书笔记清单.md")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// What a message offers is no longer true while the window asks about it.
func TestGitQuestionTakesTheMessageAway(t *testing.T) {
	d := newGitWays(t, gitEach)
	d.show()
	d.ask(gitShared)
	d.press("切换")
	d.settle()
	d.has("换回去")
	d.ask(gitEach)
	d.has(fmt.Sprintf("%s？", gitWayNames[gitEach]))
	d.lacks("换回去")
}
